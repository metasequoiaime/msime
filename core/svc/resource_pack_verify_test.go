package svc

import (
	"context"
	"testing"

	"msime/core/wire"
)

func TestResourcePackVerifyRejectsInvalidRequestBeforeStorage(t *testing.T) {
	core := wire.New(wire.Options{})
	defer core.Close()
	resourcePackVerifyRegister(core, &Deps{})
	for _, params := range []string{`{"state_root":"relative","pack":"japanese"}`, `{"state_root":"/state","pack":"unknown"}`, `{}`} {
		raw, err := core.Call(context.Background(), "resource_pack_verify", []byte(params))
		if err != nil || len(raw) == 0 {
			t.Fatalf("params %s = %s, err=%v", params, raw, err)
		}
	}
}
