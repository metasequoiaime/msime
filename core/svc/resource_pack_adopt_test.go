package svc

import (
	"context"
	"testing"

	"msime/core/wire"
)

func TestResourcePackAdoptRejectsInvalidRequest(t *testing.T) {
	core := wire.New(wire.Options{})
	defer core.Close()
	resourcePackAdoptRegister(core, &Deps{})
	for _, test := range []struct {
		params string
		want   string
	}{
		{`{"state_root":"relative","pack":"japanese","source":"/source"}`, `{"error":"invalid state root","ok":false}`},
		{`{"state_root":"/state","pack":"japanese","source":"relative"}`, `{"error":"invalid source","ok":false}`},
	} {
		raw, err := core.Call(context.Background(), "resource_pack_adopt", []byte(test.params))
		if err != nil || string(raw) != test.want {
			t.Fatalf("params %s = %s err=%v", test.params, raw, err)
		}
	}
}
