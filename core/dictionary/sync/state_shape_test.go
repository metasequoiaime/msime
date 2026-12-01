package sync

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestValidStateShapeRequiresNestedFieldsWhenPresent(t *testing.T) {
	base := map[string]any{"format": 1, "device": strings.Repeat("a", 32), "clock": 0}
	raw, _ := json.Marshal(base)
	if !ValidStateShape(raw, false, false, false, nil) {
		t.Fatal("minimal state shape rejected")
	}
	base["ledger"] = map[string]any{"epoch": 0, "seq": 0, "head": "head", "events": 0, "bytes": 0, "sealed": nil, "key_id": "key", "generation": 0, "lineage": "lineage", "replica": map[string]any{"writers": []any{}, "devices": []any{}, "entries": []any{}}}
	raw, _ = json.Marshal(base)
	if !ValidStateShape(raw, true, false, false, nil) {
		t.Fatal("ledger shape rejected")
	}
	if ValidStateShape(raw, true, true, false, nil) {
		t.Fatal("missing sealed shape accepted")
	}
}

func TestValidStateShapeChecksDataKeyHexLengths(t *testing.T) {
	raw := json.RawMessage(`{"format":1,"device":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","clock":0}`)
	valid := StateKey{KeyID: strings.Repeat("a", 32), Event: strings.Repeat("b", 64), Checkpoint: strings.Repeat("c", 64)}
	if !ValidStateShape(raw, false, false, false, []StateKey{valid}) {
		t.Fatal("valid data key rejected")
	}
	valid.Event = "upper"
	if ValidStateShape(raw, false, false, false, []StateKey{valid}) {
		t.Fatal("invalid data key accepted")
	}
}
