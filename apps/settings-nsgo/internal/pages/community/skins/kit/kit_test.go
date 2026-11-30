package kit_test

import (
	"regexp"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"msime/settings-nsgo/internal/pages/community/skins/kit"
	"msime/settings-nsgo/internal/rust"
)

func TestMain(m *testing.M) { nsgotest.Main(m) }

func TestARequestNamesOnlyTheDirectoriesItHas(t *testing.T) {
	phone := kit.Where{StateRoot: "/state"}.Request(map[string]any{"operation": "keyboard_skin_list"})
	if _, ok := phone["directory"]; ok {
		t.Error("a phone's request names an account directory; its core injects session_store")
	}
	if phone["state_root"] != "/state" || phone["skins_directory"] != nil {
		t.Errorf("phone request %v", phone)
	}
	desk := kit.Where{Account: "/acct", Skins: "/skins"}.Request(map[string]any{"operation": "candidate_skin_sync"})
	if desk["directory"] != "/acct" || desk["skins_directory"] != "/skins" || desk["state_root"] != nil {
		t.Errorf("desktop request %v", desk)
	}
}

func TestPublicationFieldsAreBoundedByCharacters(t *testing.T) {
	if f := kit.PublishFields("  ", ""); f.NameValid {
		t.Error("a blank name is valid")
	}
	if f := kit.PublishFields(strings.Repeat("字", 32), strings.Repeat("说", 280)); !f.NameValid || !f.DescriptionOK {
		t.Errorf("32 and 280 characters read %+v", f)
	}
	if f := kit.PublishFields(strings.Repeat("字", 33), strings.Repeat("说", 281)); f.NameValid || f.DescriptionOK {
		t.Errorf("33 and 281 characters read %+v", f)
	}
	if got := kit.BoundName(strings.Repeat("名", 40)); len([]rune(got)) != 32 {
		t.Errorf("BoundName keeps %d characters", len([]rune(got)))
	}
}

func TestAPublicationIDIsAVersionFourUUID(t *testing.T) {
	re := regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)
	a, b := kit.UUID(), kit.UUID()
	if !re.MatchString(a) || a == b {
		t.Errorf("UUIDs %q %q", a, b)
	}
}

func TestNumbersAreGroupedByThousands(t *testing.T) {
	for n, want := range map[int]string{0: "0", 999: "999", 1000: "1,000", 1234567: "1,234,567"} {
		if got := kit.Number(n); got != want {
			t.Errorf("Number(%d) = %q", n, got)
		}
	}
}

// The community codes are worded the same on every page: a page's own sentence where it has one, the shared one otherwise, and never the server's text.
func TestCommunityCodesAreWordedByPage(t *testing.T) {
	var got map[string]string
	nsgotest.Start(t, func(cx *core.Scope) core.Node {
		e := func(code string) error { return &rust.Error{Code: code} }
		got = map[string]string{
			"candidate forbidden":  kit.CandidateSkinMessage(cx, e("community_forbidden"), false),
			"candidate invalid":    kit.CandidateSkinMessage(cx, e("community_invalid"), false),
			"candidate publishing": kit.CandidateSkinMessage(cx, e("community_invalid"), true),
			"candidate license":    kit.CandidateSkinMessage(cx, e("candidate_skin_license_required"), false),
			"keyboard full":        kit.KeyboardSkinMessage(cx, e("community_skin_library_full")),
			"keyboard banned":      kit.KeyboardSkinMessage(cx, e("community_account_banned")),
			"publish unauthorized": kit.KeyboardPublishMessage(cx, e("community_unauthorized")),
			"block self":           kit.BlockMessage(cx, e("community_invalid"), true),
			"block cancelled":      kit.BlockMessage(cx, e("community_cancelled"), true),
			"unknown":              kit.KeyboardSkinMessage(cx, e("something_new")),
		}
		return core.View{}
	}, nsgotest.Environment(core.Environment{Locale: "zh-Hans"}))
	want := map[string]string{
		"candidate forbidden":  "下载后才能评分，且不能给自己的作品评分。",
		"candidate invalid":    "内容无效，请修改后重试。",
		"candidate publishing": "服务器未接受这款皮肤：请确认图片每边不超过 2048 像素、能被正常解码，且皮肤 ID 不与内置主题重名。",
		"candidate license":    "发布前请在 skin.toml 的 [license] 中填写素材授权 assets。",
		"keyboard full":        "最多保存 12 套皮肤，请先删除不需要的设计。",
		"keyboard banned":      "该账号已被封禁，暂时无法使用账号相关功能",
		"publish unauthorized": "请先登录后再发布皮肤。",
		"block self":           "不能屏蔽自己。",
		"block cancelled":      "",
		"unknown":              "社区暂时不可用，请稍后重试。",
	}
	for k, w := range want {
		if got[k] != w {
			t.Errorf("%s: %q, want %q", k, got[k], w)
		}
	}
}
