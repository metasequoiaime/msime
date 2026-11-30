package svc

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/go-json-experiment/json/jsontext"
	"msime/core/wire"
)

type cloudClipboardE2ETestCodec struct{}

func (cloudClipboardE2ETestCodec) E2EDrive([]byte) (jsontext.Value, error) {
	return jsontext.Value(`{"state":"synthetic"}`), nil
}

func (cloudClipboardE2ETestCodec) E2EHasIdentity(string, string) (bool, error) { return true, nil }

func (cloudClipboardE2ETestCodec) E2EOtherIdentity(string, *string, string) (*string, error) {
	return nil, nil
}

func TestCloudClipboardE2EUsesInjectedCodec(t *testing.T) {
	raw := cloudClipboardE2E(&Request{
		Ctx:    context.Background(),
		Method: "cloud_clipboard_e2e",
		Params: []byte(`{"start":{"op":"status"}}`),
	}, &Deps{E2ECodec: cloudClipboardE2ETestCodec{}})
	if string(raw) != `{"ok":true,"value":{"state":"synthetic"}}` {
		t.Fatalf("response=%s", raw)
	}
}

func TestCloudClipboardE2ERejectsBoundsBeforeCodec(t *testing.T) {
	raw := cloudClipboardE2E(&Request{Ctx: context.Background(), Method: "cloud_clipboard_e2e", Params: make([]byte, cloudClipboardE2ERequestLimit+1)}, &Deps{E2ECodec: cloudClipboardE2ETestCodec{}})
	if string(raw) != `{"error":"invalid cloud clipboard e2e buffer","ok":false}` {
		t.Fatalf("response=%s", raw)
	}
}

func TestCloudClipboardE2EWithoutEngineDoesNotCallRust(t *testing.T) {
	fallback := wire.New(wire.Options{})
	defer fallback.Close()
	method := wire.Method{Name: "cloud_clipboard_e2e", Shape: wire.ShapeBuf, Args: []wire.Arg{{Name: "request", Enc: wire.EncJSON}}}
	called := false
	fallback.Handle(method, func(context.Context, json.RawMessage) (any, error) {
		called = true
		return map[string]string{"owner": "rust"}, nil
	})
	raw := cloudClipboardE2E(&Request{Ctx: context.Background(), Method: "cloud_clipboard_e2e", Params: []byte(`{"start":{}}`)}, &Deps{Rust: fallback})
	if string(raw) != `{"error":"engine_unavailable","ok":false}` {
		t.Fatalf("response=%s", raw)
	}
	if called {
		t.Fatal("cloud_clipboard_e2e called Rust after fallback removal")
	}
}
