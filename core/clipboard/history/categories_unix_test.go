//go:build unix

package history

import (
	"os"
	"path/filepath"
	"testing"

	"msime/core/base/pathtrust/pathtrusttest"
)

// catalog_symlink_is_rejected_and_files_are_private
func TestClipboardHistoryCategoryCatalogSymlinkIsRejectedAndFilesArePrivate(t *testing.T) {
	directory := t.TempDir()
	history := historyCategoryStore(directory)
	category := historyCategory(t)(history.AddCategory("合成"))
	info, err := os.Stat(history.categoriesPath())
	if err != nil {
		t.Fatal(err)
	}
	if mode := info.Mode().Perm(); mode != 0o600 {
		t.Fatalf("catalog mode %o, want 600", mode)
	}
	outside := filepath.Join(directory, "outside.json")
	if err := os.WriteFile(outside, []byte("[]"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(history.categoriesPath()); err != nil {
		t.Fatal(err)
	}
	if err := pathtrusttest.UntrustedSymlink(outside, history.categoriesPath()); err != nil {
		t.Fatal(err)
	}
	if _, err := history.RemoveCategory(category.ID); err == nil {
		t.Fatal("remove through a linked catalog succeeded")
	}
	if got := string(historyRead(t, outside)); got != "[]" {
		t.Fatalf("the outside file became %q", got)
	}
}
