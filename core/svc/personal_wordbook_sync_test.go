package svc

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"msime/core/vocabulary"
	"msime/core/wire"
)

func TestPersonalWordbookMergeAndDrainUseGo(t *testing.T) {
	directory := t.TempDir()
	published := filepath.Join(t.TempDir(), "published.json")
	book := vocabulary.Wordbook{ID: vocabulary.PersonalID, Name: vocabulary.PersonalName, Entries: []vocabulary.Entry{{Word: "alpha", Meaning: "释义"}}}
	data, err := json.Marshal(book)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(published, data, 0o600); err != nil {
		t.Fatal(err)
	}
	c := wire.New(wire.Options{})
	defer c.Close()
	personalWordbookSyncRegister(c, &Deps{})
	params, _ := json.Marshal(map[string]any{"directory": directory, "published": published})
	raw, err := c.Call(context.Background(), "personal_wordbook_merge", params)
	if err != nil || string(raw) != `{"ok":true,"value":{"added":1,"merged":0,"unchanged":0,"overLimit":0,"failed":0,"firstFailures":[],"truncated":false}}` {
		t.Fatalf("merge = %s, err=%v", raw, err)
	}
	params, _ = json.Marshal(map[string]any{"directory": directory, "published": published})
	raw, err = c.Call(context.Background(), "personal_wordbook_drain", params)
	if err != nil || string(raw) != `{"ok":true,"value":{"removed":1}}` {
		t.Fatalf("drain = %s, err=%v", raw, err)
	}
}
