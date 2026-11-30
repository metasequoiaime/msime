package svc

import (
	"context"
	"testing"

	"msime/core/wire"
)

func TestVoiceLocalModelsReturnsCatalog(t *testing.T) {
	core := wire.New(wire.Options{})
	defer core.Close()
	voiceLocalModelsRegister(core, &Deps{})
	raw, err := core.Call(context.Background(), "voice_local_models", []byte(`{"root":"/models"}`))
	if err != nil {
		t.Fatal(err)
	}
	if len(raw) == 0 || !containsJSON(raw, `{"ok":true`) {
		t.Fatalf("response = %s", raw)
	}
	if !containsJSON(raw, `"default":"x-asr-zh-en-streaming"`) || !containsJSON(raw, `"id":"sense-voice-small"`) {
		t.Fatalf("catalog response = %s", raw)
	}
}

func TestVoiceLocalModelsRejectsRelativeRoot(t *testing.T) {
	core := wire.New(wire.Options{})
	defer core.Close()
	voiceLocalModelsRegister(core, &Deps{})
	raw, err := core.Call(context.Background(), "voice_local_models", []byte(`{"root":"relative"}`))
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) != `{"error":"invalid local model root","ok":false}` {
		t.Fatalf("response = %s", raw)
	}
}

func TestVoiceLocalModelRemoveUsesGoHandler(t *testing.T) {
	root := t.TempDir()
	core := wire.New(wire.Options{})
	defer core.Close()
	voiceLocalModelsRegister(core, &Deps{})
	params := []byte(`{"root":"` + root + `","id":"x-asr-zh-en-streaming"}`)
	raw, err := core.Call(context.Background(), "voice_local_model_remove", params)
	if err != nil || string(raw) != `{"ok":true,"value":null}` {
		t.Fatalf("remove = %s, err=%v", raw, err)
	}
}

func containsJSON(raw []byte, part string) bool {
	for i := 0; i+len(part) <= len(raw); i++ {
		if string(raw[i:i+len(part)]) == part {
			return true
		}
	}
	return false
}
