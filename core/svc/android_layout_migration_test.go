package svc

import (
	"encoding/json"
	"strings"
	"testing"

	"msime/core/prefs"
)

func TestAndroidLayoutMigrationUsesGoPreferenceStore(t *testing.T) {
	directory := t.TempDir()
	store := prefs.NewPreferencesStore(directory)
	if _, err := store.Save(0, prefs.DefaultPreferences()); err != nil {
		t.Fatal(err)
	}
	params := []byte(`{"directory":"` + directory + `","revision":1,"long_space":true,"number_row":true,"nine_key_symbols":["、","……"],"nine_key_digit_symbols":["="],"nine_key_swipe":"up"}`)
	raw := androidLayoutMigration(&Request{Method: "migrate_android_key_layout", Params: params})
	var envelope struct {
		OK    bool                      `json:"ok"`
		Value prefs.PreferencesSnapshot `json:"value"`
	}
	if err := json.Unmarshal(raw, &envelope); err != nil {
		t.Fatal(err)
	}
	if !envelope.OK || envelope.Value.Revision != 2 {
		t.Fatalf("migration = %s", raw)
	}
	if envelope.Value.Preferences.TouchTwentySixKeyStyle != prefs.TouchTwentySixKeyLongSpace || !envelope.Value.Preferences.TouchNumberRow || envelope.Value.Preferences.TouchNineKeySwipeDigits != prefs.TouchNineKeySwipeUp {
		t.Fatalf("migrated preferences = %+v", envelope.Value.Preferences)
	}
	if got := string(androidLayoutMigration(&Request{Method: "migrate_android_key_layout", Params: params})); got != `{"error":"preferences changed; reload before saving","ok":false}` {
		t.Fatalf("stale migration = %s", got)
	}
}

func TestAndroidLayoutMigrationRejectsMalformedRequests(t *testing.T) {
	for _, params := range []string{
		`{"directory":"relative","revision":1,"long_space":true,"number_row":false}`,
		`{"directory":"/synthetic","revision":1,"long_space":true}`,
		`{"directory":"/synthetic","revision":1,"long_space":true,"number_row":false,"extra":true}`,
	} {
		if got := string(androidLayoutMigration(&Request{Method: "migrate_android_key_layout", Params: []byte(params)})); got != `{"error":"invalid layout migration request","ok":false}` && got != `{"error":"preferences directory must be absolute","ok":false}` {
			t.Errorf("%s -> %s", params, got)
		}
	}
	if got := string(androidLayoutMigration(&Request{Method: "migrate_android_key_layout", Params: []byte(`{"directory":"/synthetic","revision":1,"long_space":true,"number_row":false,"nine_key_swipe":"future"}`)})); !strings.HasPrefix(got, `{"error":"preferences storage failed:`) {
		t.Fatalf("unknown swipe with unavailable directory = %s", got)
	}
}
