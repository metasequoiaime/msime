package svc

import (
	"context"
	"encoding/json"
	"io"
	"path/filepath"
	"testing"
	"time"

	"msime/core/userwords"
	"msime/core/wire"
)

type mirrorEngineFake struct {
	entries     []PersonalDictionaryEntry
	previous    *PersonalDictionaryEntry
	replacement *PersonalDictionaryEntry
}

type userWordsMirrorNativeFake struct {
	answer []byte
	calls  int
}

func (fake *userWordsMirrorNativeFake) UserWordsMirror([]byte) ([]byte, error) {
	fake.calls++
	return fake.answer, nil
}

func TestUserWordsMirrorUsesNativeEngine(t *testing.T) {
	fake := &userWordsMirrorNativeFake{answer: []byte(`{"ok":true,"value":{"native":true}}`)}
	c := wire.New(wire.Options{})
	defer c.Close()
	rustRouteBoundariesRegister(c, &Deps{UserWordsMirrorEngine: fake})
	answer, err := c.Call(context.Background(), "user_words_mirror", []byte(`{"operation":"publish","side":"settings","directory":"/state"}`))
	if err != nil || string(answer) != string(fake.answer) || fake.calls != 1 {
		t.Fatalf("answer=%s calls=%d err=%v", answer, fake.calls, err)
	}
}

func (fake *mirrorEngineFake) UserDictionaryList(string, string, string, string, uint32, uint32) ([]PersonalDictionaryEntry, bool, error) {
	return append([]PersonalDictionaryEntry(nil), fake.entries...), false, nil
}

func (fake *mirrorEngineFake) UserDictionaryEdit(_, _, _, _ string, previous, replacement *PersonalDictionaryEntry, _ string) error {
	fake.previous = previous
	fake.replacement = replacement
	return nil
}
func (fake *mirrorEngineFake) UserDictionaryReset(string, string, string, string) error { return nil }

func TestUserWordsMirrorUsesGoEngineForPublish(t *testing.T) {
	root := t.TempDir()
	request := map[string]any{
		"operation": "publish",
		"side":      "settings",
		"options": map[string]any{
			"api_version": 1, "resources": filepath.Join(root, "resources"), "user_data": filepath.Join(root, "user"),
			"cache": filepath.Join(root, "cache"), "dictionaries": filepath.Join(root, "dictionaries"),
		},
		"directory": filepath.Join(root, "state"),
		"publish":   filepath.Join(root, "shared", "settings.json"),
	}
	params, err := json.Marshal(request)
	if err != nil {
		t.Fatal(err)
	}
	fake := &mirrorEngineFake{entries: []PersonalDictionaryEntry{{Kind: "pinyin", Key: "ni'hao", Value: "你好"}}}
	c := wire.New(wire.Options{})
	defer c.Close()
	rustRouteBoundariesRegister(c, &Deps{PersonalDictionaryEngine: fake})
	answer, err := c.Call(context.Background(), "user_words_mirror", params)
	if err != nil || string(answer) != `{"ok":true,"value":{"applied":0,"captured":1,"deferred":0,"held_deletions":0,"published":true,"rejected":0,"theirs":"absent","words":1}}` {
		t.Fatalf("answer=%s err=%v", answer, err)
	}
}

func TestUserWordsLocalCarriesListedWeightWhenDeleting(t *testing.T) {
	key, ok := userwords.Canonical("pinyin", "ni'hao", "你好")
	if !ok {
		t.Fatal("key")
	}
	fake := &mirrorEngineFake{entries: []PersonalDictionaryEntry{{Kind: key.Kind, Key: key.Code, Value: key.Word, Weight: 42}}}
	local := &userWordsLocal{
		engine: fake,
		paths:  userwords.Paths{UserData: t.TempDir(), Dictionaries: t.TempDir()},
		lease: func(string, string, time.Duration) (io.Closer, error) {
			return io.NopCloser(nil), nil
		},
	}
	words, err := local.Words()
	if err != nil || words[key] != 42 {
		t.Fatalf("words=%v err=%v", words, err)
	}
	outcomes, err := local.Apply([]userwords.Change{{Key: key, Weight: words[key]}})
	if err != nil || len(outcomes) != 1 || outcomes[0] != userwords.Applied {
		t.Fatalf("outcomes=%v err=%v", outcomes, err)
	}
	if fake.previous == nil || fake.previous.Weight != 42 || fake.replacement != nil {
		t.Fatalf("previous=%+v replacement=%+v", fake.previous, fake.replacement)
	}
}

func TestUserWordsMirrorReportsMissingEngineWithoutRustFallback(t *testing.T) {
	root := t.TempDir()
	request := map[string]any{
		"operation": "publish",
		"side":      "settings",
		"options": map[string]any{
			"api_version": 1, "resources": filepath.Join(root, "resources"), "user_data": filepath.Join(root, "user"),
			"cache": filepath.Join(root, "cache"), "dictionaries": filepath.Join(root, "dictionaries"),
		},
		"directory": filepath.Join(root, "state"),
		"publish":   filepath.Join(root, "shared", "settings.json"),
	}
	params, err := json.Marshal(request)
	if err != nil {
		t.Fatal(err)
	}
	fallback := &remainingRustFake{}
	answer := userWordsMirrorCall(&Request{Ctx: context.Background(), Method: "user_words_mirror", Params: params}, &Deps{Rust: fallback})
	if string(answer) != `{"error":"engine_unavailable","ok":false}` || fallback.called("user_words_mirror") {
		t.Fatalf("answer=%s rust=%v", answer, fallback.called("user_words_mirror"))
	}
}

func TestUserWordsMirrorRejectsMalformedRequestsWithoutRustFallback(t *testing.T) {
	fallback := &remainingRustFake{}
	for _, params := range [][]byte{nil, []byte(`{}`), []byte(`{"operation":"publish","directory":"/state","options":{}}`)} {
		answer := userWordsMirrorCall(&Request{Ctx: context.Background(), Method: "user_words_mirror", Params: params}, &Deps{Rust: fallback})
		if string(answer) != `{"error":"invalid_user_words_mirror","ok":false}` || fallback.called("user_words_mirror") {
			t.Fatalf("params=%s answer=%s rust=%v", params, answer, fallback.called("user_words_mirror"))
		}
	}
}
