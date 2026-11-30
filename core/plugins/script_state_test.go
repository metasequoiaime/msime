package plugins

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"msime/core/base/sjson"
	"msime/core/base/storage"
)

func TestScriptSettingsDocumentFilteringAndLimits(t *testing.T) {
	entries := map[string]any{}
	for i := 0; i < MaxScriptSettingsEntries+3; i++ {
		entries[fmt.Sprintf("p-%03d", i)] = map[string]any{"values": map[string]any{"number": uint64(i)}}
	}
	entries["../outside"] = map[string]any{}
	entries["bad"] = map[string]any{"values": true}
	entries["empty"] = map[string]any{}
	data, err := sjson.Marshal(map[string]any{"format_version": uint64(1), "revision": ^uint64(0), "plugins": entries})
	if err != nil {
		t.Fatal(err)
	}
	document, unknown := parseScriptSettingsDocument(data)
	if unknown || document.Revision != MaxScriptRevision-1 || len(document.Plugins) != MaxScriptSettingsEntries || document.Plugins["empty"].Values == nil || document.Plugins["p-254"].Values == nil || document.Plugins["p-255"].Values != nil {
		t.Fatalf("entry ordering, filtering or limits lost: %#v", document)
	}
	for _, raw := range []string{`{}`, `broken`, `{"format_version":1,"revision":null}`, `{"format_version":1,"plugins":null}`} {
		document, unknown := parseScriptSettingsDocument([]byte(raw))
		if unknown || document.Revision != 0 || len(document.Plugins) != 0 {
			t.Fatalf("bad document did not reset: %s", raw)
		}
	}
	for _, raw := range []string{`{"format_version":2}`, `{"format_version":1.0}`, `{"format_version":null}`, `{"format_version":{}}`} {
		_, unknown := parseScriptSettingsDocument([]byte(raw))
		if !unknown {
			t.Fatalf("unknown format was editable: %s", raw)
		}
	}
}

func TestScriptSettingsBoundedAtomicWriteAndPrivateMode(t *testing.T) {
	root := t.TempDir()
	directory, err := storage.OpenPrivateDirectory(root)
	if err != nil {
		t.Fatal(err)
	}
	defer directory.Close()
	document := emptyScriptSettings()
	document.Revision = 1
	document.Plugins["synthetic"] = ScriptPluginSettings{Values: map[string]any{}}
	if err := writeScriptSettings(directory, document); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, ScriptSettingsFile)
	before, err := os.ReadFile(path)
	if err != nil || strings.Contains(string(before), "storage_epoch") {
		t.Fatalf("zero epoch was emitted: %s %v", before, err)
	}
	document.Plugins["synthetic"] = ScriptPluginSettings{Values: map[string]any{"oversized": strings.Repeat("x", MaxScriptSettingsBytes)}}
	if err := writeScriptSettings(directory, document); err == nil {
		t.Fatal("oversized settings were written")
	}
	after, err := os.ReadFile(path)
	if err != nil || string(before) != string(after) {
		t.Fatalf("failed write changed old document: %v", err)
	}
}
