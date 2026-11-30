package svc

import (
	"context"
	"strings"
	"testing"

	"msime/core/wire"
)

func TestDoubaoAuthHeadersReturnsSensitiveHeadersWithoutEchoingInvalidSecrets(t *testing.T) {
	c := wire.New(wire.Options{})
	defer c.Close()
	doubaoAuthRegister(c, &Deps{})
	raw, err := c.Call(context.Background(), "doubao_auth_headers", []byte(`{"auth_mode":"legacy","app_id":"synthetic-app","token":"synthetic-token","resource_id":"fixture-resource"}`))
	if err != nil || !strings.Contains(string(raw), `"x-api-app-key"`) || !strings.Contains(string(raw), `"x-api-access-key"`) {
		t.Fatalf("legacy response = %s, err=%v", raw, err)
	}
	raw, err = c.Call(context.Background(), "doubao_auth_headers", []byte(`{"auth_mode":"api_key","token":"密钥","resource_id":"fixture-resource"}`))
	if err != nil || string(raw) != `{"error":"invalid Doubao authentication configuration","ok":false}` || strings.Contains(string(raw), "密钥") {
		t.Fatalf("invalid response = %s, err=%v", raw, err)
	}
}
