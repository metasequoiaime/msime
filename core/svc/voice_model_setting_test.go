package svc

import (
	"context"
	"testing"

	"msime/core/wire"
)

func TestVoiceModelSettingCheckReusesPreferenceValidation(t *testing.T) {
	c := wire.New(wire.Options{})
	defer c.Close()
	voiceModelSettingRegister(c, &Deps{})
	raw, err := c.Call(context.Background(), "voice_model_setting_check", []byte(`{"asr_model_mirror":"https://mirror.example.test/","asr_model_path":"/Users/synthetic/model"}`))
	if err != nil || string(raw) != `{"ok":true,"value":{"asr_model_mirror":true,"asr_model_path":true}}` {
		t.Fatalf("valid = %s, err=%v", raw, err)
	}
	raw, err = c.Call(context.Background(), "voice_model_setting_check", []byte(`{"asr_model_mirror":"http://mirror.example.test","asr_model_path":"relative"}`))
	if err != nil || string(raw) != `{"ok":true,"value":{"asr_model_mirror":false,"asr_model_path":false}}` {
		t.Fatalf("invalid fields = %s, err=%v", raw, err)
	}
}
