package svc

import (
	"context"
	"encoding/json"
	"testing"

	"msime/core/wire"
)

func TestPersonalWordbookAddUsesGo(t *testing.T) {
	directory := t.TempDir()
	c := wire.New(wire.Options{})
	defer c.Close()
	personalWordbookAddRegister(c, &Deps{})
	params, err := json.Marshal(map[string]any{"directory": directory, "candidate": "面试", "gloss": "interview; audition", "pronunciation": "/a/\n/b/"})
	if err != nil {
		t.Fatal(err)
	}
	raw, err := c.Call(context.Background(), "personal_wordbook_add", params)
	if err != nil || string(raw) != `{"ok":true,"value":{"outcome":"added","notice":"已加入生词本"}}` {
		t.Fatalf("response = %s, err=%v", raw, err)
	}
}
