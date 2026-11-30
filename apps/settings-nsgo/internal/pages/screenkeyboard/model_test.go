package screenkeyboard

import (
	"slices"
	"testing"
)

func TestGraphemesKeepWhatAUserSeesAsOneCharacter(t *testing.T) {
	got := graphemes("á，👨‍👩‍👧🇨🇳1️⃣👍🏽。")
	want := []string{"á", "，", "👨‍👩‍👧", "🇨🇳", "1️⃣", "👍🏽", "。"}
	if !slices.Equal(got, want) {
		t.Errorf("graphemes = %q, want %q", got, want)
	}
	if len(graphemes("")) != 0 {
		t.Error("an empty field has characters")
	}
}

func TestResetSubjectsNameOnlyWhatThePageShows(t *testing.T) {
	join := func(head, last string) string { return head + "和" + last }
	for _, tc := range []struct {
		in   []string
		want string
	}{
		{nil, "屏幕键盘设置"},
		{[]string{"间距"}, "间距"},
		{[]string{"高度", "间距"}, "高度和间距"},
		{[]string{"高度", "间距", "顶部语音入口", "工具栏按钮"}, "高度、间距、顶部语音入口和工具栏按钮"},
	} {
		if got := resetSubjects(tc.in, "、", join, "屏幕键盘设置"); got != tc.want {
			t.Errorf("resetSubjects(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestKeySoundPacksAreTheCatalogsPerKeySoundPacksInOrder(t *testing.T) {
	got := keySoundPacks([]SoundPack{{ID: "a", Kind: "sound", Mode: "keys"}, {ID: "b", Kind: "music"}, {ID: "c", Kind: "sound"}, {ID: "d", Kind: "sound", Mode: "sequence"}})
	if len(got) != 2 || got[0].ID != "a" || got[1].ID != "c" {
		t.Errorf("key packs %v", got)
	}
}
