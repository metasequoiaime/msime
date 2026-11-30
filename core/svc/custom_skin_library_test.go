package svc

import (
	"context"
	"testing"

	"msime/core/wire"
)

func TestCustomSkinLibraryUsesGoStorage(t *testing.T) {
	c := wire.New(wire.Options{})
	defer c.Close()
	customSkinLibraryRegister(c, nil)
	directory := t.TempDir()
	create := `{"directory":"` + directory + `","action":{"operation":"create","name":"合成","design":{}}}`
	raw, err := c.Call(context.Background(), "custom_skin_library", []byte(create))
	if err != nil || len(raw) < 10 || string(raw)[:10] != `{"ok":true` {
		t.Fatalf("create = %s, err=%v", raw, err)
	}
	duplicate := `{"directory":"` + directory + `","action":{"operation":"create","name":"合成","design":{}}}`
	raw, err = c.Call(context.Background(), "custom_skin_library", []byte(duplicate))
	if err != nil || string(raw) != `{"error":"community_skin_duplicate_name","ok":false}` {
		t.Fatalf("duplicate = %s, err=%v", raw, err)
	}
}
