package account

import (
	"errors"
	"os"
	"testing"
)

func TestFileSessionStoreAndroidSearchOnlyDataParent(t *testing.T) {
	file, err := os.Open("/data")
	if err == nil {
		_ = file.Close()
		t.Fatal("device test caller can read /data; run as the shell or app UID")
	}
	if !errors.Is(err, os.ErrPermission) {
		t.Fatalf("/data search-only prerequisite: %v", err)
	}
	store := NewFileSessionStorage(t.TempDir(), NativeLayout)
	if err := store.Save(syntheticSavedSession(t)); err != nil {
		t.Fatal(err)
	}
	if saved, err := store.Load(); err != nil || saved == nil {
		t.Fatalf("private store below search-only /data: %v", err)
	}
}
