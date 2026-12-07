//go:build windows

package svc

import (
	"context"
	"testing"

	"msime/core/wire"
)

func TestWindowsHandwritingModelRequestUsesGoEngine(t *testing.T) {
	c := wire.New(wire.Options{})
	defer c.Close()
	windowsHandwritingRegister(c, &Deps{HandwritingEngine: &handwritingLocalEngineFake{}})
	raw, err := c.Call(context.Background(), "windows_handwriting", []byte(`{"operation":"recognize","model":"/synthetic/model","request":{"strokes":[{"points":[{"x":10,"y":10},{"x":10,"y":100}]}]}}`))
	if err != nil || string(raw) != `{"ok":true,"value":{"candidates":["甲","乙"]}}` {
		t.Fatalf("response=%s err=%v", raw, err)
	}
}

func TestWindowsHandwritingUnsupportedLanguageDoesNotFallBackToRust(t *testing.T) {
	c := wire.New(wire.Options{})
	defer c.Close()
	fallback := &remainingRustFake{}
	windowsHandwritingRegister(c, &Deps{Rust: fallback, HandwritingEngine: &handwritingLocalEngineFake{}})
	raw, err := c.Call(context.Background(), "windows_handwriting", []byte(`{"operation":"recognize","model":"/synthetic/model","request":{"language":"ja-JP","strokes":[{"points":[{"x":10,"y":10}]}]}}`))
	if err != nil || string(raw) != `{"error":"engine_unavailable","ok":false}` || fallback.called("windows_handwriting") {
		t.Fatalf("response=%s err=%v rust=%v", raw, err, fallback.called("windows_handwriting"))
	}
}

func TestWindowsHandwritingUnknownOperationDoesNotFallBackToRust(t *testing.T) {
	c := wire.New(wire.Options{})
	defer c.Close()
	fallback := &remainingRustFake{}
	windowsHandwritingRegister(c, &Deps{Rust: fallback})
	raw, err := c.Call(context.Background(), "windows_handwriting", []byte(`{"operation":"probe","model":"/synthetic/model","request":{"strokes":[]}}`))
	if err != nil || string(raw) != `{"error":"engine_unavailable","ok":false}` || fallback.called("windows_handwriting") {
		t.Fatalf("response=%s err=%v rust=%v", raw, err, fallback.called("windows_handwriting"))
	}
}
