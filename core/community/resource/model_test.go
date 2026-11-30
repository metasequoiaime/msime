package resource

import (
	"fmt"
	"strings"
	"testing"

	"msime/core/base/serde"
	"msime/core/base/sjson"
)

func TestResourceContentKeepsTypeAndUnicodeBounds(t *testing.T) {
	reply := strings.Repeat("🙂", 2_000)
	for _, tc := range []struct {
		name    string
		kind    Kind
		content Content
		valid   bool
	}{
		{"reply-unicode-limit", KindReply, Content{Prompt: &reply}, true},
		{"phrase-unicode-limit", KindPhrase, Content{Phrases: []SharedPhrase{{Text: strings.Repeat("🙂", 1_000)}}}, true},
		{"phrase-unicode-overflow", KindPhrase, Content{Phrases: []SharedPhrase{{Text: strings.Repeat("🙂", 1_001)}}}, false},
		{"phrase-line-breaks", KindPhrase, Content{Phrases: []SharedPhrase{{Text: "synthetic\r\nexample"}}}, true},
		{"phrase-tab", KindPhrase, Content{Phrases: []SharedPhrase{{Text: "synthetic\texample"}}}, false},
		{"phrase-group-padding", KindPhrase, Content{Phrases: []SharedPhrase{{Text: "synthetic", Group: " padded"}}}, false},
		{"phrase-mixed-content", KindPhrase, Content{Prompt: &reply, Phrases: []SharedPhrase{{Text: "synthetic"}}}, false},
		{"dictionary", KindDictionary, Content{Entries: []SharedWord{{Kind: "quick", Code: "s", Word: "synthetic", Weight: 0}}}, true},
		{"dictionary-duplicate", KindDictionary, Content{Entries: []SharedWord{{Kind: "quick", Code: "s", Word: "synthetic"}, {Kind: "quick", Code: "s", Word: "synthetic", Weight: 1}}}, false},
		{"dictionary-distinct-kinds", KindDictionary, Content{Entries: []SharedWord{{Kind: "quick", Code: "s", Word: "synthetic"}, {Kind: "wubi98", Code: "s", Word: "synthetic"}}}, true},
		{"dictionary-negative-weight", KindDictionary, Content{Entries: []SharedWord{{Kind: "quick", Code: "s", Word: "synthetic", Weight: -1}}}, false},
		{"empty-reply", KindReply, Content{}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := ValidPublication(tc.kind, "Synthetic", "", tc.content, 0); got != tc.valid {
				t.Fatalf("valid publication=%t, want %t", got, tc.valid)
			}
		})
	}
	words := make([]SharedWord, 128)
	for i := range words {
		words[i] = SharedWord{Kind: "pinyin", Code: fmt.Sprintf("synthetic%d", i), Word: strings.Repeat("例", 1_024)}
	}
	if ValidPublication(KindDictionary, "Synthetic", "", Content{Entries: words}, 0) {
		t.Fatal("publication exceeded its encoded byte budget")
	}
}

func TestResourceContentUsesDefaultsAndOmitsEmptyVectors(t *testing.T) {
	var content Content
	if err := serde.Parse([]byte(`{"phrases":[{"text":"synthetic"}]}`), &content); err != nil {
		t.Fatal(err)
	}
	content.Entries = []SharedWord{}
	data, err := sjson.Marshal(content)
	if err != nil || string(data) != `{"phrases":[{"text":"synthetic","group":""}]}` {
		t.Fatalf("serialized defaults: %s, %v", data, err)
	}
	for _, invalid := range []string{
		`{"entries":[{"kind":"new-kind","code":"s","word":"synthetic","weight":0}]}`,
		`{"entries":[{"kind":"quick","code":"s","word":"synthetic"}]}`,
		`{"phrases":[{"text":"synthetic","extra":true}]}`,
		`{"phrases":null}`,
	} {
		if err := serde.Parse([]byte(invalid), &content); err == nil {
			t.Fatalf("resource content accepted %s", invalid)
		}
	}
}
