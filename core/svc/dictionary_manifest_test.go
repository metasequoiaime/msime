package svc

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"msime/core/wire"
)

func TestDictionaryManifestReturnsOnlyInstalledIdentity(t *testing.T) {
	c := wire.New(wire.Options{})
	defer c.Close()
	directory := t.TempDir()
	manifest := `{"manifest_version":1,"profile":"desktop","format_version":1,"source":{"repository":"synthetic","commit":"D0DC0C2B594B5540B5DE99AD12085C786410626E"},"extra":true}`
	if err := os.WriteFile(filepath.Join(directory, "msime-dictionary-manifest.json"), []byte(manifest), 0o600); err != nil {
		t.Fatal(err)
	}
	dictionaryManifestRegister(c, nil)
	params, marshalErr := json.Marshal(directory)
	if marshalErr != nil {
		t.Fatal(marshalErr)
	}
	raw, err := c.Call(context.Background(), "dictionary_manifest", params)
	if err != nil || string(raw) != `{"ok":true,"value":{"profile":"desktop","sourceCommit":"D0DC0C2B594B5540B5DE99AD12085C786410626E"}}` {
		t.Fatalf("response=%s err=%v", raw, err)
	}
}

func TestDictionaryManifestRefusesMissingAndMalformedFiles(t *testing.T) {
	c := wire.New(wire.Options{})
	defer c.Close()
	dictionaryManifestRegister(c, nil)
	for _, directory := range []string{t.TempDir(), "relative"} {
		params, marshalErr := json.Marshal(directory)
		if marshalErr != nil {
			t.Fatal(marshalErr)
		}
		raw, err := c.Call(context.Background(), "dictionary_manifest", params)
		if err != nil || string(raw) != `{"error":"dictionary_manifest_unavailable","ok":false}` {
			t.Fatalf("directory=%q response=%s err=%v", directory, raw, err)
		}
	}
	directory := t.TempDir()
	path := filepath.Join(directory, "msime-dictionary-manifest.json")
	for _, contents := range []string{
		`{"profile":"","source":{"commit":"d0dc0c2b594b5540b5de99ad12085c786410626e"}}`,
		`{"profile":"desktop","source":{"commit":"not-a-commit"}}`,
		`not json`,
	} {
		if err := os.WriteFile(path, []byte(contents), 0o600); err != nil {
			t.Fatal(err)
		}
		params, marshalErr := json.Marshal(directory)
		if marshalErr != nil {
			t.Fatal(marshalErr)
		}
		raw, err := c.Call(context.Background(), "dictionary_manifest", params)
		if err != nil || string(raw) != `{"error":"dictionary_manifest_unavailable","ok":false}` {
			t.Fatalf("contents=%q response=%s err=%v", contents, raw, err)
		}
	}
}
