package skins_test

import (
	"context"
	"encoding/json"
	"sync"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"msime/settings-nsgo/internal/caps"
	"msime/settings-nsgo/internal/hostenv"
	"msime/settings-nsgo/internal/pages/community/skins"
	"msime/settings-nsgo/internal/pages/skin/editor/keyboard"
	"msime/settings-nsgo/internal/platform"
	"msime/settings-nsgo/internal/prefs"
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
	theirs = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
	mine   = "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"
	trial  = "cccccccc-cccc-4ccc-8ccc-cccccccccccc"
)

func entry(id, name string, owned bool) skins.Skin {
	d := keyboard.Default()
	d.Background = 0x334455
	return skins.Skin{ID: id, Name: name, Author: "作者", Design: d, Downloads: 3, RatingCount: 0, Owned: owned, Category: "cute"}
}

type fixture struct {
	t     testing.TB
	app   *nsgotest.App
	core  *rusttest.Core
	prefs *rusttest.Preferences
	dir   string

	mu       sync.Mutex
	actions  []map[string]any
	requests []map[string]any
	trials   []map[string]any
}

func (f *fixture) ops(op string) []map[string]any {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []map[string]any
	for i, a := range f.actions {
		if a["operation"] == op {
			out = append(out, f.requests[i])
		}
	}
	return out
}

func start(t *testing.T, host map[string]any) *fixture {
	t.Helper()
	dir := t.TempDir()
	f := &fixture{t: t, core: rusttest.New(rusttest.Options{Platform: hostenv.PlatformAndroid}), dir: dir}
	f.prefs = f.core.ServePhonePreferences(dir, map[string]any{"global_theme": "system"})
	f.core.Handle(rust.Method{Name: "community", Shape: "buf", Args: []rust.Arg{{Name: "request", Enc: rust.EncJSON}}, Ret: "envelope", Job: rust.JobAllowed, Store: true},
		func(params json.RawMessage) (any, error) {
			var req map[string]any
			_ = json.Unmarshal(params, &req)
			action, _ := req["action"].(map[string]any)
			f.mu.Lock()
			f.actions = append(f.actions, action)
			f.requests = append(f.requests, req)
			f.mu.Unlock()
			switch action["operation"] {
			case "keyboard_skin_list":
				return map[string]any{"skins": []skins.Skin{entry(theirs, "晴空", false), entry(mine, "我的设计", true)}, "has_more": false}, nil
			case "keyboard_skin_detail":
				id, _ := action["id"].(string)
				return entry(id, map[string]string{theirs: "晴空", mine: "我的设计"}[id], id == mine), nil
			case "keyboard_skin_install":
				// Rust writes the trial's skin into the preferences.
				f.prefs.Write("global_theme", "custom")
				return map[string]any{"skin": map[string]any{"id": theirs, "name": "晴空", "design": entry(theirs, "", false).Design},
					"trial": map[string]string{"id": trial, "name": "晴空"}}, nil
			case "keyboard_skin_set_category":
				s := entry(mine, "我的设计", true)
				s.Category, _ = action["category"].(string)
				return s, nil
			}
			return nil, nil
		})
	f.core.Handle(rust.Method{Name: "keyboard_skin_trial", Shape: "buf", Args: []rust.Arg{{Name: "request", Enc: rust.EncJSON}}, Ret: "envelope"},
		func(params json.RawMessage) (any, error) {
			var req map[string]any
			_ = json.Unmarshal(params, &req)
			f.mu.Lock()
			f.trials = append(f.trials, req)
			f.mu.Unlock()
			if a, _ := req["action"].(map[string]any); a["keep"] == false {
				f.prefs.Write("global_theme", "system")
			}
			return map[string]any{"revision": 9}, nil
		})
	f.core.Handle(rust.Method{Name: "custom_skin_library", Shape: "buf", Args: []rust.Arg{{Name: "request", Enc: rust.EncJSON}}, Ret: "envelope"},
		func(json.RawMessage) (any, error) {
			return []keyboard.Saved{{ID: "dddddddd-dddd-4ddd-8ddd-dddddddddddd", Name: "夜航", Design: keyboard.Default()}}, nil
		})
	raw := map[string]json.RawMessage{}
	for k, v := range host {
		b, _ := json.Marshal(v)
		raw[k] = b
	}
	var store *prefs.Store
	f.app = nsgotest.Start(t, func(cx *core.Scope) core.Node {
		client, err := rust.NewClient(context.Background(), f.core, rust.Options{Graph: cx, PollWait: 200 * time.Millisecond})
		if err != nil {
			t.Fatalf("NewClient: %v", err)
		}
		cx.Cleanup(func() { _ = client.Close() })
		store = prefs.Open(cx, client, dir)
		shell.Provide(cx, shell.Deps{Env: hostenv.Env{Platform: hostenv.PlatformAndroid, Mobile: true}, Paths: hostenv.Paths{PreferencesDirectory: dir},
			Client: client, Prefs: store, Shell: noShell{}, Caps: caps.Caps{Platform: hostenv.PlatformAndroid, Mobile: true, Host: raw, Shell: noShell{}}})
		return core.View{Style: core.Style{Padding: core.All(16)}, Children: []core.Node{core.Dynamic(func(cx *core.Scope) core.Node {
			if store.State() != prefs.Ready {
				return core.View{}
			}
			return skins.New(cx)
		})}}
	}, nsgotest.Environment(core.Environment{Locale: "zh-Hans", Idiom: core.IdiomPhone}), nsgotest.Size(420, 3000))
	f.app.WaitFor("keyboard-gallery", 5*time.Second)
	f.app.WaitFor("skin-"+theirs, 5*time.Second)
	// Another process's write reaches the store through its watch, which the store asks for on a goroutine: a test's prefs.Write before it is in place is never heard.
	f.app.WaitUntil(5*time.Second, func() bool { return len(f.core.Watched()) == 1 })
	return f
}

// open presses an entry's card and waits until its full entry is read: until then the detail's actions are disabled.
func (f *fixture) open(id string) {
	f.t.Helper()
	f.app.Press("skin-" + id)
	f.app.WaitFor("keyboard-detail", 5*time.Second)
	f.app.WaitForGone("text:正在读取皮肤详情…", 5*time.Second)
}

func TestADownloadedSkinIsTriedAndKept(t *testing.T) {
	f := start(t, nil)
	list := f.ops("keyboard_skin_list")[0]
	if _, ok := list["directory"]; ok {
		t.Error("a phone's request names an account directory")
	}
	if list["state_root"] != f.dir {
		t.Errorf("the list names state root %v", list["state_root"])
	}
	f.open(theirs)
	f.app.Press("download")
	f.app.WaitFor("text:已下载并开始试用；关闭此页会恢复原皮肤。", 5*time.Second)
	f.app.Find("text:正在试用：晴空")
	install := f.ops("keyboard_skin_install")
	if len(install) != 1 || install[0]["state_root"] != f.dir {
		t.Fatalf("install %v", install)
	}
	if a := install[0]["action"].(map[string]any); a["id"] != theirs || a["name"] != "晴空" {
		t.Errorf("install action %v", a)
	}
	f.app.Press("trial-keep")
	f.app.WaitFor("text:已保留这款皮肤。", 5*time.Second)
	f.mu.Lock()
	finish := f.trials[0]
	f.mu.Unlock()
	a, _ := finish["action"].(map[string]any)
	if finish["directory"] != f.dir || a["operation"] != "finish" || a["id"] != trial || a["keep"] != true {
		t.Errorf("finish %v", finish)
	}
	if f.prefs.Get("global_theme") != "custom" {
		t.Error("keeping the trial lost the skin")
	}
}

func TestGoingBackDuringATrialRestoresThePreviousSkin(t *testing.T) {
	f := start(t, nil)
	f.open(theirs)
	f.app.Press("download")
	f.app.WaitFor("trial-restore", 5*time.Second)
	f.app.Press("detail-back")
	f.app.WaitFor("skin-"+theirs, 5*time.Second)
	f.mu.Lock()
	n := len(f.trials)
	var keep any
	if n > 0 {
		keep = f.trials[0]["action"].(map[string]any)["keep"]
	}
	f.mu.Unlock()
	if n != 1 || keep != false {
		t.Errorf("going back finished %d trials, keep %v", n, keep)
	}
	if f.prefs.Get("global_theme") != "system" {
		t.Error("the previous skin did not come back")
	}
}

func TestMineShowsOnlyOwnWorkWithItsCategory(t *testing.T) {
	f := start(t, nil)
	f.app.Press("scope-mine")
	f.app.WaitUntil(5*time.Second, func() bool { return len(f.ops("keyboard_skin_list")) == 2 })
	f.app.WaitForGone("skin-"+theirs, 5*time.Second)
	f.app.Find("text:你的公开设计")
	f.app.Press("skin-" + mine)
	f.app.WaitFor("own-category", 5*time.Second)
	if f.app.Exists("rate-1") || f.app.Exists("report") || f.app.Exists("block") {
		t.Error("one's own skin offers rating, reporting or blocking")
	}
	f.app.Find("unpublish")
}

func TestPublishingSendsASavedDesign(t *testing.T) {
	f := start(t, nil)
	f.app.Press("publish-open")
	f.app.WaitFor("publish-name", 5*time.Second)
	if got := f.app.Find("publish-name").Text; got != "夜航" {
		t.Errorf("the name is %q", got)
	}
	f.app.Press("publish-submit")
	f.app.WaitFor("text:请填写有效名称和说明，并确认拥有公开发布所需的素材权利。", 5*time.Second)
	f.app.Press("publish-agree")
	f.app.Press("publish-submit")
	f.app.WaitFor("text:已发布到社区。", 5*time.Second)
	pub := f.ops("keyboard_skin_publish")
	if len(pub) != 1 {
		t.Fatalf("%d publishes", len(pub))
	}
	a := pub[0]["action"].(map[string]any)
	if a["name"] != "夜航" || a["category"] != "other" || a["design"] == nil || a["id"] == "dddddddd-dddd-4ddd-8ddd-dddddddddddd" {
		t.Errorf("publish %v", a)
	}
}

func TestWithoutContributionsThereIsNoPublishingOrRating(t *testing.T) {
	f := start(t, map[string]any{"community_contribution": false})
	if f.app.Exists("publish-open") {
		t.Error("a host without contributions offers publishing")
	}
	f.app.Press("skin-" + theirs)
	f.app.WaitFor("download", 5*time.Second)
	if f.app.Exists("rate-1") || f.app.Exists("report") {
		t.Error("a host without contributions offers rating or reporting")
	}
}

func TestDesktopsOfferTheTabOnlyWhereThePageHasNoResources(t *testing.T) {
	for platformName, want := range map[string]bool{hostenv.PlatformMacOS: true, hostenv.PlatformWindows: false, hostenv.PlatformLinux: false} {
		core2 := rusttest.New(rusttest.Options{Platform: platformName})
		core2.Handle(rust.Method{Name: "community", Job: rust.JobAllowed}, func(json.RawMessage) (any, error) { return nil, nil })
		var offered bool
		nsgotest.Start(t, func(cx *core.Scope) core.Node {
			client, err := rust.NewClient(context.Background(), core2, rust.Options{Graph: cx, PollWait: 200 * time.Millisecond})
			if err != nil {
				t.Fatal(err)
			}
			cx.Cleanup(func() { _ = client.Close() })
			shell.Provide(cx, shell.Deps{Env: hostenv.Env{Platform: platformName}, Client: client, Shell: noShell{},
				Caps: caps.Caps{Platform: platformName, Shell: noShell{}}})
			return core.Dynamic(func(cx *core.Scope) core.Node {
				offered = skins.Offered(cx)
				return core.View{}
			})
		})
		if offered != want {
			t.Errorf("%s offers the tab: %v, want %v", platformName, offered, want)
		}
	}
}
