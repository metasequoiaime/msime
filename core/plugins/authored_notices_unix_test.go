//go:build unix

package plugins

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"msime/core/base/storage"
)

func TestAuthoredNoticesUseOriginalRootAndPreserveBinaryBytes(t *testing.T) {
	base := t.TempDir()
	rootPath, outside := filepath.Join(base, "root"), filepath.Join(base, "outside")
	for _, root := range []string{rootPath, outside} {
		path := filepath.Join(root, "wordbook", "synthetic")
		if err := os.MkdirAll(path, 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(path, "LICENSE.txt"), []byte(root), 0600); err != nil {
			t.Fatal(err)
		}
	}
	path := filepath.Join(rootPath, "wordbook", "synthetic")
	wanted := []byte{0xff, 0x00, 0xfe}
	if err := os.WriteFile(filepath.Join(path, "LICENSE.txt"), wanted, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(path, "large.md"), bytes.Repeat([]byte("x"), 65537), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(path, "unreadable.md"), []byte("synthetic"), 0); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(path, ".hidden"), 0700); err != nil {
		t.Fatal(err)
	}
	root, err := storage.OpenPrivateDirectory(rootPath)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	if err := os.Rename(rootPath, rootPath+"-moved"); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, rootPath); err != nil {
		t.Fatal(err)
	}
	files := ReadAuthoredNotices(root, Wordbook, "synthetic")
	if !bytes.Equal(files["LICENSE.txt"], wanted) {
		t.Fatalf("followed replaced root: %#v", files)
	}
	if _, exists := files["large.md"]; exists {
		t.Fatal("oversized notice preserved")
	}
	// root 运行测试时仍能读 mode 000，普通账号则必须跳过这一项。
	if os.Geteuid() != 0 {
		if _, exists := files["unreadable.md"]; exists {
			t.Fatal("unreadable notice preserved")
		}
	}
	if err := os.Symlink(filepath.Join(outside, "absent"), filepath.Join(rootPath+"-moved", "wordbook", "synthetic", "link")); err != nil {
		t.Fatal(err)
	}
	if files := ReadAuthoredNotices(root, Wordbook, "synthetic"); len(files) != 0 {
		t.Fatalf("invalid full listing retained notices: %#v", files)
	}
}
