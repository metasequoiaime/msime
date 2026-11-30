package prefs_test

import (
	"strings"
	"testing"

	"msime/core/base/hostplatform"
	"msime/core/base/sjson"
	"msime/core/hostsurface"
	"msime/core/prefs"
	"msime/core/prefs/settingsdoc"
)

func TestPortCPageNumberHostControls(t *testing.T) {
	// rust: ../tests/candidate_page_number.rs::hosts_that_draw_page_numbers_expose_the_page_number_control
	for _, platform := range []hostplatform.Platform{hostplatform.Linux, hostplatform.Windows, hostplatform.MacOS, hostplatform.Android, hostplatform.IOS, hostplatform.Harmony} {
		want := platform == hostplatform.Linux || platform == hostplatform.Windows || platform == hostplatform.MacOS || platform == hostplatform.Android
		if got := hostsurface.ForPlatform(platform).CandidatePageNumber; got != want {
			t.Errorf("%v 页码能力 %v，期望 %v", platform, got, want)
		}
	}
}

func TestPortCEnglishOnlineLocalOptIn(t *testing.T) {
	// rust: preferences/tests.rs::english_online_is_an_explicit_local_opt_in
	defaults := prefs.DefaultPreferences()
	if defaults.EnglishOnlineCandidates {
		t.Error("在线英文默认应关闭")
	}
	encoded, err := sjson.Marshal(defaults)
	if err != nil {
		t.Fatal(err)
	}
	var legacy map[string]any
	if err := sjson.Unmarshal(encoded, &legacy); err != nil {
		t.Fatal(err)
	}
	delete(legacy, "english_online_candidates")
	encoded, err = sjson.Marshal(legacy)
	if err != nil {
		t.Fatal(err)
	}
	var decoded prefs.Preferences
	if err := sjson.Unmarshal(encoded, &decoded); err != nil {
		t.Fatal(err)
	}
	if decoded.EnglishOnlineCandidates {
		t.Error("旧文档在线英文默认应关闭")
	}
	enabled := defaults
	enabled.EnglishOnlineCandidates = true
	encoded, err = sjson.Marshal(enabled)
	if err != nil {
		t.Fatal(err)
	}
	if err := sjson.Unmarshal(encoded, &decoded); err != nil {
		t.Fatal(err)
	}
	if !decoded.EnglishOnlineCandidates {
		t.Error("在线英文开启未读回")
	}
	exported, err := settingsdoc.ExportDocument(enabled)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(exported, "english_online_candidates") {
		t.Error("本机在线英文选择不得导出")
	}
}
