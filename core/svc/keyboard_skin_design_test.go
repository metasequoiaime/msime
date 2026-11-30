package svc

import (
	"bytes"
	"context"
	"testing"

	"msime/core/wire"
)

func TestKeyboardSkinDesignCatalogAndTemplate(t *testing.T) {
	core := wire.New(wire.Options{})
	defer core.Close()
	keyboardSkinDesignRegister(core, &Deps{})
	for _, request := range []string{`{"operation":"catalog"}`, `{"operation":"template","index":0}`, `{"operation":"reset"}`} {
		raw, err := core.Call(context.Background(), "keyboard_skin_design", []byte(request))
		if err != nil || !bytes.HasPrefix(raw, []byte(`{"ok":`)) {
			t.Fatalf("request %s response=%s err=%v", request, raw, err)
		}
	}
}

func TestKeyboardSkinDesignBackgroundAndContrastRejectInvalid(t *testing.T) {
	core := wire.New(wire.Options{})
	defer core.Close()
	keyboardSkinDesignRegister(core, &Deps{})
	valid := `{"operation":"background","index":0,"design":{"background":0,"keyBackground":16777215,"keyForeground":0,"accent":0,"actionBackground":0,"cornerRadius":8,"borderWidth":0,"shadow":0,"pattern":0,"monospaced":false}}`
	raw, err := core.Call(context.Background(), "keyboard_skin_design", []byte(valid))
	if err != nil || string(raw) == `{"error":"keyboard_skin_invalid","ok":false}` {
		t.Fatalf("valid background response=%s err=%v", raw, err)
	}
	raw, err = core.Call(context.Background(), "keyboard_skin_design", []byte(`{"operation":"optimize_contrast","design":{"pattern":9}}`))
	if err != nil || string(raw) != `{"error":"keyboard_skin_invalid","ok":false}` {
		t.Fatalf("invalid contrast response=%s err=%v", raw, err)
	}
}
