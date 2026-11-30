//go:build !linux

package svc

import (
	"encoding/json"
	"testing"

	"msime/core/wire"
)

// prefsTestRegisterSettingsSave registers settings.save_preferences beside the rows, as the areas do off Linux.
func prefsTestRegisterSettingsSave(c *wire.Core) {
	prefsSettingsSaveRegister(c, &Deps{})
}

// prefsTestDescribeSettingsSave checks settings.save_preferences describes as the recorded Rust registration (settings.rs:587-597) where this build target registers it.
func prefsTestDescribeSettingsSave(t *testing.T, recorded map[string]json.RawMessage) {
	t.Helper()
	c := wire.New(wire.Options{})
	prefsSettingsSaveRegister(c, &Deps{})
	got, ok := c.Lookup("settings.save_preferences")
	if _, compiled := compiledPlatform(); !compiled {
		if ok {
			t.Error("settings.save_preferences is registered on a target without a settings host")
		}
		return
	}
	if !ok {
		t.Fatal("settings.save_preferences is not registered")
	}
	raw, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	if !svcTestSameJSON(t, raw, recorded["settings.save_preferences"]) {
		t.Errorf("settings.save_preferences: %s, recorded %s", raw, recorded["settings.save_preferences"])
	}
}

// settings.save_preferences is dispatch::call("save_preferences", params): the same answers, its invalid params naming save_preferences.
func TestPrefsSettingsSaveIsSavePreferences(t *testing.T) {
	c := prefsTestCore()
	if _, compiled := compiledPlatform(); !compiled {
		// iOS builds this file too (GOOS ios carries the darwin tag) but has no settings host.
		if _, ok := c.Lookup("settings.save_preferences"); ok {
			t.Error("settings.save_preferences is registered on a target without a settings host")
		}
		return
	}
	if e := prefsTestCall(t, c, "settings.save_preferences", []int{1}); e.Error != wire.CodeInvalidParams || e.Method != "save_preferences" || e.Detail != "params must be an object" {
		t.Errorf("invalid params: %s", e.raw)
	}
	if e := prefsTestCall(t, c, "settings.save_preferences", map[string]any{"directory": "rel", "expected_revision": 0, "snapshot": map[string]any{}}); e.Error != prefsDirectoryRelative {
		t.Errorf("relative directory: %s", e.raw)
	}
	dir := t.TempDir()
	snap := prefsTestCall(t, c, "load_preferences", dir).snapshot(t)
	if e := prefsTestCall(t, c, "settings.save_preferences", map[string]any{"directory": dir, "expected_revision": 0, "snapshot": prefsTestSubmission(snap)}); !e.OK || e.revision(t) != 1 {
		t.Errorf("save: %s", e.raw)
	}
	if e := prefsTestCall(t, c, "settings.save_preferences", map[string]any{"directory": dir, "expected_revision": 0, "snapshot": prefsTestSubmission(snap)}); e.Error != "preferences changed; reload before saving" {
		t.Errorf("stale save: %s", e.raw)
	}
}
