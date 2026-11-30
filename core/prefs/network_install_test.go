package prefs

import (
	"os"
	"path/filepath"
	"sync"
	"testing"

	"msime/core/base/sjson"
)

type networkObservations struct {
	sync.Mutex
	values []NetworkPreferences
}

func (r *networkObservations) install(p NetworkPreferences) {
	r.Lock()
	defer r.Unlock()
	r.values = append(r.values, p)
}
func (r *networkObservations) take() []NetworkPreferences {
	r.Lock()
	defer r.Unlock()
	values := r.values
	r.values = nil
	return values
}

func networkDocument(t *testing.T, directory string, revision uint64, network NetworkPreferences) {
	t.Helper()
	preferences := DefaultPreferences()
	preferences.Network = network
	data, err := sjson.Marshal(PreferencesSnapshot{FormatVersion: 1, Revision: revision, Preferences: preferences})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(directory, "preferences.json"), data, 0600); err != nil {
		t.Fatal(err)
	}
}

// 原全局 hook 测试只证明手动回调会执行；现在经真实 Store 读取、缓存复用与 CAS 冲突核对安装语义。
func TestSectionsServiceNetworkInstalledPreferencesAreWhatTheEgressReads(t *testing.T) {
	directory := t.TempDir()
	raw := NetworkPreferences{ProxyMode: ProxyModeCustom, ProxyServer: " http://127.0.0.1:7890 "}
	networkDocument(t, directory, 7, raw)
	base := NewPreferencesStore(directory)
	a, b := new(networkObservations), new(networkObservations)
	first, second := base.WithNetworkInstaller(a.install), base.WithNetworkInstaller(b.install)
	if _, err := base.Load(); err != nil {
		t.Fatal(err)
	}
	if len(a.take()) != 0 || len(b.take()) != 0 {
		t.Fatal("binding mutated the base store")
	}
	loaded, err := first.LoadReusing(nil)
	if err != nil {
		t.Fatal(err)
	}
	if values := a.take(); len(values) != 1 || values[0] != raw {
		t.Fatalf("raw policy changed: %+v", values)
	}
	if _, err := second.LoadReusing(loaded); err != nil {
		t.Fatal(err)
	}
	if values := b.take(); len(values) != 1 || values[0] != raw {
		t.Fatalf("cached read installed %+v", values)
	}
	if len(a.take()) != 0 {
		t.Fatal("two stores shared an installer")
	}
	if _, err := first.Save(99, loaded.Snapshot.Preferences); PreferencesErrorKindOf(err) != PreferencesConflict {
		t.Fatalf("conflict = %v", err)
	}
	if values := a.take(); len(values) != 1 || values[0] != raw {
		t.Fatalf("conflict preread installed %+v", values)
	}
}

func TestNetworkInstallerMissingSaveConsentCacheAndRepairBoundary(t *testing.T) {
	directory := t.TempDir()
	observed := new(networkObservations)
	store := NewPreferencesStore(directory).WithNetworkInstaller(observed.install)
	initial, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	if values := observed.take(); len(values) != 1 || values[0] != (NetworkPreferences{}) {
		t.Fatalf("missing = %+v", values)
	}
	next := initial.Preferences
	next.Network = NetworkPreferences{ProxyMode: ProxyModeNone}
	if _, err := store.Save(0, next); err != nil {
		t.Fatal(err)
	}
	if values := observed.take(); len(values) != 2 || values[0] != (NetworkPreferences{}) || values[1] != next.Network {
		t.Fatalf("save = %+v", values)
	}
	consent, err := store.UsageReportingConsentReusing(nil)
	if err != nil {
		t.Fatal(err)
	}
	observed.take()
	if _, err := store.UsageReportingConsentReusing(consent); err != nil {
		t.Fatal(err)
	}
	if values := observed.take(); len(values) != 1 || values[0] != next.Network {
		t.Fatalf("consent cache = %+v", values)
	}
	if err := os.WriteFile(store.Path(), []byte(`{"broken":`), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := store.RecoverMalformed(); err != nil {
		t.Fatal(err)
	}
	if values := observed.take(); len(values) != 0 {
		t.Fatalf("repair success unexpectedly installed %+v", values)
	}
}

func TestNetworkInstallerRuntimeSalvageIsMemoryOnly(t *testing.T) {
	directory := t.TempDir()
	data := []byte(`{"format_version":1,"revision":12,"preferences":{"network":{"proxy_mode":"none","proxy_server":""},"page_size":"invalid"}}`)
	if err := os.WriteFile(filepath.Join(directory, "preferences.json"), data, 0600); err != nil {
		t.Fatal(err)
	}
	observed := new(networkObservations)
	store := NewPreferencesStore(directory).WithNetworkInstaller(observed.install)
	value, err := store.LoadForRuntimeWithoutWriting()
	if err != nil || value.LoadError == nil {
		t.Fatalf("salvage = %+v, %v", value, err)
	}
	if values := observed.take(); len(values) != 1 || values[0].ProxyMode != ProxyModeNone {
		t.Fatalf("salvage policy = %+v", values)
	}
	after, err := os.ReadFile(store.Path())
	if err != nil || string(after) != string(data) {
		t.Fatalf("salvage changed file: %v", err)
	}
}

func TestNetworkInstallersDoNotCrossConcurrentStores(t *testing.T) {
	var work sync.WaitGroup
	observed := [2]*networkObservations{new(networkObservations), new(networkObservations)}
	policies := [2]NetworkPreferences{{ProxyMode: ProxyModeNone}, {ProxyMode: ProxyModeCustom, ProxyServer: "127.0.0.1:7890"}}
	for i := range policies {
		directory := t.TempDir()
		networkDocument(t, directory, 7, policies[i])
		store := NewPreferencesStore(directory).WithNetworkInstaller(observed[i].install)
		work.Go(func() {
			for range 20 {
				if _, err := store.Load(); err != nil {
					t.Error(err)
					return
				}
			}
		})
	}
	work.Wait()
	for i := range policies {
		values := observed[i].take()
		if len(values) != 20 {
			t.Fatalf("store %d installed %d times", i, len(values))
		}
		for _, value := range values {
			if value != policies[i] {
				t.Fatalf("store %d received another policy: %+v", i, value)
			}
		}
	}
}
