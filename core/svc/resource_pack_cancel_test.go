package svc

import (
	"context"
	"testing"

	"msime/core/wire"
)

type resourcePackCancelRust struct {
	called bool
}

func (r *resourcePackCancelRust) Call(context.Context, string, []byte) ([]byte, error) {
	r.called = true
	return wire.EncodeOK(nil), nil
}

func TestResourcePackCancelKeepsAllPacksInGo(t *testing.T) {
	rust := &resourcePackCancelRust{}
	raw := resourcePackCancel(&Request{Ctx: context.Background(), Method: "resource_pack_cancel", Params: []byte(`"voice-runtime-macos"`)})
	envelope, err := wire.ParseEnvelope(raw)
	if err != nil || !envelope.OK || rust.called {
		t.Fatalf("cancel = %s, err=%v, rust=%v", raw, err, rust.called)
	}
}

func TestResourcePackCancelKeepsVoiceRuntimeInGo(t *testing.T) {
	raw := resourcePackCancel(&Request{Ctx: context.Background(), Method: "resource_pack_cancel", Params: []byte(`"voice-runtime"`)})
	if string(raw) != `{"ok":true,"value":null}` {
		t.Fatalf("response=%s", raw)
	}
}

func TestResourcePackCancelKeepsGoOwnedPackInGo(t *testing.T) {
	raw := resourcePackCancel(&Request{Ctx: context.Background(), Method: "resource_pack_cancel", Params: []byte(`"wubi"`)})
	envelope, err := wire.ParseEnvelope(raw)
	if err != nil || !envelope.OK {
		t.Fatalf("cancel = %s, err=%v", raw, err)
	}
}

func TestResourcePackCancelRejectsEmptyPack(t *testing.T) {
	raw := resourcePackCancel(&Request{Ctx: context.Background(), Method: "resource_pack_cancel", Params: []byte(`""`)})
	envelope, err := wire.ParseEnvelope(raw)
	if err != nil || envelope.OK || envelope.Err == nil || envelope.Err.Code != wire.CodeInvalidParams {
		t.Fatalf("empty cancel = %s, err=%v", raw, err)
	}
}
