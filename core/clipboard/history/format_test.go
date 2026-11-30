package history

import (
	"errors"
	"path/filepath"
	"reflect"
	"testing"
)

// Checks of the file contract beyond the ported Rust tests: the bytes serde_json writes, the documents the Windows Server and the Linux C++ tools write, and what the untagged Rust decoder refuses.

func TestClipboardHistoryWritesTheBytesSerdeJSONWrites(t *testing.T) {
	empty := ""
	id := historyFormatCategoryID
	cases := []struct {
		name    string
		entries []Entry
		want    string
	}{
		{"none", nil, `[]`},
		{"empty slice", []Entry{}, `[]`},
		{"escapes", []Entry{{Text: "a<>&\u2028\u2029/\u007f\u0085x", TimestampMs: ^uint64(0), Pinned: true, CategoryID: &id}, {Text: "\u0007\u000c\b\t\n\r\u001f\"\\é😀", TimestampMs: 0}}, "[{\"text\":\"a<>&\u2028\u2029/\u007f\u0085x\",\"timestampMs\":18446744073709551615,\"pinned\":true,\"categoryId\":\"" + id + "\"},{\"text\":\"\\u0007\\f\\b\\t\\n\\r\\u001f\\\"\\\\é😀\",\"timestampMs\":0,\"pinned\":false}]"},
		{"empty category id is written", []Entry{{Text: "x", TimestampMs: 1, CategoryID: &empty}}, `[{"text":"x","timestampMs":1,"pinned":false,"categoryId":""}]`},
	}
	for _, c := range cases {
		got, err := marshalEntries(c.entries)
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != c.want {
			t.Errorf("%s:\n got %s\nwant %s", c.name, got, c.want)
		}
	}
}

const historyFormatCategoryID = "8c5c3b0e-6f1d-4f7a-9a51-3d2f1c0b9e7a"

func TestClipboardHistoryCategoriesWriteTheBytesSerdeJSONWrites(t *testing.T) {
	store := Open(filepath.Join(t.TempDir(), "history.json"))
	historyWrite(t, store.categoriesPath(), []byte(`[{"id":"`+historyFormatCategoryID+`","name":"合成"}]`))
	if !historyOK(t)(store.RenameCategory(historyFormatCategoryID, "改 \"名\"")) {
		t.Fatal("rename found nothing")
	}
	want := `[{"id":"` + historyFormatCategoryID + `","name":"改 \"名\""}]`
	if got := string(historyRead(t, store.categoriesPath())); got != want {
		t.Fatalf("catalog %s, want %s", got, want)
	}
	if !historyOK(t)(store.RemoveCategory(historyFormatCategoryID)) {
		t.Fatal("remove found nothing")
	}
	if got := string(historyRead(t, store.categoriesPath())); got != `[]` {
		t.Fatalf("empty catalog %s", got)
	}
}

func TestClipboardHistoryReadsTheCxxPlainArray(t *testing.T) {
	path := filepath.Join(t.TempDir(), "clipboard_history.json")
	// nlohmann::json(items).dump(): UTF-8 as is, controls as \u00xx, and the C++ side may store duplicates and trailing CR or NUL.
	historyWrite(t, path, []byte("[\"synthetic newest\",\"synthetic \\u0007bell\",\"synthetic newest\",\"家é\\r\\n\",\"synthetic trailing\\r\\u0000\",\"\",\"synthetic \\ud83d\\ude00\"]"))
	store := Open(path)
	if err := store.Load(); err != nil {
		t.Fatal(err)
	}
	historyExpectTexts(t, store, "synthetic newest", "synthetic \u0007bell", "家é\r\n", "synthetic trailing", "synthetic 😀")
	want := []uint64{7, 6, 4, 3, 1}
	for index, entry := range store.Entries() {
		if entry.TimestampMs != want[index] || entry.Pinned || entry.CategoryID != nil {
			t.Fatalf("entry %d is %+v", index, entry)
		}
	}
}

func TestClipboardHistoryDecodesLikeTheUntaggedRustEnum(t *testing.T) {
	id := historyFormatCategoryID
	accepted := []struct {
		document string
		want     []Entry
	}{
		{`[]`, []Entry{}},
		{" \n[ ] \n", []Entry{}},
		{`[{"text":"a","timestampMs":2,"pinned":false,"categoryId":null}]`, []Entry{{Text: "a", TimestampMs: 2}}},
		{`[{"pinned":true,"categoryId":"` + id + `","timestampMs":3,"text":"b"}]`, []Entry{{Text: "b", TimestampMs: 3, Pinned: true, CategoryID: &id}}},
		{`["x","y"]`, []Entry{{Text: "x", TimestampMs: 2}, {Text: "y", TimestampMs: 1}}},
	}
	for _, c := range accepted {
		if err := validateItemCount([]byte(c.document)); err != nil {
			t.Errorf("%s: count pass refused it: %v", c.document, err)
		}
		got, err := decodeHistory([]byte(c.document))
		if err != nil {
			t.Errorf("%s: %v", c.document, err)
			continue
		}
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: got %+v, want %+v", c.document, got, c.want)
		}
	}
	refused := []string{
		``,
		`{}`,
		`"text"`,
		`null`,
		`[null]`,
		`["a",{"text":"b","timestampMs":1,"pinned":false}]`,
		`[{"text":"a","timestampMs":1}]`,
		`[{"text":"a","timestampMs":1,"pinned":false,"extra":1}]`,
		`[{"text":"a","timestampMs":1,"pinned":false,"text":"b"}]`,
		`[{"text":"a","timestampMs":-1,"pinned":false}]`,
		`[{"text":"a","timestampMs":1.5,"pinned":false}]`,
		`[{"text":null,"timestampMs":1,"pinned":false}]`,
		`[{"text":"a","timestampMs":1,"pinned":0}]`,
		`["a"] x`,
		`["a"`,
		"[\"\xff\"]",
	}
	for _, document := range refused {
		_, decodeErr := decodeHistory([]byte(document))
		countErr := validateItemCount([]byte(document))
		if decodeErr == nil && countErr == nil {
			t.Errorf("%q was accepted", document)
		}
		for _, err := range []error{decodeErr, countErr} {
			if err != nil && !errors.Is(err, ErrInvalidData) {
				t.Errorf("%q: %v is not ErrInvalidData", document, err)
			}
		}
	}
}

func TestClipboardHistoryCategoryIDsParseAsUUIDParseStrDoes(t *testing.T) {
	for _, id := range []string{
		"8c5c3b0e-6f1d-4f7a-9a51-3d2f1c0b9e7a",
		"8C5C3B0E-6F1D-4F7A-9A51-3D2F1C0B9E7A",
		"8c5c3b0e6f1d4f7a9a513d2f1c0b9e7a",
		"{8c5c3b0e-6f1d-4f7a-9a51-3d2f1c0b9e7a}",
		"urn:uuid:8c5c3b0e-6f1d-4f7a-9a51-3d2f1c0b9e7a",
		"URN:UUID:8c5c3b0e-6f1d-4f7a-9a51-3d2f1c0b9e7a",
		"00000000-0000-0000-0000-000000000000",
	} {
		if !categoryIDIsValid(id) {
			t.Errorf("%s was refused", id)
		}
	}
	for _, id := range []string{
		"",
		"8c5c3b0e-6f1d-4f7a-9a51-3d2f1c0b9e7",
		"8c5c3b0e-6f1d-4f7a-9a51-3d2f1c0b9e7g",
		"8c5c3b0e6f1d-4f7a-9a51-3d2f1c0b9e7a-",
		"{8c5c3b0e6f1d4f7a9a513d2f1c0b9e7a}",
		"(8c5c3b0e-6f1d-4f7a-9a51-3d2f1c0b9e7a)",
		"urn:uuix:8c5c3b0e-6f1d-4f7a-9a51-3d2f1c0b9e7a",
		" 8c5c3b0e-6f1d-4f7a-9a51-3d2f1c0b9e7a",
	} {
		if categoryIDIsValid(id) {
			t.Errorf("%s was accepted", id)
		}
	}
	for range 64 {
		id, err := newCategoryID()
		if err != nil {
			t.Fatal(err)
		}
		if !categoryIDIsValid(id) || len(id) != 36 || id[14] != '4' || id != historyLowerASCII(id) || !(id[19] == '8' || id[19] == '9' || id[19] == 'a' || id[19] == 'b') {
			t.Fatalf("%s is not a lowercase hyphenated version 4 UUID", id)
		}
	}
}

func historyLowerASCII(value string) string {
	out := []byte(value)
	for index, c := range out {
		if 'A' <= c && c <= 'Z' {
			out[index] = c + 'a' - 'A'
		}
	}
	return string(out)
}
