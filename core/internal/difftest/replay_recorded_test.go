package difftest

import (
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

var replayRecordedCases = []struct{ name, method, recorded, current string }{
	{"release date", "support.app_info", `{"ok":true,"value":{"version":"0.59.4","release_date":"2026-11-16"}}`, `{"ok":true,"value":{"version":"0.59.4","release_date":"2026-11-17"}}`},
	{"devices", "desktop.voice_capture_devices", `{"ok":true,"value":[{"backend":"macos","id":"synthetic-mic","label":"Synthetic microphone"}]}`, `{"ok":true,"value":[]}`},
	{"Finder extension", "macos.application_info", `{"ok":true,"value":{"bundle_identifier":"test.synthetic","display_name":"Synthetic"}}`, `{"ok":true,"value":{"bundle_identifier":"test.synthetic","display_name":"Synthetic.app"}}`},
}

func replayRecordedDecode(t *testing.T, text string) any {
	t.Helper()
	value, err := decodeJSON([]byte(text))
	if err != nil {
		t.Fatal(err)
	}
	return value
}

func TestReplayRecordedAllowsOnlyTypedEnvironmentChanges(t *testing.T) {
	for _, test := range replayRecordedCases {
		t.Run(test.name, func(t *testing.T) {
			a, b := replayRecordedDecode(t, test.recorded), replayRecordedDecode(t, test.current)
			beforeA, beforeB := Encode(a), Encode(b)
			if !replayRecordedEqual("darwin", test.method, a, b) || !replayRecordedEqual("darwin", test.method, b, a) {
				t.Fatal("environment change rejected")
			}
			if string(Encode(a)) != string(beforeA) || string(Encode(b)) != string(beforeB) {
				t.Fatal("comparison mutated inputs")
			}
		})
	}
	for _, test := range []struct{ method, recorded, current string }{
		{"support.app_info", replayRecordedCases[0].recorded, `{"ok":true,"value":{"version":"0.60.0","release_date":"2026-11-17"}}`},
		{"support.app_info", replayRecordedCases[0].recorded, `{"ok":true,"value":{"version":"0.59.4","release_date":"2026-02-30"}}`},
		{"support.app_info", replayRecordedCases[0].recorded, `{"ok":true,"value":{"version":"0.59.4","release_date":17}}`},
		{"support.app_info", replayRecordedCases[0].recorded, `{"ok":true,"value":{"version":"0.59.4"}}`},
		{"desktop.voice_capture_devices", replayRecordedCases[1].recorded, `{"ok":true,"value":null}`},
		{"desktop.voice_capture_devices", replayRecordedCases[1].recorded, `{"ok":true,"value":[{"backend":"windows","id":"synthetic","label":"Synthetic"}]}`},
		{"desktop.voice_capture_devices", replayRecordedCases[1].recorded, `{"ok":true,"value":[{"backend":"macos","id":7,"label":"Synthetic"}]}`},
		{"desktop.voice_capture_devices", replayRecordedCases[1].recorded, `{"ok":true,"value":[{"backend":"macos","id":"synthetic","label":"Synthetic","extra":true}]}`},
		{"macos.application_info", replayRecordedCases[2].recorded, `{"ok":true,"value":{"bundle_identifier":"test.other","display_name":"Synthetic.app"}}`},
		{"macos.application_info", replayRecordedCases[2].recorded, `{"ok":true,"value":{"bundle_identifier":"test.synthetic","display_name":"Unrelated.app"}}`},
		{"macos.application_info", replayRecordedCases[2].recorded, `{"ok":true,"value":{"bundle_identifier":"test.synthetic","display_name":12}}`},
		{"support.app_info", `{"ok":false,"error":"one"}`, `{"ok":false,"error":"two"}`},
		{"support.app_info", replayRecordedCases[0].recorded, `{"ok":false,"error":"failed"}`},
		{"other.method", replayRecordedCases[0].recorded, replayRecordedCases[0].current},
	} {
		if replayRecordedEqual("darwin", test.method, replayRecordedDecode(t, test.recorded), replayRecordedDecode(t, test.current)) {
			t.Errorf("accepted business/schema change: %s %s", test.method, test.current)
		}
	}
	for _, test := range replayRecordedCases[1:] {
		if replayRecordedEqual("linux", test.method, replayRecordedDecode(t, test.recorded), replayRecordedDecode(t, test.current)) {
			t.Errorf("macOS rule applied on Linux: %s", test.method)
		}
	}
}

func TestReplayEnvironmentDriftDoesNotWeakenBackendComparison(t *testing.T) {
	for _, test := range replayRecordedCases {
		t.Run(test.name, func(t *testing.T) {
			session := &Session{Name: "environment", Platform: "darwin", Steps: []Step{{Step: 1, Method: test.method, Params: json.RawMessage("null"), Envelope: json.RawMessage(test.recorded)}}}
			current := fakeBackendOf(t, "recorded:"+test.current)
			res, err := Replay(context.Background(), session, Options{A: current, B: current})
			if err != nil || res.AsRecorded != 1 || len(res.NotAsRecorded) != 0 || len(res.Diffs) != 0 {
				t.Fatalf("environment replay: %+v, %v", res, err)
			}
			res, err = Replay(context.Background(), session, Options{A: current, B: fakeBackendOf(t, "recorded:"+test.recorded)})
			if err != nil || res.AsRecorded != 1 || len(res.Diffs) != 1 || res.Diffs[0].Where != "envelope" || res.Diffs[0].Method != test.method {
				t.Fatalf("backend difference hidden: %+v, %v", res, err)
			}
		})
	}
}

func TestReplayRecordedBusinessAndErrorChangesRemainFailures(t *testing.T) {
	for _, envelope := range []string{`{"ok":true,"value":{"version":"0.60.0","release_date":"2026-11-17"}}`, `{"ok":false,"error":"new_error"}`} {
		session := &Session{Name: "business", Platform: "darwin", Steps: []Step{{Step: 1, Method: "support.app_info", Params: json.RawMessage("null"), Envelope: json.RawMessage(replayRecordedCases[0].recorded)}}}
		current := fakeBackendOf(t, "recorded:"+envelope)
		res, err := Replay(context.Background(), session, Options{A: current, B: current})
		if err != nil || res.AsRecorded != 0 || !reflect.DeepEqual(res.NotAsRecorded, []string{"1 support.app_info"}) || len(res.Diffs) != 0 {
			t.Fatalf("business change accepted: %+v %v", res, err)
		}
	}
}

func replayRecordedLinuxCapabilitiesPair(t *testing.T, platform string) (any, any) {
	t.Helper()
	// 录制的 OrbStack Linux 与隔离查询的 Ubuntu 有四个机器字段不同；朗读命令可用性的实际漂移另行验证。
	recorded := map[string]any{"ok": true, "value": map[string]any{
		"platform": platform, "arch": "aarch64", "os_version": "Debian GNU/Linux 12 (bookworm)", "kernel_version": "7.2.12-orbstack-00394-gbecdd6130068",
		"system_fonts": true, "read_aloud": false, "candidate_font_controls": true,
		"expand_candidates": false, "candidate_preedit_font": false, "candidate_selection_appearance": false,
		"candidate_row_colors": false, "candidate_item_geometry": false,
		"input_schemes": []any{"quanpin", "wubi"}, "edition": map[string]any{"id": "full"},
	}}
	current := replayRecordedDecode(t, string(Encode(recorded))).(map[string]any)
	value := current["value"].(map[string]any)
	value["arch"], value["os_version"], value["kernel_version"] = "x86_64", "Ubuntu 26.04.1 LTS", "7.0.0-43-generic"
	value["device_model"] = "ASUS System Product Name"
	return recorded, current
}

func TestReplayRecordedLinuxHostCapabilitiesEnvironment(t *testing.T) {
	for _, responsePlatform := range []string{"linux", "macos", "windows", "ios", "android", "harmony"} {
		t.Run(responsePlatform, func(t *testing.T) {
			recorded, current := replayRecordedLinuxCapabilitiesPair(t, responsePlatform)
			beforeRecorded, beforeCurrent := string(Encode(recorded)), string(Encode(current))
			if !replayRecordedEqual("linux", "settings.host_capabilities", recorded, current) || !replayRecordedEqual("linux", "settings.host_capabilities", current, recorded) {
				t.Fatal("Linux 机器信息漂移被拒绝")
			}
			if string(Encode(recorded)) != beforeRecorded || string(Encode(current)) != beforeCurrent {
				t.Fatal("录制比对修改了原始响应")
			}
			for _, sessionPlatform := range []string{"darwin", "windows", "ios", "android", "harmony", ""} {
				if replayRecordedEqual(sessionPlatform, "settings.host_capabilities", recorded, current) {
					t.Errorf("Linux 环境规则应用到 session %q", sessionPlatform)
				}
			}
		})
	}
	for _, field := range []string{"os_version", "device_model"} {
		recorded, current := replayRecordedLinuxCapabilitiesPair(t, "linux")
		current.(map[string]any)["value"].(map[string]any)[field] = strings.Repeat("界", 80)
		if !replayRecordedEqual("linux", "settings.host_capabilities", recorded, current) {
			t.Errorf("%s 应按 80 个字符的 Rust 标签上限接受", field)
		}
	}
	recorded, current := replayRecordedLinuxCapabilitiesPair(t, "linux")
	current.(map[string]any)["value"].(map[string]any)["kernel_version"] = strings.Repeat("k", 64)
	if !replayRecordedEqual("linux", "settings.host_capabilities", recorded, current) {
		t.Error("64 字节可见 ASCII 内核标识应接受")
	}
}

func TestReplayRecordedLinuxHostCapabilitiesRejectsInvalidMachineFields(t *testing.T) {
	for field, invalidValues := range map[string][]any{
		"arch":           {nil, 7, "", "amd64", "arm64", "future_arch", "x86_64\n"},
		"os_version":     {nil, 7, "", " Ubuntu", "Ubuntu ", "Ubuntu\nLTS", strings.Repeat("界", 81)},
		"kernel_version": {nil, 7, "", "7.0 generic", "7.0\n", "内核", strings.Repeat("k", 65), "7.0\x7f"},
		"device_model":   {nil, 7, "", " Model", "Model ", "Model\a", strings.Repeat("界", 81)},
	} {
		for _, invalid := range invalidValues {
			recorded, current := replayRecordedLinuxCapabilitiesPair(t, "linux")
			current.(map[string]any)["value"].(map[string]any)[field] = invalid
			if replayRecordedEqual("linux", "settings.host_capabilities", recorded, current) || replayRecordedEqual("linux", "settings.host_capabilities", current, recorded) {
				t.Errorf("接受无效机器字段 %s=%q", field, invalid)
			}
		}
	}
	for _, field := range []string{"arch", "os_version", "kernel_version"} {
		for _, removeRecorded := range []bool{false, true} {
			recorded, current := replayRecordedLinuxCapabilitiesPair(t, "linux")
			missing := current
			if removeRecorded {
				missing = recorded
			}
			delete(missing.(map[string]any)["value"].(map[string]any), field)
			if replayRecordedEqual("linux", "settings.host_capabilities", recorded, current) {
				t.Errorf("接受遗漏的必有字段 %s", field)
			}
		}
	}
}

func TestReplayRecordedLinuxHostCapabilitiesKeepsOtherFieldsStrict(t *testing.T) {
	for field, changed := range map[string]any{
		"platform": "windows", "system_fonts": false,
		"desktop_session": "ubuntu:GNOME (wayland)", "input_method_framework": "IBus", "candidate_panel_limit": "gnome_shell",
		"expand_candidates": true, "candidate_preedit_font": true, "candidate_selection_appearance": true,
		"candidate_row_colors": true, "candidate_item_geometry": true,
		"candidate_font_controls": false, "input_schemes": []any{"quanpin"}, "edition": map[string]any{"id": "wubi"}, "future_capability": true,
	} {
		recorded, current := replayRecordedLinuxCapabilitiesPair(t, "linux")
		current.(map[string]any)["value"].(map[string]any)[field] = changed
		if replayRecordedEqual("linux", "settings.host_capabilities", recorded, current) {
			t.Errorf("机器信息规则掩盖了其它字段 %s", field)
		}
	}
	for _, change := range []func(map[string]any){
		func(envelope map[string]any) { envelope["ok"] = false; envelope["error"] = "new_error" },
		func(envelope map[string]any) { envelope["value"] = nil },
		func(envelope map[string]any) { envelope["error"] = "unexpected_error" },
		func(envelope map[string]any) { envelope["future_envelope"] = true },
	} {
		recorded, current := replayRecordedLinuxCapabilitiesPair(t, "linux")
		change(current.(map[string]any))
		if replayRecordedEqual("linux", "settings.host_capabilities", recorded, current) {
			t.Error("机器信息规则掩盖了信封变化")
		}
	}
	recorded, current := replayRecordedLinuxCapabilitiesPair(t, "linux")
	if replayRecordedEqual("linux", "other.method", recorded, current) {
		t.Error("机器信息规则应用到其它方法")
	}
}

func TestReplayRecordedLinuxHostCapabilitiesBackendComparison(t *testing.T) {
	recorded, current := replayRecordedLinuxCapabilitiesPair(t, "linux")
	session := &Session{Name: "linux-environment", Platform: "linux", Steps: []Step{{Step: 1, Method: "settings.host_capabilities", Params: json.RawMessage(`{"platform":"linux"}`), Envelope: Encode(recorded)}}}
	a := fakeBackendOf(t, "recorded:"+string(Encode(current)))
	result, err := Replay(context.Background(), session, Options{A: a, B: a})
	if err != nil || result.AsRecorded != 1 || len(result.NotAsRecorded) != 0 || len(result.Diffs) != 0 {
		t.Fatalf("机器漂移回放: %+v %v", result, err)
	}
	for _, field := range []string{"arch", "os_version", "kernel_version", "device_model"} {
		b := replayRecordedDecode(t, string(Encode(current))).(map[string]any)
		value := b["value"].(map[string]any)
		if field == "device_model" {
			delete(value, field)
		} else {
			value[field] = recorded.(map[string]any)["value"].(map[string]any)[field]
		}
		result, err = Replay(context.Background(), session, Options{A: a, B: fakeBackendOf(t, "recorded:"+string(Encode(b)))})
		if err != nil || result.AsRecorded != 1 || len(result.Diffs) != 1 || result.Diffs[0].Where != "envelope" || result.Diffs[0].Method != "settings.host_capabilities" {
			t.Fatalf("%s 的 A-B 差异被掩盖: %+v %v", field, result, err)
		}
	}
	// system_fonts 和其它业务能力仍须报告为录制不一致。
	current.(map[string]any)["value"].(map[string]any)["system_fonts"] = false
	business := fakeBackendOf(t, "recorded:"+string(Encode(current)))
	result, err = Replay(context.Background(), session, Options{A: business, B: business})
	if err != nil || result.AsRecorded != 0 || !reflect.DeepEqual(result.NotAsRecorded, []string{"1 settings.host_capabilities"}) || len(result.Diffs) != 0 {
		t.Fatalf("system_fonts 变化被掩盖: %+v %v", result, err)
	}
}

func TestReplayRecordedLinuxReadAloudEnvironment(t *testing.T) {
	for _, platform := range []string{"linux", "macos", "windows", "ios", "android", "harmony"} {
		recorded, current := replayRecordedLinuxCapabilitiesPair(t, platform)
		current.(map[string]any)["value"].(map[string]any)["read_aloud"] = true
		if !replayRecordedEqual("linux", "settings.host_capabilities", recorded, current) || !replayRecordedEqual("linux", "settings.host_capabilities", current, recorded) {
			t.Errorf("Linux PATH 中 spd-say 可用性漂移被拒绝: %s", platform)
		}
	}
	for _, recordedSide := range []bool{false, true} {
		for _, invalid := range []any{nil, 0, "true", []any{true}} {
			recorded, current := replayRecordedLinuxCapabilitiesPair(t, "linux")
			changed := current
			if recordedSide {
				changed = recorded
			}
			changed.(map[string]any)["value"].(map[string]any)["read_aloud"] = invalid
			if replayRecordedEqual("linux", "settings.host_capabilities", recorded, current) {
				t.Errorf("接受 read_aloud 非布尔值: %v", invalid)
			}
		}
		recorded, current := replayRecordedLinuxCapabilitiesPair(t, "linux")
		missing := current
		if recordedSide {
			missing = recorded
		}
		delete(missing.(map[string]any)["value"].(map[string]any), "read_aloud")
		if replayRecordedEqual("linux", "settings.host_capabilities", recorded, current) {
			t.Error("接受缺失的 read_aloud")
		}
	}
}

func TestReplayRecordedLinuxReadAloudBackendComparison(t *testing.T) {
	recorded, current := replayRecordedLinuxCapabilitiesPair(t, "linux")
	current.(map[string]any)["value"].(map[string]any)["read_aloud"] = true
	session := &Session{Name: "linux-read-aloud", Platform: "linux", Steps: []Step{{Step: 1, Method: "settings.host_capabilities", Params: json.RawMessage(`{"platform":"linux"}`), Envelope: Encode(recorded)}}}
	a := fakeBackendOf(t, "recorded:"+string(Encode(current)))
	result, err := Replay(context.Background(), session, Options{A: a, B: a})
	if err != nil || result.AsRecorded != 1 || len(result.NotAsRecorded) != 0 || len(result.Diffs) != 0 {
		t.Fatalf("朗读命令漂移回放: %+v %v", result, err)
	}
	withoutCommand := replayRecordedDecode(t, string(Encode(current))).(map[string]any)
	withoutCommand["value"].(map[string]any)["read_aloud"] = false
	for _, reverse := range []bool{false, true} {
		aEnvelope, bEnvelope := current, any(withoutCommand)
		if reverse {
			aEnvelope, bEnvelope = bEnvelope, aEnvelope
		}
		result, err = Replay(context.Background(), session, Options{A: fakeBackendOf(t, "recorded:"+string(Encode(aEnvelope))), B: fakeBackendOf(t, "recorded:"+string(Encode(bEnvelope)))})
		if err != nil || result.AsRecorded != 1 || len(result.Diffs) != 1 || result.Diffs[0].Where != "envelope" || result.Diffs[0].Method != "settings.host_capabilities" {
			t.Fatalf("read_aloud 的 A-B 差异被掩盖: %+v %v", result, err)
		}
	}
}
