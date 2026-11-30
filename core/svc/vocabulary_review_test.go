package svc

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"msime/core/wire"
)

func TestVocabularyReviewLoadUsesGo(t *testing.T) {
	directory := t.TempDir()
	c := wire.New(wire.Options{})
	defer c.Close()
	vocabularyReviewRegister(c, &Deps{})
	params, err := json.Marshal(map[string]any{"directory": directory, "resources": filepath.Join(directory, "resources"), "day": "2026-09-23", "action": map[string]any{"operation": "load"}})
	if err != nil {
		t.Fatal(err)
	}
	raw, err := c.Call(context.Background(), "vocabulary_review", params)
	if err != nil || string(raw) != `{"ok":true,"value":{"wordbooks":[],"settings":{"wordbook":"","newPerDay":20,"sessionLimit":200},"due":0,"answeredToday":0,"introducing":0,"remaining":0,"queue":[]}}` {
		t.Fatalf("response = %s, err=%v", raw, err)
	}
}

func TestVocabularyReviewUnknownActionReturnsInvalidParams(t *testing.T) {
	c := wire.New(wire.Options{})
	defer c.Close()
	vocabularyReviewRegister(c, &Deps{})
	raw, err := c.Call(context.Background(), "vocabulary_review", []byte(`{"directory":"/state","resources":"/resources","day":"2026-09-23","action":{"operation":"unknown"}}`))
	envelope, parseErr := wire.ParseEnvelope(raw)
	if err != nil || parseErr != nil || envelope.OK || envelope.Err == nil || envelope.Err.Code != wire.CodeInvalidParams {
		t.Fatalf("response = %s, err=%v", raw, err)
	}
}

func TestVocabularyReviewWritesSettingsAnswersAndResetInGo(t *testing.T) {
	directory := t.TempDir()
	resources := filepath.Join(directory, "resources")
	if err := os.MkdirAll(filepath.Join(resources, "wordbooks"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(resources, "wordbooks", "cet4.json"), []byte(`{"id":"cet4","name":"CET-4","entries":[{"word":"alpha","meaning":"释义"}]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	c := wire.New(wire.Options{})
	defer c.Close()
	vocabularyReviewRegister(c, &Deps{})
	var lastAction map[string]any
	call := func(action map[string]any) map[string]any {
		lastAction = action
		params, err := json.Marshal(map[string]any{"directory": directory, "resources": resources, "day": "2026-09-23", "action": action})
		if err != nil {
			t.Fatal(err)
		}
		raw, err := c.Call(context.Background(), "vocabulary_review", params)
		if err != nil {
			t.Fatal(err)
		}
		var envelope map[string]any
		if err := json.Unmarshal(raw, &envelope); err != nil {
			t.Fatalf("response = %s, err=%v", raw, err)
		}
		if envelope["ok"] != true {
			t.Fatalf("action = %#v, response = %s", lastAction, raw)
		}
		return envelope["value"].(map[string]any)
	}
	settings := call(map[string]any{"operation": "set_settings", "wordbook": "cet4", "new_per_day": 1, "session_limit": 2})
	if settings["due"] != float64(1) || settings["introducing"] != float64(1) {
		t.Fatalf("settings status = %#v", settings)
	}
	answered := call(map[string]any{"operation": "answer", "wordbook": "cet4", "word": "alpha", "known": true})
	if answered["answeredToday"] != float64(1) || answered["due"] != float64(0) {
		t.Fatalf("answer status = %#v", answered)
	}
	reset := call(map[string]any{"operation": "reset"})
	if reset["answeredToday"] != float64(0) || reset["settings"].(map[string]any)["wordbook"] != "cet4" {
		t.Fatalf("reset status = %#v", reset)
	}
}

func TestVocabularyReviewImportsAndRemovesAnImportedBookInGo(t *testing.T) {
	directory := t.TempDir()
	resources := filepath.Join(directory, "resources")
	c := wire.New(wire.Options{})
	defer c.Close()
	vocabularyReviewRegister(c, &Deps{})
	call := func(action map[string]any) map[string]any {
		params, err := json.Marshal(map[string]any{"directory": directory, "resources": resources, "day": "2026-09-23", "action": action})
		if err != nil {
			t.Fatal(err)
		}
		raw, err := c.Call(context.Background(), "vocabulary_review", params)
		if err != nil {
			t.Fatal(err)
		}
		var envelope struct {
			OK    bool            `json:"ok"`
			Value json.RawMessage `json:"value"`
		}
		if err := json.Unmarshal(raw, &envelope); err != nil || !envelope.OK {
			t.Fatalf("action %v response = %s", action, raw)
		}
		var status map[string]any
		if err := json.Unmarshal(envelope.Value, &status); err != nil {
			t.Fatal(err)
		}
		return status
	}
	imported := call(map[string]any{"operation": "import", "name": "合成词表", "text": "alpha,释义\nbeta,/b/,第二条\n"})
	if imported["settings"].(map[string]any)["wordbook"] == "" || len(imported["wordbooks"].([]any)) != 1 || imported["due"] != float64(2) {
		t.Fatalf("import status = %#v", imported)
	}
	removed := call(map[string]any{"operation": "remove", "wordbook": imported["settings"].(map[string]any)["wordbook"]})
	if len(removed["wordbooks"].([]any)) != 0 || removed["settings"].(map[string]any)["wordbook"] != "" {
		t.Fatalf("remove status = %#v", removed)
	}
}

func TestVocabularyReviewRemovesPersonalWordInGo(t *testing.T) {
	directory := t.TempDir()
	resources := filepath.Join(directory, "resources")
	library := filepath.Join(directory, "vocabulary-wordbooks")
	if err := os.MkdirAll(library, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(library, "personal.json"), []byte(`{"id":"personal","name":"生词本","entries":[{"word":"alpha","meaning":"释义"}]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(library, "index.json"), []byte(`{"books":[{"id":"personal","name":"生词本","total":1,"builtin":false,"personal":true}]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	c := wire.New(wire.Options{})
	defer c.Close()
	vocabularyReviewRegister(c, &Deps{})
	params, err := json.Marshal(map[string]any{"directory": directory, "resources": resources, "day": "2026-09-23", "action": map[string]any{"operation": "remove_personal_word", "word": "alpha"}})
	if err != nil {
		t.Fatal(err)
	}
	raw, err := c.Call(context.Background(), "vocabulary_review", params)
	if err != nil || !json.Valid(raw) || string(raw) == `{"error":"storage","ok":false}` {
		t.Fatalf("response = %s, err=%v", raw, err)
	}
	var envelope map[string]any
	if err := json.Unmarshal(raw, &envelope); err != nil || envelope["ok"] != true || len(envelope["value"].(map[string]any)["wordbooks"].([]any)) != 0 {
		t.Fatalf("response = %s", raw)
	}
}
