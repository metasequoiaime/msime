package resource

import (
	"encoding/json"
	"strings"
	"testing"

	"uuid"
)

func TestStoreSavesAndReloadsReply(t *testing.T) {
	file := t.TempDir() + "/CommunityLibrary.json"
	prompt := "请礼貌回复。"
	item := Resource{
		ID: uuid.New().String(), Kind: KindReply, Name: "合成回复", Description: "合成说明", Author: "合成作者",
		Content: Content{Prompt: &prompt}, Revision: 1, Saves: 0, RatingAverage: 0,
	}
	store := New(file)
	if err := store.SaveReply(item); err != nil {
		t.Fatal(err)
	}
	items, err := store.Load()
	if err != nil || len(items) != 1 || items[0].ID != item.ID || items[0].Content.Prompt == nil || *items[0].Content.Prompt != prompt {
		t.Fatalf("Load = %+v, err=%v", items, err)
	}
	if err := store.Remove(uuid.MustParse(item.ID)); err != nil {
		t.Fatal(err)
	}
	items, err = store.Load()
	if err != nil || len(items) != 0 {
		t.Fatalf("after Remove = %+v, err=%v", items, err)
	}
}

func TestStoreAcceptsRustModerationAndUnicodePrompt(t *testing.T) {
	prompt := strings.Repeat("🙂", 1_001)
	item := Resource{
		ID: uuid.New().String(), Kind: KindReply, Name: "Synthetic", Author: "Example",
		Content: Content{Prompt: &prompt}, Revision: 1, Moderation: json.RawMessage(`"removed"`),
	}
	store := New(t.TempDir() + "/CommunityLibrary.json")
	for _, status := range []struct{ stored, want string }{{`"removed"`, `"removed"`}, {`{"legacy":true}`, `"unknown"`}} {
		item.Moderation = json.RawMessage(status.stored)
		if err := store.SaveReply(item); err != nil {
			t.Fatal(err)
		}
		list, err := store.Load()
		if err != nil || len(list) != 1 || string(list[0].Moderation) != status.want ||
			list[0].Content.Prompt == nil || *list[0].Content.Prompt != prompt {
			t.Fatalf("reply library did not preserve prompt or moderation: err=%v", err)
		}
	}
}
