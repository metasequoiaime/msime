package svc

import (
	"context"
	"testing"

	"msime/core/wire"
)

func TestNoticesRejectsInvalidRequestBeforeNetwork(t *testing.T) {
	c := wire.New(wire.Options{})
	defer c.Close()
	d := &Deps{}
	noticesRegister(c, d)
	raw, err := c.Call(context.Background(), "notices", []byte(`{"directory":"relative","platform":"windows"}`))
	if err != nil || string(raw) != `{"error":"invalid notice input","ok":false}` {
		t.Fatalf("invalid request = %s, err=%v", raw, err)
	}
}
