package textfile

import (
	"os"
	"path/filepath"
	"testing"
	"unicode/utf16"

	"github.com/nsgo-dev/nsgo/core"
	"golang.org/x/text/encoding/simplifiedchinese"
)

func TestDecodeReadsTheEncodingsWordListsComeIn(t *testing.T) {
	const text = "你好\tni'hao\n"
	le := []byte{0xff, 0xfe}
	be := []byte{0xfe, 0xff}
	for _, u := range utf16.Encode([]rune(text)) {
		le = append(le, byte(u), byte(u>>8))
		be = append(be, byte(u>>8), byte(u))
	}
	gb, err := simplifiedchinese.GB18030.NewEncoder().Bytes([]byte(text))
	if err != nil {
		t.Fatal(err)
	}
	for name, data := range map[string][]byte{
		"utf-8":     []byte(text),
		"utf-8 bom": append([]byte{0xef, 0xbb, 0xbf}, text...),
		"utf-16le":  le,
		"utf-16be":  be,
		"gb18030":   gb,
	} {
		got, err := Decode(data)
		if err != nil || got != text {
			t.Errorf("%s: %q, %v", name, got, err)
		}
	}
	if _, err := Decode([]byte{0xef, 0xbb, 0xbf, 0xff}); err != ErrUndecodable {
		t.Errorf("broken UTF-8 after a BOM: %v", err)
	}
}

func TestReadRefusesAFileOverTheBoundAndRemovesAPhonesCopy(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "list.txt")
	if err := os.WriteFile(path, []byte("abcdef"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Read(core.File{Path: path}, 5); err != ErrTooLarge {
		t.Errorf("over the bound: %v", err)
	}
	data, err := Read(core.File{Path: path, Temporary: true}, 6)
	if err != nil || string(data) != "abcdef" {
		t.Errorf("read = %q, %v", data, err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Error("the temporary copy was kept")
	}
}

func TestSizeLabel(t *testing.T) {
	for n, want := range map[int]string{32 << 20: "32 MB", 1 << 20: "1 MB", 64 << 10: "64 KB", 1536 << 10: "1536 KB"} {
		if got := SizeLabel(n); got != want {
			t.Errorf("SizeLabel(%d) = %q, want %q", n, got, want)
		}
	}
}
