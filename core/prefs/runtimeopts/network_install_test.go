package runtimeopts

import (
	"errors"
	"testing"

	"msime/core/prefs"
)

func TestSyncedSaveInstallsThePolicyThatSurvivesPublishing(t *testing.T) {
	for _, test := range []struct {
		name     string
		failure  error
		rollback bool
	}{
		{"too-large", ErrTooLarge, true},
		{"other-publish-error", errors.New("synthetic publish failure"), false},
	} {
		t.Run(test.name, func(t *testing.T) {
			var values []prefs.NetworkPreferences
			store := prefs.NewPreferencesStore(t.TempDir()).WithNetworkInstaller(func(p prefs.NetworkPreferences) { values = append(values, p) })
			initial, err := store.Load()
			if err != nil {
				t.Fatal(err)
			}
			old := initial.Preferences
			old.Network = prefs.NetworkPreferences{ProxyMode: prefs.ProxyModeNone}
			saved, err := store.Save(initial.Revision, old)
			if err != nil {
				t.Fatal(err)
			}
			values = nil
			next := saved.Preferences
			next.Network = prefs.NetworkPreferences{ProxyMode: prefs.ProxyModeCustom, ProxyServer: "127.0.0.1:7890"}
			if _, err := SaveSynced(store, saved.Revision, next, func(prefs.Preferences) error { return test.failure }); err == nil {
				t.Fatal("publish unexpectedly succeeded")
			}
			var transitions []prefs.NetworkPreferences
			for _, value := range values {
				if len(transitions) == 0 || transitions[len(transitions)-1] != value {
					transitions = append(transitions, value)
				}
			}
			if len(transitions) < 2 || transitions[0] != old.Network || transitions[1] != next.Network {
				t.Fatalf("save installs = %+v", transitions)
			}
			want := next.Network
			if test.rollback {
				want = old.Network
				if len(transitions) != 3 {
					t.Fatalf("rollback installs = %+v", transitions)
				}
			} else if len(transitions) != 2 {
				t.Fatalf("failed publish rolled back: %+v", transitions)
			}
			if transitions[len(transitions)-1] != want {
				t.Fatalf("final policy = %+v", transitions)
			}
			current, err := store.Load()
			if err != nil || current.Preferences.Network != want {
				t.Fatalf("final disk = %+v, %v", current.Preferences.Network, err)
			}
		})
	}
}
