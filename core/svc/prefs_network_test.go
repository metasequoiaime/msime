package svc

import (
	"sync"
	"testing"
	"time"

	"msime/core/prefs"
	"msime/core/wire"
)

func TestPrefsNetworkInstallersAreIsolatedAcrossRegisteredCores(t *testing.T) {
	var mu sync.Mutex
	received := [2][]prefs.NetworkPreferences{}
	cores := [2]*wire.Core{}
	for i := range cores {
		cores[i] = wire.New(wire.Options{})
		t.Cleanup(func() {
			if err := cores[i].Close(); err != nil {
				t.Error(err)
			}
		})
		deps := &Deps{InstallNetwork: func(p prefs.NetworkPreferences) { mu.Lock(); received[i] = append(received[i], p); mu.Unlock() }}
		prefsRegister(cores[i], deps)
	}
	directory := t.TempDir()
	first := prefsTestCall(t, cores[0], "load_preferences", directory)
	if !first.OK {
		t.Fatal(string(first.raw))
	}
	if len(received[0]) != 1 || len(received[1]) != 0 {
		t.Fatalf("initial installs = %+v", received)
	}
	for range 2 {
		if got := prefsTestCall(t, cores[1], "load_preferences", directory); !got.OK {
			t.Fatal(string(got.raw))
		}
	}
	if len(received[0]) != 1 || len(received[1]) != 2 {
		t.Fatalf("read/cache leaked between cores: %+v", received)
	}
	snapshot := first.snapshot(t)
	snapshot["preferences"].(map[string]any)["network"] = map[string]any{"proxy_mode": "none", "proxy_server": ""}
	saved := prefsTestCall(t, cores[0], "save_preferences", map[string]any{"directory": directory, "expected_revision": 0, "snapshot": prefsTestSubmission(snapshot)})
	if !saved.OK {
		t.Fatal(string(saved.raw))
	}
	if len(received[0]) < 3 || received[0][len(received[0])-1].ProxyMode != prefs.ProxyModeNone || len(received[1]) != 2 {
		t.Fatalf("save owner = %+v", received)
	}
	before := len(received[1])
	imported := prefsTestCall(t, cores[1], "import_settings", map[string]any{"directory": directory, "expected_revision": saved.revision(t), "document": "synthetic invalid document"})
	if imported.OK || imported.Error == "" {
		t.Fatalf("invalid import = %s", imported.raw)
	}
	if len(received[1]) != before+1 || received[1][before].ProxyMode != prefs.ProxyModeNone {
		t.Fatalf("failed import did not install its preread: %+v", received[1])
	}
}

func TestDesktopMonitorTransfersNetworkInstallerWithoutNewWorker(t *testing.T) {
	directory := t.TempDir()
	manager := &desktopMonitorManager{}
	ticks, waiting := make(chan struct{}, 1), make(chan struct{}, 2)
	installed := [2]chan prefs.NetworkPreferences{make(chan prefs.NetworkPreferences, 16), make(chan prefs.NetworkPreferences, 16)}
	cores := [2]*wire.Core{}
	for i := range cores {
		cores[i] = wire.New(wire.Options{})
		t.Cleanup(func() { _ = cores[i].Close() })
		deps := &Deps{InstallNetwork: func(p prefs.NetworkPreferences) { installed[i] <- p }}
		deps.fill()
		desktopMonitorHandle(cores[i], deps, manager, func(bool, *Deps) desktopMonitorSources {
			return desktopMonitorSources{wait: func(stop <-chan struct{}, _ string, _ time.Duration) {
				select {
				case waiting <- struct{}{}:
				case <-stop:
					return
				}
				select {
				case <-ticks:
				case <-stop:
				}
			}}
		})
	}
	store := prefs.NewPreferencesStore(directory)
	initial, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	initial.Preferences.Network = prefs.NetworkPreferences{ProxyMode: prefs.ProxyModeNone}
	if _, err := store.Save(initial.Revision, initial.Preferences); err != nil {
		t.Fatal(err)
	}
	params := map[string]string{"preferences_directory": directory}
	desktopMonitorTestCall(t, cores[0], "desktop.monitor_start", params)
	select {
	case <-waiting:
	case <-time.After(3 * time.Second):
		t.Fatal("monitor did not start")
	}
	startup := len(installed[0])
	if startup == 0 {
		t.Fatal("first owner missed startup read")
	}
	for range startup {
		if p := <-installed[0]; p.ProxyMode != prefs.ProxyModeNone {
			t.Fatal(p)
		}
	}
	previous := manager.running
	desktopMonitorTestCall(t, cores[1], "desktop.monitor_start", params)
	if manager.running != previous {
		t.Fatal("same directory duplicated the worker")
	}
	if err := cores[0].Close(); err != nil {
		t.Fatal(err)
	}
	ticks <- struct{}{}
	select {
	case <-waiting:
	case <-time.After(3 * time.Second):
		t.Fatal("monitor did not finish poll")
	}
	select {
	case p := <-installed[1]:
		if p.ProxyMode != prefs.ProxyModeNone {
			t.Fatal(p)
		}
	default:
		t.Fatal("adopted monitor kept the old network owner")
	}
	select {
	case p := <-installed[0]:
		t.Fatalf("old network owner received %+v", p)
	default:
	}
}
