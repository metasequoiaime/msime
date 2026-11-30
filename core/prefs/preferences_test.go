package prefs

import (
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"msime/core/base/sjson"
	"msime/core/edition"
)

// preferencesTestDecode reads a preferences document, failing the test when it does not read.
func preferencesTestDecode(t *testing.T, input string) Preferences {
	t.Helper()
	var p Preferences
	if err := sjson.Unmarshal([]byte(input), &p); err != nil {
		t.Fatalf("Unmarshal(%s): %v", input, err)
	}
	return p
}

// preferencesTestEdition looks an edition up, failing the test when there is none.
func preferencesTestEdition(t *testing.T, id string) *edition.Edition {
	t.Helper()
	e := edition.ByID(id)
	if e == nil {
		t.Fatalf("no edition %s", id)
	}
	return e
}

// preferencesTestAnswer is the Go side of a golden row.
func preferencesTestAnswer(t *testing.T, kind, input string) (string, string) {
	t.Helper()
	write := func(value any) (string, string) { return "OK", sectionsInputTestJSON(t, value) }
	decode := func(document string) (Preferences, error) {
		var p Preferences
		err := sjson.Unmarshal([]byte(document), &p)
		return p, err
	}
	disk := func(p Preferences) (string, string) {
		document, err := DocumentForDisk(1, 7, p)
		if err != nil {
			t.Fatalf("DocumentForDisk: %v", err)
		}
		written, err := sjson.MarshalPretty(document)
		if err != nil {
			t.Fatalf("MarshalPretty: %v", err)
		}
		return "OK", string(written)
	}
	list := func() []string { return sectionsInputTestDecode[[]string](t, input) }
	switch kind {
	case "Default":
		return write(DefaultPreferences())
	case "ForEdition":
		return write(PreferencesForEdition(preferencesTestEdition(t, input)))
	case "Credentials":
		p := DefaultPreferences()
		var paths []string
		for _, slot := range p.CredentialSlots() {
			paths = append(paths, slot.Path)
		}
		return write(paths)
	case "DiskDefault":
		return disk(DefaultPreferences())
	case "QuickSymbols":
		return write(NormalizeTouchQuickSymbols(list()))
	case "Sidebar":
		return write(NormalizeNineKeySidebarSymbols(list()))
	case "ParseSidebar":
		return write(ParseNineKeySidebarSymbols(input))
	case "FormatSidebar":
		return write(FormatNineKeySidebarSymbols(list()))
	case "Sensitive":
		return "OK", sectionsServiceTestBool(IsSensitiveKey(input))
	}
	document, id := input, ""
	if kind == "RestoredFor" {
		id, document, _ = strings.Cut(input, "|")
	}
	p, err := decode(document)
	if err != nil {
		return "ERR", err.Error()
	}
	switch kind {
	case "Decode":
		return write(p)
	case "Validate":
		if err := p.Validate(); err != nil {
			return "OK", PreferencesErrorKindOf(err).String()
		}
		return "OK", "Ok"
	case "Redacted":
		return write(p.RedactedForDiagnostics())
	case "Restored":
		return write(p.RestoredToDefaults())
	case "RestoredFor":
		return write(p.RestoredToDefaultsFor(preferencesTestEdition(t, id)))
	case "Disk":
		return disk(p)
	}
	t.Fatalf("unknown golden kind %s", kind)
	return "", ""
}

// preferencesTestPlatformMembers are the top-level members whose values follow the platform: the Windows English start (DefaultImeMode), the source voice and AI defaults (sectionsServiceSourceDefault) and the source mixed emoji default. The golden rows are recorded on Linux.
var preferencesTestPlatformMembers = []string{"default_ime_mode", "voice_input", "ai_assistant", "mixed_input"}

// preferencesTestPortable adapts an answer to a platform other than Linux: in a JSON object answer, the platform members are replaced by a placeholder on both sides, so the rest is still compared byte for byte; on Linux the answer is compared whole.
func preferencesTestPortable(t *testing.T, kind, output string) string {
	t.Helper()
	if runtime.GOOS == "linux" || !strings.HasPrefix(output, "{") || kind == "Disk" || kind == "DiskDefault" {
		return output
	}
	tree, err := preferencesExactTree([]byte(output))
	if err != nil {
		t.Fatalf("answer %s does not read: %v", output, err)
	}
	object, ok := tree.(map[string]any)
	if !ok {
		return output
	}
	for _, member := range preferencesTestPlatformMembers {
		if _, ok := object[member]; ok {
			object[member] = "platform"
		}
	}
	return sectionsInputTestJSON(t, object)
}

// preferencesTestKnownDifferences are the Go answers that differ from the recorded Rust ones on purpose, by kind and input. Grapheme clusters: uniseg (Unicode 15.0.0) does not implement the Indic conjunct rule GB9c that unicode-segmentation 1.13.3 (Unicode 17.0.0) applies, so the Devanagari conjunct U+0915 U+094D U+0937 (ksha) is two clusters in Go and NormalizeTouchQuickSymbols drops it (core/clipboard/history/graphemes_test.go records the same gap). When uniseg implements GB9c this row fails and the entry is removed.
var preferencesTestKnownDifferences = map[string]string{
	"QuickSymbols [\"e\u0301\", \"\u0915\u094d\u0937\", \"\U0001F1E8\U0001F1F3\"]": "[\"e\u0301\",\"\U0001F1E8\U0001F1F3\"]",
}

// TestPreferencesRustGolden checks every recorded Rust answer: the same success or failure, the same bytes, and the same failure (sectionsServiceTestSameFailure). The disk rows compare whole documents; off Linux those hold platform members, so they are compared through the members that do not follow the platform.
func TestPreferencesRustGolden(t *testing.T) {
	failures := 0
	for _, row := range preferencesGolden {
		status, output := preferencesTestAnswer(t, row.kind, row.input)
		expected := row.output
		if (row.kind == "Disk" || row.kind == "DiskDefault") && runtime.GOOS != "linux" {
			expected = preferencesTestPortableDisk(t, expected)
			output = preferencesTestPortableDisk(t, output)
		} else if status == "OK" && row.status == "OK" {
			expected = preferencesTestPortable(t, row.kind, expected)
			output = preferencesTestPortable(t, row.kind, output)
		}
		same := status == row.status && output == expected
		if status == "ERR" && row.status == "ERR" {
			same = sectionsServiceTestSameFailure(row.output, output)
		}
		if known, ok := preferencesTestKnownDifferences[row.kind+" "+row.input]; ok {
			same = status == "OK" && output == known
		}
		if !same {
			failures++
			t.Errorf("%s %q:\n  rust %s %q\n  go   %s %q", row.kind, row.input, row.status, expected, status, output)
		}
	}
	if failures == 0 && len(preferencesGolden) < 190 {
		t.Fatalf("only %d golden rows", len(preferencesGolden))
	}
}

// preferencesTestPortableDisk is preferencesTestPortable for a disk document, whose platform members are inside "preferences"; the result is compact.
func preferencesTestPortableDisk(t *testing.T, output string) string {
	t.Helper()
	tree, err := preferencesExactTree([]byte(output))
	if err != nil {
		t.Fatalf("disk document %s does not read: %v", output, err)
	}
	object := tree.(map[string]any)
	if preferences, ok := object["preferences"].(map[string]any); ok {
		for _, member := range preferencesTestPlatformMembers {
			if _, ok := preferences[member]; ok {
				preferences[member] = "platform"
			}
		}
	}
	return sectionsInputTestJSON(t, object)
}

// TestPreferencesWireMatchesTheStruct checks the written form against the struct it is built from: the same fields in the same order with the same tags, except that exactly the members of preferencesOmitWhenEqual are pointers tagged omitzero.
func TestPreferencesWireMatchesTheStruct(t *testing.T) {
	wire, omit := preferencesWire()
	plain := reflect.TypeFor[Preferences]()
	if wire.NumField() != plain.NumField() {
		t.Fatalf("wire has %d fields, Preferences %d", wire.NumField(), plain.NumField())
	}
	seen := map[string]bool{}
	for i := range plain.NumField() {
		field, written := plain.Field(i), wire.Field(i)
		name := preferencesJSONName(field)
		if seen[name] {
			t.Errorf("member %s twice", name)
		}
		seen[name] = true
		if written.Name != field.Name {
			t.Errorf("field %d: wire %s, Preferences %s", i, written.Name, field.Name)
		}
		if _, special := omit[i]; special {
			if written.Type != reflect.PointerTo(field.Type) || written.Tag.Get("json") != name+",omitzero" {
				t.Errorf("%s: wire %v %q", name, written.Type, written.Tag)
			}
			continue
		}
		if written.Type != field.Type || written.Tag != field.Tag {
			t.Errorf("%s: wire %v %q, Preferences %v %q", name, written.Type, written.Tag, field.Type, field.Tag)
		}
	}
	if len(seen) != 189 {
		t.Errorf("%d members, want the 189 of preferences.rs:1118-1717", len(seen))
	}
}

// TestPreferencesDefaultIsValid checks that every edition's defaults pass validation and that restoring them keeps them.
func TestPreferencesDefaultIsValid(t *testing.T) {
	if err := DefaultPreferences().Validate(); err != nil {
		t.Fatalf("Default: %v", err)
	}
	for _, e := range edition.All() {
		p := PreferencesForEdition(e)
		if err := p.Validate(); err != nil {
			t.Errorf("%s: %v", e.ID, err)
		}
		restored := sectionsInputTestJSON(t, p.RestoredToDefaultsFor(e))
		if restored != sectionsInputTestJSON(t, p) {
			t.Errorf("%s: restoring the defaults changes them", e.ID)
		}
	}
}

// TestPreferencesFieldDefaults checks what a missing member reads as where it differs from Default, and that reading a written document gives it back.
func TestPreferencesFieldDefaults(t *testing.T) {
	minimal := preferencesTestDecode(t, `{"scheme":"quanpin","candidate_page_size":6,"learning":true,"chinese_punctuation":true}`)
	if !minimal.ShowAppLogo || !minimal.CloudCandidates || !minimal.CandidateTranslations {
		t.Error("show_app_logo, cloud_candidates and candidate_translations read as on when missing")
	}
	if minimal.SmartPunctuationMigrated || minimal.TranslationAIMigrated || minimal.KeyboardRerankerMigrated {
		t.Error("the migration markers read as off when missing")
	}
	if !minimal.TouchKeyboardSchemes.Equal(TouchKeyboardSchemePreferencesWithoutStoredList()) {
		t.Error("a document without touch_keyboard_schemes reads the legacy list")
	}
	defaults := DefaultPreferences()
	if defaults.ShowAppLogo || defaults.CloudCandidates || defaults.CandidateTranslations || !defaults.SmartPunctuationMigrated {
		t.Error("Default hides the logo, turns the networked features off and carries the markers")
	}
	written := sectionsInputTestJSON(t, defaults)
	if again := sectionsInputTestJSON(t, preferencesTestDecode(t, written)); again != written {
		t.Errorf("Default does not read back:\n%s\n%s", written, again)
	}
}

// TestPreferencesDecodeResetsTheReceiver checks that reading does not keep anything the receiver held before.
func TestPreferencesDecodeResetsTheReceiver(t *testing.T) {
	p := DefaultPreferences()
	p.VimModeApps = []string{"x"}
	p.CandidateFontSize = 30
	p.TouchNineKeySidebarSymbols = []string{"a"}
	if err := sjson.Unmarshal([]byte(`{"scheme":"wubi","candidate_page_size":5,"learning":false,"chinese_punctuation":false}`), &p); err != nil {
		t.Fatal(err)
	}
	if p.VimModeApps != nil || p.CandidateFontSize != preferencesDefaultCandidateFontSize || len(p.TouchNineKeySidebarSymbols) != 0 || p.Scheme != InputSchemeWubi {
		t.Errorf("read kept the receiver's values: %+v", p)
	}
}

// TestPreferencesReleasedSavedDocuments reads each preferences file today's Rust writer saved after loading a released version's document (shared/contracts/serde-bytes/preferences-*-saved.pretty.json, crates/client-core/tests/serde_bytes_vectors.rs:613-645) and writes it again through DocumentForDisk: the bytes come back unchanged, so the struct order, the omissions, the field defaults and the disk form agree with Rust on documents real versions wrote.
func TestPreferencesReleasedSavedDocuments(t *testing.T) {
	vectors, err := filepath.Glob(filepath.Join("..", "..", "shared", "contracts", "serde-bytes", "preferences-*-saved.pretty.json"))
	if err != nil {
		t.Fatal(err)
	}
	if len(vectors) != 6 {
		t.Fatalf("%d saved preferences vectors, want 6", len(vectors))
	}
	for _, path := range vectors {
		saved, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		var document struct {
			FormatVersion uint32         `json:"format_version"`
			Revision      uint64         `json:"revision"`
			Preferences   map[string]any `json:"preferences"`
		}
		if err := sjson.Unmarshal(saved, &document); err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		p := preferencesTestDecode(t, sectionsInputTestJSON(t, document.Preferences))
		if err := p.Validate(); err != nil {
			t.Errorf("%s: %v", path, err)
		}
		tree, err := DocumentForDisk(document.FormatVersion, document.Revision, p)
		if err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		written, err := sjson.MarshalPretty(tree)
		if err != nil {
			t.Fatal(err)
		}
		if string(written) != string(saved) {
			again := tree["preferences"].(map[string]any)
			for key, value := range document.Preferences {
				if sectionsInputTestJSON(t, value) != sectionsInputTestJSON(t, again[key]) {
					t.Errorf("%s: %s is %s, Go writes %s", filepath.Base(path), key, sectionsInputTestJSON(t, value), sectionsInputTestJSON(t, again[key]))
				}
			}
			for key := range again {
				if _, ok := document.Preferences[key]; !ok {
					t.Errorf("%s: Go writes %s, which the saved document leaves out", filepath.Base(path), key)
				}
			}
		}
	}
}
