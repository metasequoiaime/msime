package svc

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"msime/core/wire"
)

func TestVocabularyDueCountRejectsInvalidRequestWithoutRustFallback(t *testing.T) {
	c := wire.New(wire.Options{})
	defer c.Close()
	vocabularyDueCountRegister(c, &Deps{})
	raw, err := c.Call(context.Background(), "vocabulary_due_count", []byte(`{"directory":"relative","resources":"/resources","day":"2026-09-23"}`))
	if err != nil || string(raw) != `{"error":"invalid","ok":false}` {
		t.Fatalf("response = %s, err=%v", raw, err)
	}
}

func TestVocabularyDueCountReadsMissingPluginBookAsZero(t *testing.T) {
	c := wire.New(wire.Options{})
	defer c.Close()
	vocabularyDueCountRegister(c, &Deps{})
	raw, err := c.Call(context.Background(), "vocabulary_due_count", []byte(`{"directory":"/state","resources":"/resources","plugins":"/plugins","day":"2026-09-23"}`))
	if err != nil || string(raw) != `{"ok":true,"value":0}` {
		t.Fatalf("response = %s, err=%v", raw, err)
	}
}

func TestVocabularyDueCountReadsPluginBookLocally(t *testing.T) {
	directory := t.TempDir()
	plugins := filepath.Join(directory, "plugins")
	packageDirectory := filepath.Join(plugins, "wordbook", "demo")
	if err := os.MkdirAll(packageDirectory, 0o700); err != nil {
		t.Fatal(err)
	}
	manifest := "schema_version = 1\nkind = \"wordbook\"\nid = \"demo\"\nname = \"Demo\"\nversion = \"1.0.0\"\nlicense = \"MIT\"\n\n[wordbook]\nfile = \"words.tsv\"\n"
	if err := os.WriteFile(filepath.Join(packageDirectory, "plugin.toml"), []byte(manifest), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(packageDirectory, "words.tsv"), []byte("alpha\ta\nbeta\tb\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(directory, "vocabulary-progress.json"), []byte(`{"settings":{"wordbook":"pack-demo","newPerDay":20,"sessionLimit":200}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	params, err := json.Marshal(map[string]any{
		"directory": directory,
		"resources": directory,
		"plugins":   plugins,
		"day":       "2026-09-23",
	})
	if err != nil {
		t.Fatal(err)
	}
	c := wire.New(wire.Options{})
	defer c.Close()
	vocabularyDueCountRegister(c, &Deps{})
	raw, err := c.Call(context.Background(), "vocabulary_due_count", params)
	if err != nil || string(raw) != `{"ok":true,"value":2}` {
		t.Fatalf("response = %s, err=%v", raw, err)
	}
}

func TestVocabularyDueCountResolvesHostOptionsLocally(t *testing.T) {
	directory := t.TempDir()
	resources := filepath.Join(directory, "share", "resources")
	c := wire.New(wire.Options{})
	defer c.Close()
	vocabularyDueCountRegister(c, &Deps{})
	raw, err := c.Call(context.Background(), "vocabulary_due_count", []byte(`{"directory":"`+directory+`","host_options":{"resources":"`+resources+`"},"day":"2026-09-23"}`))
	if err != nil || string(raw) != `{"ok":true,"value":0}` {
		t.Fatalf("response = %s, err=%v", raw, err)
	}
}

func TestVocabularyDueCountRejectsAmbiguousHostOptionsWithoutRustFallback(t *testing.T) {
	c := wire.New(wire.Options{})
	defer c.Close()
	vocabularyDueCountRegister(c, &Deps{Rust: vocabularyDueCountRustMustNotRun{}})
	raw, err := c.Call(context.Background(), "vocabulary_due_count", []byte(`{"directory":"/state","resources":"/resources","host_options":{"resources":"/bundle/resources"},"day":"2026-09-23"}`))
	if err != nil || string(raw) != `{"error":"invalid","ok":false}` {
		t.Fatalf("response = %s, err=%v", raw, err)
	}
}

func TestVocabularyDueCountRejectsUnusableHostOptionsWithoutRustFallback(t *testing.T) {
	c := wire.New(wire.Options{})
	defer c.Close()
	vocabularyDueCountRegister(c, &Deps{Rust: vocabularyDueCountRustMustNotRun{}})
	raw, err := c.Call(context.Background(), "vocabulary_due_count", []byte(`{"directory":"/state","host_options":{"resources":"relative/resources"},"day":"2026-09-23"}`))
	if err != nil || string(raw) != `{"error":"invalid","ok":false}` {
		t.Fatalf("response = %s, err=%v", raw, err)
	}
}

type vocabularyDueCountRustMustNotRun struct{}

func (vocabularyDueCountRustMustNotRun) Call(context.Context, string, []byte) ([]byte, error) {
	panic("unexpected vocabulary_due_count Rust fallback")
}
