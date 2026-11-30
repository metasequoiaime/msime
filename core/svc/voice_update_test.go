package svc

import (
	"context"
	"testing"

	"msime/core/wire"
)

func TestVoiceProviderUpdateReturnsGoPatch(t *testing.T) {
	c := wire.New(wire.Options{})
	defer c.Close()
	voiceUpdateRegister(c, &Deps{})
	raw, err := c.Call(context.Background(), "voice_provider_update", []byte(`{"service":"voice.asr","provider":"local","current":{"provider":"openai","endpoint":"https://api.openai.com/v1/audio/transcriptions","model":"whisper-1","token":"synthetic-openai","tokens":{"local":"synthetic-unused"}}}`))
	if err != nil || string(raw) != `{"ok":true,"value":{"provider":"local","token":"","tokens":{"openai":"synthetic-openai"},"endpoint":"","model":""}}` {
		t.Fatalf("got %s, err=%v", raw, err)
	}
}
