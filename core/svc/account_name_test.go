package svc

import (
	"context"
	"testing"

	"msime/core/wire"
)

func TestAccountNameReturnsSharedPresentation(t *testing.T) {
	c := wire.New(wire.Options{})
	defer c.Close()
	accountNameRegister(c, &Deps{})
	raw, err := c.Call(context.Background(), "account_name", []byte(`{"name":"\ufeff 小鹿 \u3000","id":"abcdef12"}`))
	if err != nil || string(raw) != `{"ok":true,"value":{"normalized":"小鹿","preferred":"小鹿","valid":true,"maximum_chars":64,"maximum_utf16_units":128}}` {
		t.Fatalf("got %s, err=%v", raw, err)
	}
}
