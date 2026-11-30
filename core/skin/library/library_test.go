package library

import (
	"testing"

	"msime/core/prefs"
	"uuid"
)

func TestStoreMutatesAndNormalizesTheLibrary(t *testing.T) {
	store := New(t.TempDir())
	items, err := store.Create("  合成皮肤  ", prefs.DefaultTouchKeyboardSkinDesign())
	if err != nil || len(items) != 1 || items[0].Name != "合成皮肤" {
		t.Fatalf("create = %#v, err=%v", items, err)
	}
	id := items[0].ID
	if _, err := store.Create("合成皮肤", prefs.DefaultTouchKeyboardSkinDesign()); err == nil || err.(*Error).Kind != ErrorDuplicate {
		t.Fatalf("duplicate error = %v", err)
	}
	items, err = store.Rename(id, "新名字")
	if err != nil || items[0].Name != "新名字" {
		t.Fatalf("rename = %#v, err=%v", items, err)
	}
	items, err = store.Update(id, prefs.MintMorningTouchKeyboardSkinDesign())
	if err != nil || items[0].Design.Background != prefs.MintMorningTouchKeyboardSkinDesign().Background {
		t.Fatalf("update = %#v, err=%v", items, err)
	}
	items, err = store.Delete(id)
	if err != nil || len(items) != 0 {
		t.Fatalf("delete = %#v, err=%v", items, err)
	}
	if _, err := store.Delete(uuid.New()); err == nil || err.(*Error).Kind != ErrorNotFound {
		t.Fatalf("missing delete error = %v", err)
	}
}
