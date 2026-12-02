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
