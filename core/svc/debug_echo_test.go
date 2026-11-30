package svc

import (
	"context"
	"testing"

	"msime/core/wire"
)

func TestDebugEchoPreservesJSONValueAndRejectsInvalidJSON(t *testing.T) {
	c := wire.New(wire.Options{})
	defer c.Close()
	debugEchoRegister(c, nil)

	raw, err := c.Call(context.Background(), "debug.echo", []byte(`{"z":1,"a":[true,null,"synthetic"]}`))
	if err != nil || string(raw) != `{"ok":true,"value":{"a":[true,null,"synthetic"],"z":1}}` {
		t.Fatalf("echo = %s (%v)", raw, err)
	}
	raw, err = c.Call(context.Background(), "debug.echo", []byte(`{"a":`))
	envelope, parseErr := wire.ParseEnvelope(raw)
	if err != nil || parseErr != nil || envelope.OK || envelope.Err == nil || envelope.Err.Code != wire.CodeInvalidParams {
		t.Fatalf("invalid echo = %s (%v)", raw, err)
	}
}
