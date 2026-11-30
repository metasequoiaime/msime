package svc

import (
	"context"
	"strings"
	"testing"
	"time"

	"msime/core/account"
	"msime/core/netx"
	"msime/core/wire"
)

func TestAccountAccessTokenUsesSavedLoginBeforeAnonymous(t *testing.T) {
	directory := t.TempDir()
	network := netx.NewService(netx.Options{})
	defer network.Close()
	accountStore := account.NewFileSessionStorage(directory, account.NativeLayout)
	if err := accountStore.Save(account.SavedSession{Tokens: account.Tokens{
		AccessToken: strings.Repeat("a", 64), RefreshToken: strings.Repeat("b", 64), TokenType: "Bearer", ExpiresIn: 900,
		User: account.User{ID: "synthetic-user"},
	}, ExpiresAtUnixMS: uint64(time.Now().Add(time.Hour).UnixMilli())}); err != nil {
		t.Fatal(err)
	}
	c := wire.New(wire.Options{})
	defer c.Close()
	accountAccessTokenRegister(c, &Deps{Network: network})
	raw, err := c.Call(context.Background(), "account_access_token", []byte(`{"directory":"`+directory+`"}`))
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) != `{"ok":true,"value":{"access_token":"`+strings.Repeat("a", 64)+`","user_id":"synthetic-user","anonymous":false}}` {
		t.Fatalf("got %s", raw)
	}
}

func TestEnsureAnonymousAccountUsesAnExistingSessionWithoutNetwork(t *testing.T) {
	directory := t.TempDir()
	store := account.NewAnonymousSessionStorage(directory)
	if err := store.Save(account.SavedSession{Tokens: account.Tokens{
		AccessToken: strings.Repeat("c", 64), RefreshToken: strings.Repeat("d", 64), TokenType: "Bearer", ExpiresIn: 900,
		User: account.User{ID: "anonymous-user"},
	}, ExpiresAtUnixMS: uint64(time.Now().Add(time.Hour).UnixMilli())}); err != nil {
		t.Fatal(err)
	}
	network := netx.NewService(netx.Options{})
	defer network.Close()
	c := wire.New(wire.Options{})
	defer c.Close()
	accountAccessTokenRegister(c, &Deps{Network: network})
	raw, err := c.Call(context.Background(), "ensure_anonymous_account", []byte(`"`+directory+`"`))
	if err != nil || string(raw) != `{"ok":true,"value":true}` {
		t.Fatalf("got %s, err=%v", raw, err)
	}
}

func TestAccountAccessTokenRejectsMobileStoreAndMissingDirectory(t *testing.T) {
	network := netx.NewService(netx.Options{})
	defer network.Close()
	c := wire.New(wire.Options{})
	defer c.Close()
	accountAccessTokenRegister(c, &Deps{Network: network})
	for _, params := range []string{`{}`, `{"session_store":7}`, `{"directory":"relative"}`} {
		raw, err := c.Call(context.Background(), "account_access_token", []byte(params))
		if err != nil {
			t.Fatal(err)
		}
		if string(raw) != `{"error":"account_invalid","ok":false}` {
			t.Fatalf("params %s: got %s", params, raw)
		}
	}
}
