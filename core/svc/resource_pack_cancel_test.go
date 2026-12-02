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

func TestResourcePackCancelCallsRustForRustOwnedPack(t *testing.T) {
	rust := &resourcePackCancelRust{}
	raw := resourcePackCancel(&Request{Ctx: context.Background(), Method: "resource_pack_cancel", Params: []byte(`"voice-runtime-macos"`)}, rust)
	envelope, err := wire.ParseEnvelope(raw)
	if err != nil || !envelope.OK || !rust.called {
		t.Fatalf("cancel = %s, err=%v, rust=%v", raw, err, rust.called)
	}
}

func TestResourcePackCancelKeepsVoiceRuntimeInGo(t *testing.T) {
	rust := &resourcePackCancelRust{}
	raw := resourcePackCancel(&Request{Ctx: context.Background(), Method: "resource_pack_cancel", Params: []byte(`"voice-runtime"`)}, rust)
	if string(raw) != `{"ok":true,"value":null}` || rust.called {
		t.Fatalf("response=%s, Rust called=%v", raw, rust.called)
	}
}

func TestResourcePackCancelKeepsGoOwnedPackInGo(t *testing.T) {
	rust := &resourcePackCancelRust{}
	raw := resourcePackCancel(&Request{Ctx: context.Background(), Method: "resource_pack_cancel", Params: []byte(`"wubi"`)}, rust)
	envelope, err := wire.ParseEnvelope(raw)
	if err != nil || !envelope.OK || rust.called {
		t.Fatalf("cancel = %s, err=%v, rust=%v", raw, err, rust.called)
	}
}

func TestResourcePackCancelRejectsEmptyPack(t *testing.T) {
	raw := resourcePackCancel(&Request{Ctx: context.Background(), Method: "resource_pack_cancel", Params: []byte(`""`)}, nil)
	envelope, err := wire.ParseEnvelope(raw)
	if err != nil || envelope.OK || envelope.Err == nil || envelope.Err.Code != wire.CodeInvalidParams {
		t.Fatalf("empty cancel = %s, err=%v", raw, err)
	}
}
