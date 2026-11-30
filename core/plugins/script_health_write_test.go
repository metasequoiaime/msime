package plugins

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestScriptHealthPublicationPreservesTheRustDocumentAndPrivateFile(t *testing.T) {
	root := t.TempDir()
	records := []byte(`[{"id":"z","hash":"2","disabled":"slow"},{"id":"a<&","hash":"1","disabled":"init"}]`)
	if err := PublishScriptHealth(root, records); err != nil {
		t.Fatal(err)
	}
	expected := []byte("{\n  \"format_version\": 1,\n  \"plugins\": [\n    {\n      \"disabled\": \"init\",\n      \"hash\": \"1\",\n      \"id\": \"a<&\"\n    },\n    {\n      \"disabled\": \"slow\",\n      \"hash\": \"2\",\n      \"id\": \"z\"\n    }\n  ]\n}")
	path := filepath.Join(root, ScriptHealthFile)
	raw, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(raw, expected) {
		t.Fatalf("document: %s %v", raw, err)
	}
	info, err := os.Stat(path)
	if err != nil || runtime.GOOS != "windows" && info.Mode().Perm() != 0600 {
		t.Fatal(info, err)
	}
	if err := PublishScriptHealth(root, []byte(`[]`)); err != nil {
		t.Fatal(err)
	}
	if entries := ScriptHealthRecords(root); len(entries) != 0 {
		t.Fatal(entries)
	}
}

func TestScriptHealthPublicationRejectsUnboundedDiagnosticsWithoutChangingTheFile(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, ScriptHealthFile)
	old := []byte("synthetic-old-health")
	if err := os.WriteFile(path, old, 0600); err != nil {
		t.Fatal(err)
	}
	for _, records := range []string{`null`, `{}`, `[{}]`, `[{"id":"x","hash":"h","disabled":"future"}]`, `[{"id":"x","hash":"h","disabled":"init","reason":"synthetic"}]`, `[{"id":"x","hash":"h","disabled":"init","count":3}]`, `[{"id":"x","hash":"h","disabled":"init","id":"y"}]`} {
		if err := PublishScriptHealth(root, []byte(records)); err == nil {
			t.Fatalf("accepted %s", records)
		}
		raw, err := os.ReadFile(path)
		if err != nil || !bytes.Equal(raw, old) {
			t.Fatal("invalid publication changed the old file", err)
		}
	}
	missing := filepath.Join(root, "missing")
	if err := PublishScriptHealth(missing, []byte(`[]`)); err == nil {
		t.Fatal("missing directory accepted")
	}
	if _, err := os.Stat(missing); !os.IsNotExist(err) {
		t.Fatal("created user directory")
	}
	if err := PublishScriptHealth("relative", []byte(`[]`)); err == nil {
		t.Fatal("relative directory accepted")
	}
}
