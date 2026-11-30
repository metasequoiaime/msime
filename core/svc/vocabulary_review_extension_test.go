package svc

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"msime/core/wire"
)

func TestVocabularyReviewExtensionUsesGoAndReadsResourceRoot(t *testing.T) {
	state := t.TempDir()
	bundle := filepath.Join(state, "bundle")
	resources := filepath.Join(bundle, "resources")
	if err := os.MkdirAll(resources, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(bundle, "wordbooks"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bundle, "wordbooks", "cet4.json"), []byte(`{"id":"cet4","name":"CET-4","entries":[{"word":"alpha","meaning":"释义"}]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	hostOptions := filepath.Join(state, "runtime-options.json")
	if err := os.WriteFile(hostOptions, []byte(`{"resources":"`+resources+`","candidate_skin_catalog":{"skins":[]}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	c := wire.New(wire.Options{})
	defer c.Close()
	vocabularyReviewExtensionRegister(c, &Deps{})
	params, err := json.Marshal(map[string]any{
		"host_options": hostOptions,
		"directory":    filepath.Join(state, "preferences"),
		"day":          "2026-11-20",
		"action":       map[string]any{"operation": "load"},
	})
	if err != nil {
		t.Fatal(err)
	}
	raw, err := c.Call(context.Background(), "vocabulary.review", params)
	if err != nil || string(raw) != `{"ok":true,"value":{"wordbooks":[{"id":"cet4","name":"CET-4","total":1,"builtin":true}],"settings":{"wordbook":"","newPerDay":20,"sessionLimit":200},"due":0,"answeredToday":0,"introducing":0,"remaining":0,"queue":[]}}` {
		t.Fatalf("load = %s, err=%v", raw, err)
	}
}

func TestVocabularyReviewExtensionImportsAndRejectsBadHostOptions(t *testing.T) {
	state := t.TempDir()
	hostOptions := filepath.Join(state, "runtime-options.json")
	if err := os.WriteFile(hostOptions, []byte(`{"resources":"`+filepath.Join(state, "resources")+`"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	c := wire.New(wire.Options{})
	defer c.Close()
	vocabularyReviewExtensionRegister(c, &Deps{})
	call := func(host string, action map[string]any) []byte {
		params, err := json.Marshal(map[string]any{
			"host_options": host,
			"directory":    filepath.Join(state, "preferences"),
			"day":          "2026-11-20",
			"action":       action,
		})
		if err != nil {
			t.Fatal(err)
		}
		raw, err := c.Call(context.Background(), "vocabulary.review", params)
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	raw := call(hostOptions, map[string]any{"operation": "import", "name": "合成词表", "text": "alpha,释义\n"})
	if !containsJSON(raw, `"ok":true`) || !containsJSON(raw, `"wordbooks"`) {
		t.Fatalf("import = %s", raw)
	}
	bad := call("relative-options.json", map[string]any{"operation": "load"})
	envelope, err := wire.ParseEnvelope(bad)
	if err != nil || envelope.OK || envelope.Err == nil || envelope.Err.Code != wire.CodeInvalidParams {
		t.Fatalf("relative host options = %s, err=%v", bad, err)
	}
	unknown := call(hostOptions, map[string]any{"operation": "unknown"})
	envelope, err = wire.ParseEnvelope(unknown)
	if err != nil || envelope.OK || envelope.Err == nil || envelope.Err.Code != wire.CodeInvalidParams {
		t.Fatalf("unknown action = %s, err=%v", unknown, err)
	}
}
