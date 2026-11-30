package svc

import (
	"context"
	"testing"

	"msime/core/wire"
)

func TestMobileVoiceStatusMethodsReturnSharedRules(t *testing.T) {
	c := wire.New(wire.Options{})
	defer c.Close()
	voiceStatusRegister(c, &Deps{})
	raw, err := c.Call(context.Background(), "mobile_voice_status", []byte(`{"provider":"local","resolved":false,"platform_available":true,"model_ready":true,"runtime_ready":false}`))
	if err != nil || string(raw) != `{"ok":true,"value":{"status":"还需准备本地语音运行库，请在下方「本地识别准备」下载或导入"}}` {
		t.Fatalf("status = %s, err=%v", raw, err)
	}
	raw, err = c.Call(context.Background(), "mobile_voice_policy", []byte(`{"provider":"openai","auth_mode":" legacy "}`))
	if err != nil || string(raw) != `{"ok":true,"value":{"network":true,"legacy_auth":true}}` {
		t.Fatalf("policy = %s, err=%v", raw, err)
	}
}
