package svc

import (
	"context"
	"testing"

	"msime/core/wire"
)

func TestNiuTransTranslationHTTPRequestKeepsConfigurationErrors(t *testing.T) {
	c := wire.New(wire.Options{})
	defer c.Close()
	niutransTranslationHTTPRegister(c, &Deps{})
	invalid, err := c.Call(context.Background(), "niutrans_translation_http_request", []byte(`{"config":{"enabled":true,"app_id":"app-id","apikey":"<placeholder>"},"text":"hello","source_language":"en","target_language":"zh","timestamp":"1704067200000"}`))
	if err != nil || string(invalid) != `{"error":"invalid NiuTrans parameters","ok":false}` {
		t.Fatalf("invalid config = %s, err=%v", invalid, err)
	}
	disabled, err := c.Call(context.Background(), "niutrans_translation_http_request", []byte(`{"config":{"enabled":false},"text":"hello","source_language":"en","target_language":"zh","timestamp":"1704067200000"}`))
	if err != nil || string(disabled) != `{"ok":true,"value":null}` {
		t.Fatalf("disabled = %s, err=%v", disabled, err)
	}
}
