package svc

import (
	"context"
	"testing"

	"msime/core/netx"
	"msime/core/wire"
)

func TestEnsureAnonymousAccountWithAgentRejectsInvalidAgentBeforeNetwork(t *testing.T) {
	network := netx.NewService(netx.Options{})
	defer network.Close()
	c := wire.New(wire.Options{})
	defer c.Close()
	accountAccessTokenRegister(c, &Deps{Network: network})
	raw, err := c.Call(context.Background(), "ensure_anonymous_account_with_agent", []byte(`{"directory":"/absolute/synthetic","client_agent":"invalid"}`))
	if err != nil || string(raw) != `{"error":"account_invalid","ok":false}` {
		t.Fatalf("got %s, err=%v", raw, err)
	}
}
