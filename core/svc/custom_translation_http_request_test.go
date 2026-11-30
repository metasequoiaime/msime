package svc

import (
	"context"
	"testing"

	"msime/core/wire"
)

func TestCustomTranslationHTTPRequestKeepsConfigurationErrors(t *testing.T) {
	c := wire.New(wire.Options{})
	defer c.Close()
	customTranslationHTTPRegister(c, &Deps{})
	invalid, err := c.Call(context.Background(), "custom_translation_http_request", []byte(`{"config":{"enabled":true,"endpoint":"http://remote.synthetic.test/translate"},"text":"测试","source_language":"zh","target_language":"en"}`))
	if err != nil || string(invalid) != `{"error":"invalid custom translation parameters","ok":false}` {
		t.Fatalf("invalid config = %s, err=%v", invalid, err)
	}
	disabled, err := c.Call(context.Background(), "custom_translation_http_request", []byte(`{"config":{"enabled":false},"text":"测试","source_language":"zh","target_language":"en"}`))
	if err != nil || string(disabled) != `{"ok":true,"value":null}` {
		t.Fatalf("disabled = %s, err=%v", disabled, err)
	}
}
