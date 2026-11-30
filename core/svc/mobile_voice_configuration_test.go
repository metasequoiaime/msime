package svc

import (
	"context"
	"strings"
	"testing"

	"msime/core/prefs"
	"msime/core/wire"
)

func TestMobileVoiceConfigurationReadsDefaultsAndSavedPreferences(t *testing.T) {
	directory := t.TempDir()
	c := wire.New(wire.Options{})
	defer c.Close()
	mobileVoiceConfigurationRegister(c, &Deps{})

	raw, err := c.Call(context.Background(), "mobile_voice_configuration", []byte(`"`+directory+`"`))
	if err != nil || string(raw) != `{"ok":true,"value":{"provider":null,"polish":null,"punctuationMode":"auto"}}` {
		t.Fatalf("defaults = %s, err=%v", raw, err)
	}

	store := prefs.NewPreferencesStore(directory)
	snapshot, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	snapshot.Preferences.VoiceInput.ASRProvider = "local"
	snapshot.Preferences.VoiceInput.ASRModelPath = directory
	snapshot.Preferences.VoiceInput.PunctuationMode = "omit_trailing"
	if _, err := store.Save(snapshot.Revision, snapshot.Preferences); err != nil {
		t.Fatal(err)
	}
	raw, err = c.Call(context.Background(), "mobile_voice_configuration", []byte(`"`+directory+`"`))
	if err != nil || !containsAll(raw, `"provider":{"provider":"local"`, `"requestFormat":"local"`, `"modelPath":"`+directory+`"`, `"punctuationMode":"omit_trailing"`) {
		t.Fatalf("saved = %s, err=%v", raw, err)
	}
}

func containsAll(value []byte, parts ...string) bool {
	text := string(value)
	for _, part := range parts {
		if !strings.Contains(text, part) {
			return false
		}
	}
	return true
}
