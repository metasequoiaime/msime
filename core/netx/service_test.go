package netx_test

import (
	"os"
	"path/filepath"
	"sync"
	"testing"

	"msime/core/netx"
	"msime/core/prefs"
)

func TestPolicyGenerationPreservesRawValuesAndOldSnapshots(t *testing.T) {
	s := new(netx.Service)
	if got := s.Snapshot(); got != (netx.Snapshot{}) {
		t.Fatal(got)
	}
	s.Install(prefs.NetworkPreferences{})
	if s.Snapshot().Generation != 0 {
		t.Fatal("unchanged factory policy advanced the generation")
	}
	a := prefs.NetworkPreferences{ProxyMode: prefs.ProxyModeCustom, ProxyServer: " http://127.0.0.1:7890 "}
	s.Install(a)
	first := s.Snapshot()
	if first.Network != a || first.Generation != 1 {
		t.Fatal(first)
	}
	s.Install(a)
	if s.Snapshot() != first {
		t.Fatal("identical raw policy invalidated the pool generation")
	}
	b := a
	b.ProxyServer = "http://127.0.0.1:7890"
	s.Install(b)
	if got := s.Snapshot(); got.Network != b || got.Generation != 2 {
		t.Fatalf("normalization merged distinct raw policies: %+v", got)
	}
	s.Install(a)
	if got := s.Snapshot(); got.Network != a || got.Generation != 3 {
		t.Fatalf("A-B-A reused an obsolete generation: %+v", got)
	}
	if first.Network != a || first.Generation != 1 {
		t.Fatal("install mutated an in-flight snapshot")
	}
}

func TestConcurrentInstallAndReadNeverMixGenerations(t *testing.T) {
	s := new(netx.Service)
	a := prefs.NetworkPreferences{ProxyMode: prefs.ProxyModeNone}
	b := prefs.NetworkPreferences{ProxyMode: prefs.ProxyModeCustomRequired, ProxyServer: "127.0.0.1:7891"}
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() {
			for range 200 {
				got := s.Snapshot()
				want := prefs.NetworkPreferences{}
				if got.Generation != 0 {
					want = b
					if got.Generation%2 == 1 {
						want = a
					}
				}
				if got.Network != want {
					t.Errorf("mixed snapshot: %+v", got)
					return
				}
			}
		})
	}
	for range 100 {
		s.Install(a)
		s.Install(b)
	}
	wg.Wait()
	if got := s.Snapshot(); got.Generation != 200 || got.Network != b {
		t.Fatal(got)
	}
}

func TestStoresInstallIntoTheirOwnServicesIncludingCacheAndConflict(t *testing.T) {
	directory := t.TempDir()
	a, b := new(netx.Service), new(netx.Service)
	base := prefs.NewPreferencesStore(directory)
	first, second := base.WithNetworkInstaller(a.Install), base.WithNetworkInstaller(b.Install)
	initial, err := first.LoadReusing(nil)
	if err != nil {
		t.Fatal(err)
	}
	next := initial.Snapshot.Preferences
	next.Network = prefs.NetworkPreferences{ProxyMode: prefs.ProxyModeNone}
	saved, err := first.Save(initial.Snapshot.Revision, next)
	if err != nil {
		t.Fatal(err)
	}
	if a.Snapshot().Network != next.Network || b.Snapshot() != (netx.Snapshot{}) {
		t.Fatal("save crossed service ownership")
	}
	loaded, err := second.LoadReusing(nil)
	if err != nil {
		t.Fatal(err)
	}
	if b.Snapshot().Network != next.Network {
		t.Fatal("second service missed a real read")
	}
	b.Install(prefs.NetworkPreferences{ProxyMode: prefs.ProxyModeCustomRequired})
	if _, err := second.LoadReusing(loaded); err != nil {
		t.Fatal(err)
	}
	if b.Snapshot().Network != next.Network {
		t.Fatal("cache hit skipped policy installation")
	}
	a.Install(prefs.NetworkPreferences{})
	if _, err := first.Save(saved.Revision+1, next); prefs.PreferencesErrorKindOf(err) != prefs.PreferencesConflict {
		t.Fatalf("CAS = %v", err)
	}
	if a.Snapshot().Network != next.Network {
		t.Fatal("CAS conflict skipped the policy from its preread")
	}
}

func TestRuntimeSalvageAndRepairKeepTheirDistinctInstallBoundaries(t *testing.T) {
	directory := t.TempDir()
	s := new(netx.Service)
	store := prefs.NewPreferencesStore(directory).WithNetworkInstaller(s.Install)
	raw := []byte(`{"format_version":1,"revision":7,"preferences":{"network":{"proxy_mode":"future_mode","proxy_server":""}}}`)
	document := filepath.Join(directory, "preferences.json")
	if err := os.WriteFile(document, raw, 0600); err != nil {
		t.Fatal(err)
	}
	runtime, err := store.LoadForRuntime()
	if err != nil || runtime.LoadError == nil {
		t.Fatalf("salvage = %+v, %v", runtime, err)
	}
	if got := s.Snapshot().Network; got.ProxyMode != prefs.ProxyModeCustomRequired || got.ProxyServer != "" {
		t.Fatalf("runtime downgrade lost required proxy: %+v", got)
	}
	if got, err := os.ReadFile(document); err != nil || string(got) != string(raw) {
		t.Fatal("runtime salvage rewrote the document", err)
	}
	s.Install(prefs.NetworkPreferences{ProxyMode: prefs.ProxyModeNone})
	before := s.Snapshot()
	repaired, err := store.Recover()
	if err != nil || !repaired.Recovered {
		t.Fatalf("repair = %+v, %v", repaired, err)
	}
	if got := s.Snapshot(); got != before {
		t.Fatalf("repair added an install absent from the original contract: %+v", got)
	}
	if _, err := store.Load(); err != nil {
		t.Fatal(err)
	}
	if s.Snapshot().Network != repaired.Snapshot.Preferences.Network {
		t.Fatal("normal post-repair read did not install its policy")
	}
}
