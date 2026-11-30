package svc

import (
	"context"
	"testing"

	"msime/core/wire"
)

func TestHelpcodeSchemasKeepsAbsolutePathAndEmptyListRules(t *testing.T) {
	c := wire.New(wire.Options{})
	defer c.Close()
	helpcodeSchemasRegister(c, &Deps{})
	invalid, err := c.Call(context.Background(), "helpcode_schemas", []byte(`{"resources":"relative","state_root":null}`))
	if err != nil || string(invalid) != `{"error":"resources path must be absolute","ok":false}` {
		t.Fatalf("invalid path = %s, err=%v", invalid, err)
	}
	directory := t.TempDir()
	valid, err := c.Call(context.Background(), "helpcode_schemas", []byte(`{"resources":"`+directory+`","state_root":null}`))
	if err != nil || string(valid) != `{"ok":true,"value":[]}` {
		t.Fatalf("empty schemas = %s, err=%v", valid, err)
	}
}
