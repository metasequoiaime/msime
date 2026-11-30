package svc

import (
	"context"
	"path/filepath"
	"testing"

	"msime/core/prefs"
	"msime/core/wire"
)

func TestLocalTranslationSettingsUsesPreferencesCASAndSelectionRules(t *testing.T) {
	directory := t.TempDir()
	c := wire.New(wire.Options{})
	defer c.Close()
	localTranslationSettingsRegister(c, &Deps{})

	read, err := c.Call(context.Background(), "local_translation_settings", []byte(`{"directory":"`+directory+`"}`))
	if err != nil || string(read) != `{"ok":true,"value":{"local_translation":{"enabled":false,"target_language":"en"},"revision":0}}` {
		t.Fatalf("initial read = %s, err=%v", read, err)
	}
	update, err := c.Call(context.Background(), "local_translation_settings", []byte(`{"directory":"`+directory+`","update":{"expected_revision":0,"enabled":true,"target_language":"ja"}}`))
	if err != nil || string(update) != `{"ok":true,"value":{"local_translation":{"enabled":true,"target_language":"ja"},"revision":1}}` {
		t.Fatalf("update = %s, err=%v", update, err)
	}
	snapshot, err := prefs.NewPreferencesStore(filepath.Clean(directory)).Load()
	if err != nil {
		t.Fatal(err)
	}
	if !snapshot.Preferences.CandidateTranslations || snapshot.Preferences.TranslationAccount || snapshot.Preferences.TencentTmt.Enabled || snapshot.Preferences.Niutrans.Enabled || snapshot.Preferences.CustomTranslation.Enabled || snapshot.Preferences.TranslationAI {
		t.Fatalf("selection did not disable competing providers: %+v", snapshot.Preferences)
	}
	stale, err := c.Call(context.Background(), "local_translation_settings", []byte(`{"directory":"`+directory+`","update":{"expected_revision":0,"enabled":false,"target_language":"en"}}`))
	if err != nil || string(stale) != `{"error":"preferences changed; reload before saving","ok":false}` {
		t.Fatalf("stale update = %s, err=%v", stale, err)
	}
	invalid, err := c.Call(context.Background(), "local_translation_settings", []byte(`{"directory":"`+directory+`","update":{"expected_revision":1,"enabled":true,"target_language":"yue"}}`))
	if err != nil || string(invalid) != `{"error":"local translation target language is invalid","ok":false}` {
		t.Fatalf("invalid target = %s, err=%v", invalid, err)
	}
}
