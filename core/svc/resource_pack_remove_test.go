package svc

import (
	"context"
	"testing"

	"msime/core/wire"
)

func TestResourcePackRemoveRejectsInvalidStateRoot(t *testing.T) {
	core := wire.New(wire.Options{})
	defer core.Close()
	resourcePackRemoveRegister(core, &Deps{})
	raw, err := core.Call(context.Background(), "resource_pack_remove", []byte(`{"state_root":"relative","pack":"japanese"}`))
	if err != nil || string(raw) != `{"error":"invalid state root","ok":false}` {
		t.Fatalf("response=%s err=%v", raw, err)
	}
}
