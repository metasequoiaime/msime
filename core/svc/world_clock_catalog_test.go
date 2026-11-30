package svc

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"msime/core/wire"
)

func TestWorldClockCatalogUsesEmbeddedZoneTableInGo(t *testing.T) {
	c := wire.New(wire.Options{})
	defer c.Close()
	worldClockCatalogRegister(c, &Deps{})
	raw, err := c.Call(context.Background(), "world_clock", []byte(`{"operation":"catalog"}`))
	if err != nil {
		t.Fatal(err)
	}
	var envelope struct {
		OK    bool              `json:"ok"`
		Value []json.RawMessage `json:"value"`
	}
	if err := json.Unmarshal(raw, &envelope); err != nil || !envelope.OK || len(envelope.Value) < 400 {
		t.Fatalf("catalog=%s err=%v", raw, err)
	}
	if !containsJSON(raw, `"id":"city:beijing"`) || !containsJSON(raw, `"zone":"Asia/Shanghai"`) {
		t.Fatalf("catalog missing Beijing = %s", raw)
	}
}

func TestWorldClockRejectsUnknownOperationWithoutRust(t *testing.T) {
	c := wire.New(wire.Options{})
	defer c.Close()
	worldClockCatalogRegister(c, &Deps{})
	raw, err := c.Call(context.Background(), "world_clock", []byte(`{"operation":"load"}`))
	if err != nil || string(raw) != `{"error":"world_clock_invalid","ok":false}` {
		t.Fatalf("response=%s err=%v", raw, err)
	}
}

func TestWorldClockSnapshotUsesGoWithoutRust(t *testing.T) {
	c := wire.New(wire.Options{})
	defer c.Close()
	worldClockCatalogRegister(c, &Deps{Rust: themeResolveCaller(func(context.Context, string, []byte) ([]byte, error) {
		t.Fatal("snapshot reached Rust fallback")
		return nil, nil
	})})
	params := []byte(`{"directory":"` + t.TempDir() + `","action":{"operation":"snapshot","timestamp":1792686283,"system_zone":"UTC","system_offset":0,"cities":["Asia/Tokyo"]}}`)
	raw, err := c.Call(context.Background(), "world_clock", params)
	if err != nil {
		t.Fatal(err)
	}
	if !containsJSON(raw, `"id":"system"`) || !containsJSON(raw, `"id":"Asia/Tokyo"`) || !containsJSON(raw, `"offset":"UTC+09:00"`) || !containsJSON(raw, `"text":"2026-10-22T16:24:43+00:00"`) {
		t.Fatalf("snapshot=%s", raw)
	}
}

func TestWorldClockSnapshotRequiresRustFields(t *testing.T) {
	c := wire.New(wire.Options{})
	defer c.Close()
	worldClockCatalogRegister(c, &Deps{})
	for _, action := range []string{
		`{"operation":"snapshot","system_zone":"UTC","system_offset":0,"cities":[]}`,
		`{"operation":"snapshot","timestamp":1792686283,"system_offset":0,"cities":[]}`,
		`{"operation":"snapshot","timestamp":1792686283,"system_zone":"UTC","system_offset":0}`,
		`{"operation":"snapshot","timestamp":1792686283,"system_zone":"UTC","system_offset":0,"cities":[],"extra":true}`,
	} {
		params := []byte(`{"directory":"` + t.TempDir() + `","action":` + action + `}`)
		raw, err := c.Call(context.Background(), "world_clock", params)
		if err != nil || string(raw) != `{"error":"world_clock_invalid","ok":false}` {
			t.Fatalf("action=%s response=%s err=%v", action, raw, err)
		}
	}
}

func TestWorldClockStoredActionsUseGoAndAreIdempotent(t *testing.T) {
	directory := t.TempDir()
	c := wire.New(wire.Options{})
	defer c.Close()
	worldClockCatalogRegister(c, &Deps{})
	call := func(action map[string]any) string {
		params, err := json.Marshal(map[string]any{"directory": directory, "action": action})
		if err != nil {
			t.Fatal(err)
		}
		raw, err := c.Call(context.Background(), "world_clock", params)
		if err != nil {
			t.Fatal(err)
		}
		return string(raw)
	}
	if got := call(map[string]any{"operation": "load"}); got != `{"ok":true,"value":{"cities":[]}}` {
		t.Fatalf("initial load = %s", got)
	}
	if got := call(map[string]any{"operation": "add", "id": "Asia/Tokyo"}); got != `{"ok":true,"value":{"cities":["Asia/Tokyo"]}}` {
		t.Fatalf("add = %s", got)
	}
	if got := call(map[string]any{"operation": "add", "id": "Asia/Tokyo"}); got != `{"ok":true,"value":{"cities":["Asia/Tokyo"]}}` {
		t.Fatalf("duplicate add = %s", got)
	}
	if got := call(map[string]any{"operation": "remove", "id": "Asia/Tokyo"}); got != `{"ok":true,"value":{"cities":[]}}` {
		t.Fatalf("remove = %s", got)
	}
	if _, err := os.Stat(filepath.Join(directory, worldClockFileName)); err != nil {
		t.Fatalf("stored file = %v", err)
	}
}

func TestWorldClockStoredActionsPreserveCorruption(t *testing.T) {
	directory := t.TempDir()
	if err := os.WriteFile(filepath.Join(directory, worldClockFileName), []byte("invalid"), 0o600); err != nil {
		t.Fatal(err)
	}
	c := wire.New(wire.Options{})
	defer c.Close()
	worldClockCatalogRegister(c, &Deps{})
	params, err := json.Marshal(map[string]any{"directory": directory, "action": map[string]any{"operation": "load"}})
	if err != nil {
		t.Fatal(err)
	}
	raw, err := c.Call(context.Background(), "world_clock", params)
	if err != nil || string(raw) != `{"error":"world_clock_corrupt","ok":false}` {
		t.Fatalf("corrupt = %s, err=%v", raw, err)
	}
	data, err := os.ReadFile(filepath.Join(directory, worldClockFileName))
	if err != nil || string(data) != "invalid" {
		t.Fatalf("corrupt file = %q, err=%v", data, err)
	}
}
