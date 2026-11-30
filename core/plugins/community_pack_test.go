package plugins

import (
	"archive/zip"
	"bytes"
	"errors"
	"math/rand"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"testing"
	"time"
)

func installedPack(t *testing.T, kind, content string, files map[string][]byte) string {
	t.Helper()
	root := t.TempDir()
	dir := filepath.Join(root, kind, "synthetic")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "plugin.toml"), []byte(manifest(kind, content)), 0600); err != nil {
		t.Fatal(err)
	}
	for name, data := range files {
		if err := os.WriteFile(filepath.Join(dir, name), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func TestCommunityPackIsDeterministicAndUsesFixedHeaders(t *testing.T) {
	root := installedPack(t, "effect", "[effect]\nstyle=\"sparks\"", map[string][]byte{"NOTICE.md": []byte("synthetic notice"), ".hidden": []byte("ignored")})
	first, err := PackCommunity(root, Effect, "synthetic")
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, "effect", "synthetic", "NOTICE.md")
	when := time.Now().Add(24 * time.Hour)
	if err := os.Chtimes(path, when, when); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, 0640); err != nil {
		t.Fatal(err)
	}
	second, err := PackCommunity(root, Effect, "synthetic")
	if err != nil || !bytes.Equal(first.Archive, second.Archive) || first.SHA256 != second.SHA256 {
		t.Fatalf("retry archive changed: %v", err)
	}
	reader, err := zip.NewReader(bytes.NewReader(first.Archive), int64(len(first.Archive)))
	if err != nil {
		t.Fatal(err)
	}
	names := []string{}
	for _, file := range reader.File {
		names = append(names, file.Name)
		if file.Mode().Perm() != 0644 || file.ModifiedDate != 0x21 || file.ModifiedTime != 0 || file.Method != zip.Deflate {
			t.Fatalf("unexpected archive header: %#v", file.FileHeader)
		}
	}
	if !sort.StringsAreSorted(names) || len(names) != 2 || first.Preview.FileCount != 2 || first.Preview.Size != len(first.Archive) {
		t.Fatalf("archive members: %v", names)
	}
	if _, err := ReadArchiveBytes(first.Archive); err != nil {
		t.Fatal(err)
	}
}

func TestCommunityPackSuggestionsTruncateBeforeTrimming(t *testing.T) {
	root := installedPack(t, "effect", "[effect]\nstyle=\"flash\"", nil)
	path := filepath.Join(root, "effect", "synthetic", "plugin.toml")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	data = bytes.Replace(data, []byte(`name = "合成插件"`), []byte(`name = " `+strings.Repeat("x", 40)+`"`), 1)
	data = bytes.Replace(data, []byte("[effect]"), []byte(`description = " `+strings.Repeat("d", 300)+`"`+"\n[effect]"), 1)
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	pack, err := PackCommunity(root, Effect, "synthetic")
	if err != nil || pack.Preview.SuggestedName != strings.Repeat("x", 31) || pack.Preview.SuggestedDescription != strings.Repeat("d", 279) {
		t.Fatalf("suggested fields: %#v %v", pack.Preview, err)
	}
}

func TestCommunityPackRejectsCaseCollisionsAndReservedNames(t *testing.T) {
	if runtime.GOOS == "linux" {
		root := installedPack(t, "effect", "[effect]\nstyle=\"flash\"", map[string][]byte{"NOTICE.md": nil, "notice.md": nil})
		_, err := PackCommunity(root, Effect, "synthetic")
		assertFailure(t, err, "plugin_invalid", "有文件名只差大小写")
	}
	_, err := PackCommunity(t.TempDir(), PhraseTable, "latex-symbols")
	assertFailure(t, err, "plugin_reserved", "")
	_, err = PackCommunity(t.TempDir(), Effect, "../outside")
	assertFailure(t, err, "plugin_invalid", "插件 id 无效")
	_, err = PackCommunity(t.TempDir(), Script, "synthetic")
	if Script.Supported() {
		if !errors.Is(err, ErrNeedsNative) {
			t.Fatalf("unported validator: %v", err)
		}
	} else {
		assertFailure(t, err, "plugin_community_kind", "")
	}
}

func TestCommunityPackStopsAtArchiveLimit(t *testing.T) {
	data := make([]byte, 9*1024*1024)
	if _, err := rand.New(rand.NewSource(71)).Read(data); err != nil {
		t.Fatal(err)
	}
	copy(data, []byte("OggS00000000"))
	root := installedPack(t, "music", "[music]\ntracks=[\"track.ogg\"]", map[string][]byte{"track.ogg": data})
	_, err := PackCommunity(root, Music, "synthetic")
	assertFailure(t, err, "plugin_community_too_large", "")
}
