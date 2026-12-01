package sync

import (
	"encoding/json"
	"testing"
)

func TestValidWordKeyMatchesSyncKinds(t *testing.T) {
	valid := []WordKey{
		{Kind: "pinyin", Code: "ni'hao", Word: "你好"},
		{Kind: "cantonese", Code: "nei hou", Word: "你好"},
		{Kind: "wubi98", Code: "abcd", Word: "合成"},
		{Kind: "quick", Code: "q1", Word: "第一行\n第二行"},
		{Kind: "english", Code: "dont", Word: "don't"},
	}
	for _, key := range valid {
		if !ValidWordKey(key) {
			t.Fatalf("valid key rejected: %#v", key)
		}
	}
	for _, key := range []WordKey{
		{Kind: "pinyin", Code: "ni hao", Word: "你好"},
		{Kind: "cantonese", Code: "nei5 hou", Word: "你好"},
		{Kind: "wubi", Code: "abcde", Word: "合成"},
		{Kind: "quick", Code: "q_1", Word: "合成"},
		{Kind: "english", Code: "a b", Word: "合成"},
	} {
		if ValidWordKey(key) {
			t.Fatalf("invalid key accepted: %#v", key)
		}
	}
}

func TestIsSyncedKindExcludesTheUnreleasedWubiVariant(t *testing.T) {
	for _, kind := range []string{"pinyin", "cantonese", "english", "quick", "wubi", "wubi98"} {
		if !IsSyncedKind(kind) {
			t.Fatalf("synced kind rejected: %q", kind)
		}
	}
	for _, kind := range []string{"wubixsj", "future"} {
		if IsSyncedKind(kind) {
			t.Fatalf("unsynced kind accepted: %q", kind)
		}
	}
}

func TestParseWordKeyTupleRejectsMalformedValues(t *testing.T) {
	valid := []json.RawMessage{json.RawMessage(`"pinyin"`), json.RawMessage(`"ni'hao"`), json.RawMessage(`"你好"`)}
	if key, ok := ParseWordKeyTuple(valid); !ok || key.Kind != "pinyin" {
		t.Fatalf("key = %#v, ok = %v", key, ok)
	}
	if _, ok := ParseWordKeyTuple(valid[:2]); ok {
		t.Fatal("short tuple accepted")
	}
}
