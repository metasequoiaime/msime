//go:build unix

package catalog

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// TestResourceReaderRejectsSymlinkEscapesAndPackageAliases is resource_reader_rejects_symlink_escapes_and_package_aliases (crates/client-services/src/skin/catalog/tests.rs:968-998).
func TestResourceReaderRejectsSymlinkEscapesAndPackageAliases(t *testing.T) {
	root := t.TempDir()
	skin := resourceTestPackage(t, root)
	outside := t.TempDir()
	resourceTestWrite(t, filepath.Join(outside, "sample.png"), []byte("synthetic"))
	for link, target := range map[string]string{
		filepath.Join(skin, "escape.png"): filepath.Join(outside, "sample.png"),
		filepath.Join(skin, "escape"):     outside,
		filepath.Join(root, "alias"):      skin,
	} {
		if err := os.Symlink(target, link); err != nil {
			t.Fatal(err)
		}
	}
	for _, relative := range []string{"escape.png", "escape/sample.png"} {
		if _, err := ReadResource(root, "sample", relative, resourceTestCheck); !errors.Is(err, ErrResourceInvalidPath) {
			t.Errorf("%s: %v", relative, err)
		}
	}
	if _, err := ReadResource(root, "alias", "escape.png", resourceTestCheck); !errors.Is(err, ErrResourceInvalidPackage) {
		t.Errorf("alias: %v", err)
	}
	resourceTestWrite(t, filepath.Join(skin, "images", "local.png"), []byte("local"))
	if err := os.Symlink(filepath.Join(skin, "images", "local.png"), filepath.Join(skin, "local.png")); err != nil {
		t.Fatal(err)
	}
	if got, err := ReadResource(root, "sample", "local.png", resourceTestCheck); err != nil || !bytes.Equal(got.Bytes, []byte("local")) {
		t.Errorf("local link: %q, %v", got.Bytes, err)
	}
}
