package plugins

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"msime/core/base/sjson"
)

func TestScriptGrantsFiltersBeforeDeduplicatingButLimitsRawRows(t *testing.T) {
	hash := strings.Repeat("0", 64)
	rows := []any{
		map[string]any{"id": "same", "hash": hash, "granted": []string{"rewrite_commit"}},
		map[string]any{"id": "same", "hash": hash, "enabled": true, "granted": []string{"persist_data", "read_commit", "future", "read_commit"}},
		map[string]any{"id": "same", "hash": hash, "enabled": false},
		map[string]any{"id": "../outside", "hash": hash},
		map[string]any{"id": "bad-hash", "hash": strings.Repeat("A", 64)},
	}
	for len(rows) < MaxScriptGrantsEntries {
		rows = append(rows, nil)
	}
	rows = append(rows, map[string]any{"id": "after-limit", "hash": hash})
	raw, err := sjson.Marshal(map[string]any{"format_version": uint64(1), "revision_epoch": uint64(2), "revision": uint64(3), "plugins": rows})
	if err != nil {
		t.Fatal(err)
	}
	document, unknown := parseScriptGrants(raw)
	if unknown || document.Revision != 3 || document.RevisionEpoch != 2 || len(document.Plugins) != 1 || document.Plugins[0].ID != "same" || !document.Plugins[0].Enabled || !reflect.DeepEqual(document.Plugins[0].Granted, []string{"read_commit", "persist_data"}) {
		t.Fatalf("grant filtering or ordering changed: %#v", document)
	}
	for _, field := range []string{"revision", "revision_epoch"} {
		raw := fmt.Sprintf(`{"format_version":1,%q:%d,"plugins":[{"id":"valid","hash":%q}]}`, field, MaxScriptRevision, hash)
		document, unknown := parseScriptGrants([]byte(raw))
		if unknown || len(document.Plugins) != 0 || document.Revision != 0 || document.RevisionEpoch != 0 {
			t.Fatalf("excessive grant generation was clamped instead of rejected: %s", raw)
		}
	}
}

func TestScriptGrantRevisionClockAndRollover(t *testing.T) {
	for _, tc := range []struct {
		name       string
		document   ScriptGrantsDocument
		now        time.Time
		epoch, rev uint64
	}{
		{"wall clock", ScriptGrantsDocument{Revision: 3}, time.Unix(100, 123456789), 0, 100123456},
		{"clock moved back", ScriptGrantsDocument{Revision: 50}, time.Unix(0, 0), 0, 51},
		{"before epoch", ScriptGrantsDocument{}, time.Unix(-1, 0), 0, 1},
		{"rollover", ScriptGrantsDocument{RevisionEpoch: 7, Revision: MaxScriptRevision - 1}, time.Unix(100, 0), 8, 100000000},
		{"future clock", ScriptGrantsDocument{}, time.Unix(10000000000, 0), 0, MaxScriptRevision - 1},
	} {
		advanceScriptGrantRevision(&tc.document, tc.now)
		if tc.document.RevisionEpoch != tc.epoch || tc.document.Revision != tc.rev {
			t.Errorf("%s: %#v", tc.name, tc.document)
		}
	}
}

func TestScriptHealthRetainsDiagnosticEntriesAndDuplicates(t *testing.T) {
	root := packageFolder(t, map[string][]byte{ScriptHealthFile: []byte(`{"format_version":1,"plugins":[{"id":"../diagnostic","hash":"not-a-hash","disabled":"slow"},{"id":"../diagnostic","hash":"not-a-hash","disabled":"slow"},{"id":"x","hash":"x","disabled":"unknown"},{"id":"x","disabled":"failed"}]}`)})
	health := ScriptHealthRecords(root)
	if len(health) != 2 || health[0].ID != "../diagnostic" || health[0].Hash != "not-a-hash" || health[0] != health[1] {
		t.Fatalf("health was treated as authorization: %#v", health)
	}
	if len(ScriptHealthRecords("relative")) != 0 {
		t.Fatal("relative health directory accepted")
	}
}
