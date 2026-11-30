package difftest

import (
	"context"
	"encoding/json"
	"testing"
)

const replayRecordedOobeUnknown = `{"ok":true,"value":{"preferences_saved":true,"resources_ready":false,"onboarding_seen":null,"system_enabled":null,"system_current":null}}`
const replayRecordedOobeKnown = `{"ok":true,"value":{"preferences_saved":true,"resources_ready":false,"onboarding_seen":null,"system_enabled":true,"system_current":false}}`

func TestReplayRecordedLinuxOobeAllowsOnlyHostProbeFacts(t *testing.T) {
	a, b := replayRecordedDecode(t, replayRecordedOobeUnknown), replayRecordedDecode(t, replayRecordedOobeKnown)
	beforeA, beforeB := string(Encode(a)), string(Encode(b))
	if !replayRecordedEqual("linux", "settings.oobe_status", a, b) || !replayRecordedEqual("linux", "settings.oobe_status", b, a) {
		t.Fatal("Linux 探针从未知变为布尔状态不应破坏旧录制的重现")
	}
	if string(Encode(a)) != beforeA || string(Encode(b)) != beforeB {
		t.Fatal("比较修改了原始响应")
	}
	for _, platform := range []string{"darwin", "windows", ""} {
		if replayRecordedEqual(platform, "settings.oobe_status", a, b) {
			t.Errorf("Linux 实测规则扩展到了 %q", platform)
		}
	}
	for _, field := range []string{"system_enabled", "system_current"} {
		for _, bad := range []any{"false", json.Number("0"), []any{}, map[string]any{}} {
			current := replayRecordedDecode(t, replayRecordedOobeKnown).(map[string]any)
			current["value"].(map[string]any)[field] = bad
			if replayRecordedEqual("linux", "settings.oobe_status", a, current) {
				t.Errorf("接受非 Option<bool> 的 %s: %#v", field, bad)
			}
		}
		current := replayRecordedDecode(t, replayRecordedOobeKnown).(map[string]any)
		delete(current["value"].(map[string]any), field)
		if replayRecordedEqual("linux", "settings.oobe_status", a, current) {
			t.Errorf("接受缺失字段 %s", field)
		}
	}
	for _, field := range []string{"preferences_saved", "resources_ready", "onboarding_seen", "unexpected"} {
		current := replayRecordedDecode(t, replayRecordedOobeKnown).(map[string]any)
		value := current["value"].(map[string]any)
		if flag, ok := value[field].(bool); ok {
			value[field] = !flag
		} else {
			value[field] = true
		}
		if replayRecordedEqual("linux", "settings.oobe_status", a, current) {
			t.Errorf("主机状态规则吞掉业务/新增字段差异 %s", field)
		}
	}
}

func TestReplayRecordedLinuxOobeBackendDifferencesRemainStrict(t *testing.T) {
	session := &Session{Name: "linux-oobe", Platform: "linux", Steps: []Step{{Step: 1, Method: "settings.oobe_status", Params: json.RawMessage("null"), Envelope: json.RawMessage(replayRecordedOobeUnknown)}}}
	current := fakeBackendOf(t, "recorded:"+replayRecordedOobeKnown)
	result, err := Replay(context.Background(), session, Options{A: current, B: current})
	if err != nil || result.AsRecorded != 1 || len(result.NotAsRecorded) != 0 || len(result.Diffs) != 0 {
		t.Fatalf("主机探针录制重现失败: %+v, %v", result, err)
	}
	for _, changed := range []string{replayRecordedOobeUnknown, `{"ok":true,"value":{"preferences_saved":false,"resources_ready":false,"onboarding_seen":null,"system_enabled":true,"system_current":false}}`} {
		result, err := Replay(context.Background(), session, Options{A: current, B: fakeBackendOf(t, "recorded:"+changed)})
		if err != nil || result.AsRecorded != 1 || len(result.Diffs) != 1 || result.Diffs[0].Where != "envelope" {
			t.Fatalf("A-B 的系统或偏好差异被放过: %+v, %v", result, err)
		}
	}
}
