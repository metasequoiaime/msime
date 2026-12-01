package sync

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestParseLedgerRecordsValidatesDevicesAndSharedEntries(t *testing.T) {
	writers := []string{strings.Repeat("a", 32)}
	devices := [][]json.RawMessage{{json.RawMessage(`"` + writers[0] + `"`), json.RawMessage(`0`), json.RawMessage(`10`), json.RawMessage(`false`)}}
	entries := [][]json.RawMessage{{
		json.RawMessage(`"pinyin"`), json.RawMessage(`"ni'hao"`), json.RawMessage(`"你好"`),
		json.RawMessage(`1024`), json.RawMessage(`0`), json.RawMessage(`1`), json.RawMessage(`true`),
	}}
	records, ok := ParseLedgerRecords(1, "head", "key", "lineage", writers, devices, entries)
	if !ok || len(records) != 1 {
		t.Fatalf("records = %#v, ok = %v", records, ok)
	}
	if !records[WordKey{Kind: "pinyin", Code: "ni'hao", Word: "你好"}].Live {
		t.Fatal("live record missing")
	}
}

func TestParseLedgerRecordsRejectsDuplicateDevicesAndEntries(t *testing.T) {
	writer := strings.Repeat("a", 32)
	device := [][]json.RawMessage{{json.RawMessage(`"` + writer + `"`), json.RawMessage(`0`), json.RawMessage(`0`), json.RawMessage(`false`)}}
	entry := []json.RawMessage{json.RawMessage(`"quick"`), json.RawMessage(`"q1"`), json.RawMessage(`"合成"`), json.RawMessage(`1024`), json.RawMessage(`0`), json.RawMessage(`1`), json.RawMessage(`true`)}
	if _, ok := ParseLedgerRecords(1, "head", "key", "lineage", []string{writer}, append(device, device[0]), [][]json.RawMessage{entry}); ok {
		t.Fatal("duplicate device accepted")
	}
	if _, ok := ParseLedgerRecords(1, "head", "key", "lineage", []string{writer}, device, [][]json.RawMessage{entry, entry}); ok {
		t.Fatal("duplicate entry accepted")
	}
}

func TestParseLedgerRecordsSkipsUnknownKindsAfterStructuralChecks(t *testing.T) {
	writer := strings.Repeat("a", 32)
	device := [][]json.RawMessage{{json.RawMessage(`"` + writer + `"`), json.RawMessage(`0`), json.RawMessage(`0`), json.RawMessage(`false`)}}
	unknown := []json.RawMessage{json.RawMessage(`"future"`), json.RawMessage(`"bad code"`), json.RawMessage(`"合成"`), json.RawMessage(`1024`), json.RawMessage(`0`), json.RawMessage(`1`), json.RawMessage(`true`)}
	records, ok := ParseLedgerRecords(1, "head", "key", "lineage", []string{writer}, device, [][]json.RawMessage{unknown})
	if !ok || len(records) != 0 {
		t.Fatalf("unknown records = %#v, ok = %v", records, ok)
	}
}
