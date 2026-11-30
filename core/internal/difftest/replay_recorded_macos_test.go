package difftest

import "testing"

func TestReplayRecordedMacosHostCapabilitiesAllowsOnlyReleaseDrift(t *testing.T) {
	recorded := map[string]any{
		"ok": true,
		"value": map[string]any{
			"platform":     "macos",
			"arch":         "aarch64",
			"os_version":   "27.2.1",
			"system_fonts": true,
		},
	}
	current := map[string]any{
		"ok": true,
		"value": map[string]any{
			"platform":     "macos",
			"arch":         "aarch64",
			"os_version":   "27.2",
			"system_fonts": true,
		},
	}
	if !replayRecordedEqual("darwin", "settings.host_capabilities", recorded, current) {
		t.Fatal("macOS release version drift should be accepted")
	}
	current["value"].(map[string]any)["system_fonts"] = false
	if replayRecordedEqual("darwin", "settings.host_capabilities", recorded, current) {
		t.Fatal("capability changes must remain strict")
	}
}

func TestReplayRecordedMacosHostCapabilitiesRejectsInvalidRelease(t *testing.T) {
	recorded := map[string]any{
		"ok": true,
		"value": map[string]any{
			"platform":     "macos",
			"arch":         "aarch64",
			"os_version":   "27.2.1",
			"system_fonts": true,
		},
	}
	for _, version := range []string{"", "beta", "27.2\n", "27.2.123456789012345678901234567890"} {
		current := map[string]any{
			"ok": true,
			"value": map[string]any{
				"platform":     "macos",
				"arch":         "aarch64",
				"os_version":   version,
				"system_fonts": true,
			},
		}
		if replayRecordedEqual("darwin", "settings.host_capabilities", recorded, current) {
			t.Errorf("invalid macOS release %q was accepted", version)
		}
	}
}
