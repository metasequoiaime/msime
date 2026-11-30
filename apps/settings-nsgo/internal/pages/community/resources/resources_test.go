package resources_test

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"msime/settings-nsgo/internal/caps"
	"msime/settings-nsgo/internal/hostenv"
	"msime/settings-nsgo/internal/pages/community/home"
	"msime/settings-nsgo/internal/pages/community/resources"
	"msime/settings-nsgo/internal/platform"
	"msime/settings-nsgo/internal/rust"
	"msime/settings-nsgo/internal/rust/rusttest"
	"msime/settings-nsgo/internal/shell"
)

func TestMain(m *testing.M) { nsgotest.Main(m) }

type noShell struct{}

func (noShell) Can(platform.Capability) bool                { return false }
func (noShell) OpenPanel(context.Context, string) error     { return platform.ErrUnavailable }
func (noShell) OpenLegacy(context.Context, string) error    { return platform.ErrUnavailable }
func (noShell) OpenURL(context.Context, string) error       { return platform.ErrUnavailable }
func (noShell) OpenDirectory(context.Context, string) error { return platform.ErrUnavailable }
func (noShell) CallNative(context.Context, string, any) (any, error) {
	return nil, platform.ErrUnavailable
}

const (
	theirs      = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
	mine        = "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"
	accountDir  = "/state/account"
	hostOptions = "/state/host-options.json"
	library     = "/data/files/CommunityLibrary.json"
)

func dictionary(id, name string, owned bool) map[string]any {
	return map[string]any{"id": id, "kind": "dictionary", "name": name, "description": "", "author": "作者", "revision": 3, "saves": 1200, "saved": false,
		"owned": owned, "rating_count": 2, "rating_average": 4.5, "my_rating": 0,
		"content": map[string]any{"entries": []any{
			map[string]any{"kind": "pinyin", "code": "shuishan", "word": "水杉", "weight": 100},
			map[string]any{"kind": "quick", "code": "yx", "word": "邮箱", "weight": 5},
			map[string]any{"kind": "pinyin", "code": "shu", "word": "树", "weight": 7},
		}}}
}

func reply(id, name string) map[string]any {
	return map[string]any{"id": id, "kind": "reply", "name": name, "description": "温柔", "author": "作者", "revision": 1, "saves": 3, "saved": false,
		"owned": false, "rating_count": 0, "rating_average": 0, "my_rating": 0, "content": map[string]any{"prompt": "请温柔地回复"}}
}

type fixture struct {
	app  *nsgotest.App
	core *rusttest.Core

	mu       sync.Mutex
	requests []map[string]any
	imports  []map[string]any
	library  []map[string]any
	answer   func(op string, action map[string]any) (any, error)
}

func (f *fixture) ops(op string) []map[string]any {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []map[string]any
	for _, r := range f.requests {
		if a, _ := r["action"].(map[string]any); a["operation"] == op {
			out = append(out, r)
		}
	}
	return out
}

func action(req map[string]any) map[string]any {
	a, _ := req["action"].(map[string]any)
	return a
}

// waitEnabled waits for selector to show and take input: a detail shows its entry while its request, or the refresh after an action, is still running, and its buttons stay disabled until that ends.
func (f *fixture) waitEnabled(selector string) {
	f.app.WaitUntil(5*time.Second, func() bool { return f.app.Exists(selector) && f.app.Enabled(selector) })
}

// press presses selector once it takes input.
func (f *fixture) press(selector string) {
	f.waitEnabled(selector)
	f.app.Press(selector)
}

type setup struct {
	platform string
	kind     string
	host     map[string]any
	params   map[string]any
	env      hostenv.Env
	// open is a destination opened from elsewhere before the gallery builds.
	open home.Destination
}

func start(t *testing.T, s setup) *fixture {
	t.Helper()
	mobile := hostenv.IsMobile(s.platform)
	f := &fixture{core: rusttest.New(rusttest.Options{Platform: s.platform})}
	f.answer = func(op string, a map[string]any) (any, error) {
		switch op {
		case "resource_list":
			if a["kind"] == "reply" {
				return map[string]any{"items": []any{reply(theirs, "暖心")}, "has_more": false}, nil
			}
			return map[string]any{"items": []any{dictionary(theirs, "林木词库", false), dictionary(mine, "我的词库", true)}, "has_more": true}, nil
		case "resource_detail":
			id, _ := a["id"].(string)
			if id == mine {
				return dictionary(mine, "我的词库", true), nil
			}
			return dictionary(id, "林木词库", false), nil
		case "resource_apply":
			return map[string]any{"revision": 9, "imported": 3, "resource_revision": 3}, nil
		}
		return nil, nil
	}
	request := []rust.Arg{{Name: "request", Enc: rust.EncJSON}}
	f.core.HandleJob(rust.Method{Name: "community", Shape: "buf", Args: request, Ret: "envelope", Job: rust.JobAllowed, Store: true},
		func(_ *rusttest.Job, params json.RawMessage) (any, error) {
			var req map[string]any
			_ = json.Unmarshal(params, &req)
			a := action(req)
			op, _ := a["operation"].(string)
			f.mu.Lock()
			f.requests = append(f.requests, req)
			answer := f.answer
			f.mu.Unlock()
			return answer(op, a)
		})
	f.core.Handle(rust.Method{Name: "account", Shape: "buf", Args: request, Ret: "envelope", Job: rust.JobAllowed, Store: true},
		func(json.RawMessage) (any, error) { return map[string]any{"user": map[string]any{"id": "u"}}, nil })
	f.core.HandleJob(rust.Method{Name: "dictionary.settings", Ret: "envelope", Job: rust.JobAllowed}, func(_ *rusttest.Job, params json.RawMessage) (any, error) {
		var req map[string]any
		_ = json.Unmarshal(params, &req)
		f.mu.Lock()
		f.imports = append(f.imports, req)
		f.mu.Unlock()
		text, _ := action(req)["text"].(string)
		return map[string]any{"applied": len(strings.Split(text, "\n")), "failed": 0}, nil
	})
	f.core.Handle(rust.Method{Name: "community_resource_library", Shape: "buf", Args: request, Ret: "envelope"}, func(params json.RawMessage) (any, error) {
		var req map[string]any
		_ = json.Unmarshal(params, &req)
		f.mu.Lock()
		f.library = append(f.library, req)
		f.mu.Unlock()
		return []any{}, nil
	})
	raw := map[string]json.RawMessage{}
	for k, v := range s.host {
		b, _ := json.Marshal(v)
		raw[k] = b
	}
	var opts []nsgotest.Option
	if s.params != nil {
		h := core.NewHost()
		if err := h.SetParams(s.params); err != nil {
			t.Fatal(err)
		}
		opts = append(opts, nsgotest.Host(h))
	}
	idiom := core.IdiomDesktop
	if mobile {
		idiom = core.IdiomPhone
	}
	paths := hostenv.Paths{PreferencesDirectory: "/state/prefs"}
	if !mobile {
		paths.AccountDirectory = accountDir
	}
	env := s.env
	env.Platform, env.Mobile = s.platform, mobile
	opts = append(opts, nsgotest.Environment(core.Environment{Locale: "zh-Hans", Idiom: idiom}), nsgotest.Size(1000, 3000))
	f.app = nsgotest.Start(t, func(cx *core.Scope) core.Node {
		client, err := rust.NewClient(context.Background(), f.core, rust.Options{Graph: cx, PollWait: 200 * time.Millisecond, SessionStore: map[bool]uint64{true: 5}[mobile]})
		if err != nil {
			t.Fatalf("NewClient: %v", err)
		}
		cx.Cleanup(func() { _ = client.Close() })
		shell.Provide(cx, shell.Deps{Env: env, Paths: paths, Client: client, Shell: noShell{},
			Caps: caps.Caps{Platform: s.platform, Mobile: mobile, Host: raw, Shell: noShell{}}})
		if s.open != "" {
			home.Open(cx, s.open)
		}
		return core.View{Style: core.Style{Padding: core.All(16)}, Children: []core.Node{resources.New(cx, s.kind)}}
	}, opts...)
	return f
}

func TestTheListAsksForItsKindScopeAndSearch(t *testing.T) {
	f := start(t, setup{platform: hostenv.PlatformLinux, kind: resources.KindDictionary})
	f.app.WaitFor("resource-"+theirs, 5*time.Second)
	first := f.ops("resource_list")[0]
	if a := action(first); a["kind"] != "dictionary" || a["scope"] != "" || a["search"] != "" || a["offset"] != float64(0) || first["directory"] != accountDir {
		t.Fatalf("first list request %v", first)
	}
	f.app.WaitFor("resource-"+theirs+" >> text:☆ 4.5 分 · 1,200 人收藏", 5*time.Second)
	f.app.WaitFor("resource-"+mine+" >> text:我的作品", 5*time.Second)
	f.app.Press("scope-saved")
	f.app.WaitUntil(5*time.Second, func() bool { return len(f.ops("resource_list")) == 2 })
	if a := action(f.ops("resource_list")[1]); a["scope"] != "saved" {
		t.Errorf("scope request %v", a)
	}
	f.app.WaitFor("text:收藏的词库", 5*time.Second)
	f.app.Type("gallery-search", "林")
	f.app.Submit("gallery-search")
	f.app.WaitUntil(5*time.Second, func() bool { return len(f.ops("resource_list")) == 3 })
	if a := action(f.ops("resource_list")[2]); a["scope"] != "saved" || a["search"] != "林" {
		t.Errorf("search request %v", a)
	}
	f.app.WaitFor("load-more", 5*time.Second)
	f.app.Press("load-more")
	f.app.WaitUntil(5*time.Second, func() bool { return len(f.ops("resource_list")) == 4 })
	if a := action(f.ops("resource_list")[3]); a["offset"] != float64(2) || a["search"] != "林" {
		t.Errorf("next page request %v", a)
	}
}

func TestADestinationOpensTheGalleryInItsScope(t *testing.T) {
	f := start(t, setup{platform: hostenv.PlatformWindows, kind: resources.KindReply, open: home.PublishedReply})
	f.app.WaitFor("text:我的回复模板作品", 5*time.Second)
	// The gallery asks for its first page before it switches to the destination's scope, so the scoped request can follow the title.
	f.app.WaitUntil(5*time.Second, func() bool {
		for _, req := range f.ops("resource_list") {
			if a := action(req); a["scope"] == "mine" && a["kind"] == "reply" {
				return true
			}
		}
		return false
	})
	if !f.app.Exists("scope-mine") || !f.app.Find("scope-mine").Props.Selected {
		t.Errorf("the scope tabs do not show 我的作品")
	}
}

func TestDetailSavesImportsAndReports(t *testing.T) {
	f := start(t, setup{platform: hostenv.PlatformLinux, kind: resources.KindDictionary, env: hostenv.Env{HostOptions: hostOptions}})
	f.app.WaitFor("resource-"+theirs, 5*time.Second)
	f.app.Press("resource-" + theirs)
	f.app.WaitFor("resource-detail", 5*time.Second)
	f.app.WaitFor("text:词条预览 · 3 条", 5*time.Second)
	f.press("save")
	f.app.WaitUntil(5*time.Second, func() bool { return len(f.ops("resource_save")) == 1 })
	if a := action(f.ops("resource_save")[0]); a["id"] != theirs || a["saved"] != true {
		t.Errorf("save action %v", a)
	}
	f.app.WaitUntil(5*time.Second, func() bool { return len(f.ops("resource_detail")) >= 2 })
	f.press("apply-cloud")
	f.app.WaitFor("text:已导入云端词库，新增或更新 3 个词条。", 5*time.Second)
	if a := action(f.ops("resource_apply")[0]); a["id"] != theirs || a["resource_revision"] != float64(3) {
		t.Errorf("apply action %v", a)
	}
	f.press("apply-local")
	f.app.WaitFor("text:已导入本机词库，应用 3 个词条。", 5*time.Second)
	f.mu.Lock()
	imports := append([]map[string]any(nil), f.imports...)
	f.mu.Unlock()
	if len(imports) != 2 {
		t.Fatalf("%d local imports, want one per entry kind", len(imports))
	}
	pinyin, quick := action(imports[0]), action(imports[1])
	if imports[0]["host_options"] != hostOptions || pinyin["kind"] != "pinyin" || pinyin["format"] != "standard" || pinyin["text"] != "水杉\tshuishan\t100\n树\tshu\t7" {
		t.Errorf("pinyin import %v", imports[0])
	}
	if quick["kind"] != "quick_phrase" || quick["text"] != "邮箱\tyx\t5" || !strings.HasPrefix(quick["request_id"].(string), "community-local-") {
		t.Errorf("quick phrase import %v", quick)
	}
	f.press("report")
	f.app.Press("report-reason-1")
	f.app.Type("report-detail", "  不合适 ")
	f.app.Press("report-submit")
	f.app.WaitUntil(5*time.Second, func() bool { return len(f.ops("report")) == 1 })
	if a := action(f.ops("report")[0]); a["kind"] != "dictionaries" || a["id"] != theirs || a["reason"] != "色情低俗" || a["detail"] != "不合适" {
		t.Errorf("report action %v", a)
	}
	f.app.WaitFor("text:已收到举报，我们会尽快处理。", 5*time.Second)
	f.app.WaitFor("block", 5*time.Second)
}

func TestWithoutContributionsTheDetailHasNoPublishingRatingOrReport(t *testing.T) {
	f := start(t, setup{platform: hostenv.PlatformAndroid, kind: resources.KindDictionary, host: map[string]any{"community_contribution": false}})
	f.app.WaitFor("resource-"+theirs, 5*time.Second)
	if f.app.Exists("publish-open") {
		t.Error("publishing shows without contributions")
	}
	for _, req := range f.ops("resource_list") {
		if _, has := req["directory"]; has || req["session_store"] != float64(5) {
			t.Fatalf("a phone request %v", req)
		}
	}
	f.app.Press("resource-" + theirs)
	f.app.WaitFor("resource-detail", 5*time.Second)
	for _, id := range []string{"rate-1", "report", "apply-local"} {
		if f.app.Exists(id) {
			t.Errorf("%s shows", id)
		}
	}
	f.app.WaitFor("block", 5*time.Second)
}

func TestOnesOwnResourceCanBeUnpublished(t *testing.T) {
	f := start(t, setup{platform: hostenv.PlatformWindows, kind: resources.KindDictionary})
	f.app.WaitFor("resource-"+mine, 5*time.Second)
	f.app.Press("resource-" + mine)
	// The detail is drawn again once its full entry arrives; acting before then can press a view that is being replaced.
	f.waitEnabled("edit-open")
	if f.app.Exists("block") || f.app.Exists("report") {
		t.Error("one's own resource offers to report or block")
	}
	f.press("unpublish")
	f.press("unpublish-ok")
	f.app.WaitUntil(5*time.Second, func() bool { return len(f.ops("resource_unpublish")) == 1 })
	f.app.WaitFor("resource-gallery-dictionary", 5*time.Second)
}

func TestPublishingADictionaryChecksItsEntriesAndKeepsItsID(t *testing.T) {
	f := start(t, setup{platform: hostenv.PlatformLinux, kind: resources.KindDictionary})
	f.mu.Lock()
	inner := f.answer
	fails := 1
	f.answer = func(op string, a map[string]any) (any, error) {
		if op == "resource_publish" && fails > 0 {
			fails--
			return nil, rusttest.Failf("community_rate_limited", nil)
		}
		return inner(op, a)
	}
	f.mu.Unlock()
	f.app.WaitFor("publish-open", 5*time.Second)
	f.app.Press("publish-open")
	f.app.WaitFor("editor-dialog", 5*time.Second)
	f.app.Press("editor-submit")
	f.app.WaitFor("text:请填写有效内容并确认拥有公开发布所需的权利。", 5*time.Second)
	f.app.Type("editor-name", "我的林木")
	f.app.Press("editor-add")
	f.app.WaitFor("text:词条不能为空、不能重复，权重必须为非负整数，且最多 128 条。", 5*time.Second)
	f.app.Type("editor-code", " linmu ")
	f.app.Type("editor-word", "林木")
	f.app.Press("editor-add")
	f.app.WaitFor("text:林木 · linmu · 100000", 5*time.Second)
	f.app.Press("editor-agree")
	f.app.Press("editor-submit")
	f.app.WaitFor("text:请求过于频繁，请稍后再试。", 5*time.Second)
	f.app.Press("editor-submit")
	f.app.WaitUntil(5*time.Second, func() bool { return len(f.ops("resource_publish")) == 2 })
	a1, a2 := action(f.ops("resource_publish")[0]), action(f.ops("resource_publish")[1])
	if a1["id"] != a2["id"] || len(a1["id"].(string)) != 36 {
		t.Errorf("a retry changed the publication id: %v then %v", a1["id"], a2["id"])
	}
	content, _ := a2["content"].(map[string]any)
	entries, _ := content["entries"].([]any)
	if a2["kind"] != "dictionary" || a2["name"] != "我的林木" || a2["revision"] != float64(0) || len(entries) != 1 {
		t.Fatalf("publish action %v", a2)
	}
	if e := entries[0].(map[string]any); e["kind"] != "pinyin" || e["code"] != "linmu" || e["word"] != "林木" || e["weight"] != float64(100000) {
		t.Errorf("published entry %v", e)
	}
	if _, has := content["prompt"]; has {
		t.Errorf("a dictionary carries a prompt: %v", content)
	}
	f.app.WaitForGone("editor-dialog", 5*time.Second)
}

func TestAPhoneKeepsAReplyForItsKeyboard(t *testing.T) {
	f := start(t, setup{platform: hostenv.PlatformIOS, kind: resources.KindReply, params: map[string]any{resources.ParamCommunityLibrary: library}})
	f.mu.Lock()
	inner := f.answer
	f.answer = func(op string, a map[string]any) (any, error) {
		if op == "resource_detail" {
			r := reply(theirs, "暖心")
			r["saved"] = true
			return r, nil
		}
		return inner(op, a)
	}
	f.mu.Unlock()
	f.app.WaitFor("resource-"+theirs, 5*time.Second)
	f.app.Press("resource-" + theirs)
	f.app.WaitFor("text:请温柔地回复", 5*time.Second)
	f.press("store-reply")
	f.app.WaitFor("text:已添加到高情商回复键盘；只有点按生成时才会发送文字。", 5*time.Second)
	if a := action(f.ops("resource_save")[0]); a["saved"] != true {
		t.Errorf("save action %v", a)
	}
	f.mu.Lock()
	kept := append([]map[string]any(nil), f.library...)
	f.mu.Unlock()
	if len(kept) != 1 || kept[0]["file"] != library {
		t.Fatalf("library requests %v", kept)
	}
	item, _ := action(kept[0])["item"].(map[string]any)
	if action(kept[0])["operation"] != "save_reply" || item["id"] != theirs || item["saved"] != true {
		t.Errorf("kept %v", kept[0])
	}
	f.press("remove-reply")
	f.app.WaitFor("text:已从本机高情商回复键盘移除，社区收藏保留。", 5*time.Second)
}

func TestDesktopsHaveNoReplyKeyboard(t *testing.T) {
	f := start(t, setup{platform: hostenv.PlatformLinux, kind: resources.KindReply, params: map[string]any{resources.ParamCommunityLibrary: library}})
	f.app.WaitFor("resource-"+theirs, 5*time.Second)
	f.app.Press("resource-" + theirs)
	f.app.WaitFor("resource-detail", 5*time.Second)
	if f.app.Exists("store-reply") {
		t.Error("a desktop offers the reply keyboard")
	}
}

func TestWordingOfFailures(t *testing.T) {
	f := start(t, setup{platform: hostenv.PlatformLinux, kind: resources.KindDictionary})
	f.mu.Lock()
	f.answer = func(op string, a map[string]any) (any, error) {
		return nil, rusttest.Failf("community_storage", nil)
	}
	f.mu.Unlock()
	f.app.Press("scope-mine")
	f.app.WaitFor("text:无法安全保存本地模板，请稍后重试。", 5*time.Second)
}

func TestWeightsAndEntries(t *testing.T) {
	for in, want := range map[string]int64{"": 0, " 12 ": 12, "100000": 100000, "1e3": 1000} {
		if got, ok := resources.ParseWeight(in); !ok || got != want {
			t.Errorf("ParseWeight(%q) = %d, %v", in, got, ok)
		}
	}
	for _, bad := range []string{"-1", "1.5", "abc", "9007199254740992"} {
		if _, ok := resources.ParseWeight(bad); ok {
			t.Errorf("ParseWeight(%q) accepted", bad)
		}
	}
	entries, ok := resources.AddEntry(nil, "pinyin", " a ", "啊", "1")
	if !ok || entries[0].Code != "a" {
		t.Fatalf("AddEntry %v %v", entries, ok)
	}
	if _, ok := resources.AddEntry(entries, "pinyin", "a", "啊", "2"); ok {
		t.Error("a duplicate entry was added")
	}
	if _, ok := resources.AddEntry(entries, "wubi", "a", "啊", "2"); !ok {
		t.Error("the same word of another kind was refused")
	}
	if resources.Publishable(resources.KindReply, "名字", "", "   ", nil, false, true) {
		t.Error("a blank prompt is publishable")
	}
	if !resources.Publishable(resources.KindReply, "名字", "", "回复", nil, true, false) {
		t.Error("an update needs the agreement")
	}
}
