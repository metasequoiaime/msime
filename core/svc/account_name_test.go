package svc

import (
	"context"
	"testing"

	"msime/core/wire"
)

type accountNameNativeFake struct {
	answer []byte
	calls  int
}

func (f *accountNameNativeFake) AccountName([]byte) ([]byte, error) {
	f.calls++
	return f.answer, nil
}

func TestAccountNameUsesNativeBoundaryWhenAvailable(t *testing.T) {
	c := wire.New(wire.Options{})
	defer c.Close()
	fake := &accountNameNativeFake{answer: []byte(`{"ok":true,"value":{"native":true}}`)}
	accountNameRegister(c, &Deps{AccountNameEngine: fake})
	raw, err := c.Call(context.Background(), "account_name", []byte(`{"name":"合成","id":"abcdef12"}`))
	if err != nil || string(raw) != string(fake.answer) || fake.calls != 1 {
		t.Fatalf("response=%s err=%v calls=%d", raw, err, fake.calls)
	}
}

func TestAccountNameReturnsSharedPresentation(t *testing.T) {
	c := wire.New(wire.Options{})
	defer c.Close()
	accountNameRegister(c, &Deps{})
	raw, err := c.Call(context.Background(), "account_name", []byte(`{"name":"\ufeff 小鹿 \u3000","id":"abcdef12"}`))
	if err != nil || string(raw) != `{"ok":true,"value":{"normalized":"小鹿","preferred":"小鹿","valid":true,"maximum_chars":64,"maximum_utf16_units":128}}` {
		t.Fatalf("got %s, err=%v", raw, err)
	}
}
