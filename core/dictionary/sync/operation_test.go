package sync

import (
	"encoding/json"
	"testing"
)

func TestParseOperationAcceptsCanonicalSyncedWord(t *testing.T) {
	raw := json.RawMessage(`["pinyin","ni'hao","你好",1024,true]`)
	op, ok := ParseOperation(raw)
	if !ok || !op.Live || op.Key.Code != "ni'hao" || op.HLC != 1024 {
		t.Fatalf("operation = %#v, ok = %v", op, ok)
	}
}

func TestParseOperationSkipsInvalidAndUnsupportedEntries(t *testing.T) {
	for _, raw := range []json.RawMessage{
		json.RawMessage(`["wubixsj","abcd","合成",1024,true]`),
		json.RawMessage(`["pinyin","ni hao","你好",1024,true]`),
		json.RawMessage(`["pinyin","ni'hao","你好",0,true]`),
		json.RawMessage(`["pinyin","ni'hao","你好",1024]`),
	} {
		if _, ok := ParseOperation(raw); ok {
			t.Fatalf("invalid operation accepted: %s", raw)
		}
	}
}
