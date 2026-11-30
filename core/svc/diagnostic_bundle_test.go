package svc

import (
	"context"
	"testing"

	"msime/core/wire"
)

func TestDiagnosticBundleRejectsMalformedRequestBeforeStorage(t *testing.T) {
	c := wire.New(wire.Options{})
	defer c.Close()
	diagnosticBundleRegister(c, nil)
	for _, params := range []string{`{}`, `{"state_root":"relative"}`, `{"state_root":"/synthetic","include":{"unexpected":true}}`} {
		raw, err := c.Call(context.Background(), "diagnostic_bundle", []byte(params))
		if err != nil || string(raw) != `{"error":"diagnostics_invalid","ok":false}` {
			t.Fatalf("request = %s, err=%v", raw, err)
		}
	}
}
