//go:build !windows

package prefs

import (
	"os"
	"testing"
)

func TestNetworkInstallerFailedWriteKeepsTheReadPolicy(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root bypasses the directory permission boundary")
	}
	directory := t.TempDir()
	old := NetworkPreferences{ProxyMode: ProxyModeCustom, ProxyServer: "127.0.0.1:7890"}
	networkDocument(t, directory, 7, old)
	observed := new(networkObservations)
	store := NewPreferencesStore(directory).WithNetworkInstaller(observed.install)
	loaded, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	observed.take()
	before, err := os.ReadFile(store.Path())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(directory, 0555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chmod(directory, 0700); err != nil {
			t.Error(err)
		}
	})
	next := loaded.Preferences
	next.Network = NetworkPreferences{ProxyMode: ProxyModeNone}
	if _, err := store.Save(loaded.Revision, next); PreferencesErrorKindOf(err) != PreferencesIo {
		t.Fatalf("write failure = %v", err)
	}
	if values := observed.take(); len(values) != 1 || values[0] != old {
		t.Fatalf("failed write installed %+v", values)
	}
	after, err := os.ReadFile(store.Path())
	if err != nil || string(after) != string(before) {
		t.Fatalf("failed write changed file: %v", err)
	}
}
