package symbols

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func writePack(t *testing.T, root, id, name, groups string) string {
	t.Helper()
	pack := filepath.Join(root, "symbol_set", id)
	if err := os.MkdirAll(pack, 0o700); err != nil {
		t.Fatal(err)
	}
	manifest := fmt.Sprintf("schema_version = 1\nkind = \"symbol_set\"\nid = \"%s\"\nname = \"%s\"\nversion = \"1\"\nlicense = \"CC0-1.0\"\n%s", id, name, groups)
	if err := os.WriteFile(filepath.Join(pack, manifestName), []byte(manifest), 0o600); err != nil {
		t.Fatal(err)
	}
	return pack
}

func TestListSortsPackagesAndPreservesManifestGroups(t *testing.T) {
	root := t.TempDir()
	writePack(t, root, "math", "数学", "[[groups]]\ntab = \"symbols\"\ntitle = \"运算\"\nitems = [\"±\", \"×\"]\n[[groups]]\ntab = \"kaomoji\"\ntitle = \"算不出\"\nkeywords = \"suan\"\nitems = [\"(・_・;)\"]\n")
	writePack(t, root, "arrows", "箭头", "[[groups]]\ntab = \"symbols\"\ntitle = \"箭头\"\nitems = [\"→\"]\n")
	writePack(t, root, "broken", "坏的", "[[groups]]\ntab = \"emoji\"\ntitle = \"x\"\nitems = [\"x\"]\n")

	groups := List(root)
	if len(groups) != 3 {
		t.Fatalf("groups = %#v", groups)
	}
	if groups[0].Pack != "math" || groups[0].Title != "运算" || groups[0].Items[1] != "×" || groups[0].Keywords != "" {
		t.Fatalf("first group = %#v", groups[0])
	}
	if groups[1].Pack != "math" || groups[1].Tab != "kaomoji" || groups[1].Keywords != "suan" {
		t.Fatalf("second group = %#v", groups[1])
	}
	if groups[2].Pack != "arrows" || groups[2].Title != "箭头" {
		t.Fatalf("third group = %#v", groups[2])
	}
}

func TestListIgnoresInvalidSymbolPacks(t *testing.T) {
	root := t.TempDir()
	valid := "[[groups]]\ntab = \"symbols\"\ntitle = \"有效\"\nitems = [\"✓\"]\n"
	writePack(t, root, "valid", "有效", valid)
	for _, fixture := range []struct {
		id     string
		groups string
	}{
		{"duplicate-title", "[[groups]]\ntab = \"symbols\"\ntitle = \"重复\"\nitems = [\"a\"]\n[[groups]]\ntab = \"symbols\"\ntitle = \"重复\"\nitems = [\"b\"]\n"},
		{"duplicate-item", "[[groups]]\ntab = \"symbols\"\ntitle = \"重复项\"\nitems = [\"a\", \"a\"]\n"},
		{"unknown-key", "[[groups]]\ntab = \"symbols\"\ntitle = \"未知键\"\nitems = [\"a\"]\nextra = true\n"},
		{"bad-permissions", "permissions = [\"network\"]\n[[groups]]\ntab = \"symbols\"\ntitle = \"权限\"\nitems = [\"a\"]\n"},
	} {
		writePack(t, root, fixture.id, fixture.id, fixture.groups)
	}
	if groups := List(root); len(groups) != 1 || groups[0].Pack != "valid" {
		t.Fatalf("groups = %#v", groups)
	}
}

func TestListRejectsUnsafePackEntries(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows 创建符号链接需要额外权限")
	}
	root := t.TempDir()
	realPack := writePack(t, root, "real", "真实", "[[groups]]\ntab = \"symbols\"\ntitle = \"真实\"\nitems = [\"a\"]\n")
	if err := os.Symlink(realPack, filepath.Join(root, "symbol_set", "link")); err != nil {
		t.Fatal(err)
	}
	if groups := List(root); len(groups) != 1 || groups[0].Pack != "real" {
		t.Fatalf("groups = %#v", groups)
	}

	tooMany := writePack(t, root, "too-many-files", "文件过多", "[[groups]]\ntab = \"symbols\"\ntitle = \"文件过多\"\nitems = [\"a\"]\n")
	for i := 0; i < maxFiles; i++ {
		name := fmt.Sprintf("file-%02d.txt", i)
		if err := os.WriteFile(filepath.Join(tooMany, name), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if groups := List(root); len(groups) != 1 || groups[0].Pack != "real" {
		t.Fatalf("groups after file limit = %#v", groups)
	}

	large := writePack(t, root, "large", "过大", "[[groups]]\ntab = \"symbols\"\ntitle = \"过大\"\nitems = [\"a\"]\n")
	if err := os.WriteFile(filepath.Join(large, manifestName), []byte(strings.Repeat("#", manifestLimit+1)), 0o600); err != nil {
		t.Fatal(err)
	}
	if groups := List(root); len(groups) != 1 || groups[0].Pack != "real" {
		t.Fatalf("groups after manifest limit = %#v", groups)
	}
}

func TestListRejectsUnusedFilesAndOversizedNotices(t *testing.T) {
	root := t.TempDir()
	groups := "[[groups]]\ntab=\"symbols\"\ntitle=\"合成\"\nitems=[\"✓\"]\n"
	writePack(t, root, "valid", "有效", groups)
	for _, tc := range []struct {
		id, name string
		data     []byte
	}{{"unused", "unused.bin", []byte("synthetic")}, {"notice", "NOTICE.md", make([]byte, 64*1024+1)}} {
		directory := writePack(t, root, tc.id, "应拒绝", groups)
		if err := os.WriteFile(filepath.Join(directory, tc.name), tc.data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	loaded := List(root)
	if len(loaded) != 1 || loaded[0].Pack != "valid" {
		t.Fatalf("invalid files reached symbol panel: %#v", loaded)
	}
}
