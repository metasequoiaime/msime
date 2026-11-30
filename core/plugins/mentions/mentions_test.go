package mentions

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestStoreRoundTripsAndUsesRustDocumentShape(t *testing.T) {
	root := filepath.Join(t.TempDir(), "plugins")
	store := New(root)
	entries, err := store.Load()
	if err != nil || len(entries) != 0 {
		t.Fatalf("missing list = %#v, %v", entries, err)
	}
	want := []Entry{{Text: "张三", Key: "zhang'san", Phone: "13800138000"}, {Text: "Alice"}}
	if err := store.Save(want); err != nil {
		t.Fatal(err)
	}
	got, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("round trip = %#v, want %#v", got, want)
	}
	bytes, err := os.ReadFile(filepath.Join(root, documentName))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(bytes), `"format_version": 1`) || !strings.Contains(string(bytes), `"phone": ""`) {
		t.Fatalf("document shape = %s", bytes)
	}
}

func TestValidateEntryMatchesEngineLimits(t *testing.T) {
	tests := []Entry{
		{Text: "", Key: ""},
		{Text: "张三\nrm"},
		{Text: "张三", Key: "Zhang"},
		{Text: "张三", Key: "zhang''san"},
		{Text: "张三", Key: "zhang san"},
		{Text: "长", Phone: "bad\x00phone"},
	}
	for _, entry := range tests {
		if err := ValidateEntry(entry); err == nil || err.(*Error).Code != "mention_invalid" {
			t.Fatalf("entry %#v accepted with %v", entry, err)
		}
	}
	if err := ValidateEntry(Entry{Text: strings.Repeat("名", MaxTextUTF16)}); err != nil {
		t.Fatal(err)
	}
	if err := ValidateEntry(Entry{Text: strings.Repeat("名", MaxTextUTF16+1)}); err == nil {
		t.Fatal("overlong text accepted")
	}
}

func TestStoreRejectsMalformedDocumentsWithoutChangingSavedData(t *testing.T) {
	root := filepath.Join(t.TempDir(), "plugins")
	store := New(root)
	if err := store.Save([]Entry{{Text: "保留"}}); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, documentName)
	if err := os.WriteFile(path, []byte(`{"format_version":2,"entries":[]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := store.Load()
	var value *Error
	if !errors.As(err, &value) || value.Code != "mention_format" {
		t.Fatalf("malformed document error = %v", err)
	}
}
