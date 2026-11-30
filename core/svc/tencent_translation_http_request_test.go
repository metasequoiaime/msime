package svc

import (
	"context"
	"testing"

	"msime/core/wire"
)

func TestTencentTranslationHTTPRequestKeepsRequestAndConfigurationErrors(t *testing.T) {
	c := wire.New(wire.Options{})
	defer c.Close()
	tencentTranslationHTTPRegister(c, &Deps{})
	invalid, err := c.Call(context.Background(), "tencent_translation_http_request", []byte(`{"config":{"enabled":true},"texts":["测试"],"source_language":"zh","target_language":"en","timestamp":1704067200}`))
	if err != nil || string(invalid) != `{"error":"invalid Tencent parameters","ok":false}` {
		t.Fatalf("invalid config = %s, err=%v", invalid, err)
	}
	disabled, err := c.Call(context.Background(), "tencent_translation_http_request", []byte(`{"config":{"enabled":false},"texts":["测试"],"source_language":"zh","target_language":"en","timestamp":1704067200}`))
	if err != nil || string(disabled) != `{"ok":true,"value":null}` {
		t.Fatalf("disabled = %s, err=%v", disabled, err)
	}
}
