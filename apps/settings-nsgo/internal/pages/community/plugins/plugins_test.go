package plugins_test

import (
	"context"
	"encoding/json"
	"regexp"
	"sync"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"msime/settings-nsgo/internal/caps"
	"msime/settings-nsgo/internal/hostenv"
	communityplugins "msime/settings-nsgo/internal/pages/community/plugins"
	"msime/settings-nsgo/internal/pages/plugins/pluginkit"
	"msime/settings-nsgo/internal/platform"
	"msime/settings-nsgo/internal/prefs"
	"msime/settings-nsgo/internal/rust"
	"msime/settings-nsgo/internal/rust/rusttest"
	"msime/settings-nsgo/internal/shell"
)

func TestMain(m *testing.M) { nsgotest.Main(m) }

const wait = 5 * time.Second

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
	sigID    = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
	scriptID = "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"
	fxID     = "cccccccc-cccc-4ccc-8ccc-cccccccccccc"
)

func listed() []communityplugins.Plugin {
	return []communityplugins.Plugin{
		{ID: sigID, Kind: pluginkit.KindCommandTable, PluginID: "sig", Name: "签名", Author: "小明", Version: "1.0", License: "CC0-1.0", Size: 2048, Downloads: 1200},
		{ID: fxID, Kind: pluginkit.KindEffect, PluginID: "fx", Name: "火花", Author: "小红", Version: "1.0"},
		{ID: scriptID, Kind: pluginkit.KindScript, PluginID: "spacer", Name: "中英空格", Author: "小刚", Version: "0.2",
			Permissions: []string{pluginkit.CapReadCommit, pluginkit.CapRewriteCommit, "teleport"}},
	}
}

type fixture struct {
	app *nsgotest.App
	dir string

	mu        sync.Mutex
	actions   []map[string]any
	requests  []map[string]any
	installed []pluginkit.Package
	local     []pluginkit.Package
	refuse    map[string]error
	opened    []pluginkit.Package
}

func (f *fixture) ops(op string) []map[string]any {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []map[string]any
	for _, a := range f.actions {
		if a["operation"] == op {
			out = append(out, a)
		}
	}
	return out
}

func start(t *testing.T, kinds []string, scripts bool) *fixture {
	t.Helper()
	dir := t.TempDir()
	f := &fixture{dir: dir, refuse: map[string]error{},
		local: []pluginkit.Package{{ID: "sig", Name: "签名", Kind: pluginkit.KindCommandTable}, {ID: "default", Name: "默认", Kind: pluginkit.KindSound, Builtin: true},
			{ID: "mine", Name: "我的短语", Kind: pluginkit.KindPhraseTable}}}
	c := rusttest.New(rusttest.Options{Platform: hostenv.PlatformMacOS})
	c.ServePreferences(dir, map[string]any{})
	c.Handle(rust.Method{Name: "community", Shape: "buf", Args: []rust.Arg{{Name: "request", Enc: rust.EncJSON}}, Ret: "envelope", Job: rust.JobAllowed, Store: true},
		func(params json.RawMessage) (any, error) {
			var req map[string]any
			_ = json.Unmarshal(params, &req)
			a, _ := req["action"].(map[string]any)
			f.mu.Lock()
			defer f.mu.Unlock()
			f.actions = append(f.actions, a)
			f.requests = append(f.requests, req)
			op, _ := a["operation"].(string)
			if err := f.refuse[op]; err != nil {
				delete(f.refuse, op)
				return nil, err
			}
			switch op {
			case "plugin_list":
				if a["offset"].(float64) > 0 {
					return map[string]any{"plugins": []communityplugins.Plugin{{ID: "dddddddd-dddd-4ddd-8ddd-dddddddddddd", Kind: pluginkit.KindSound, PluginID: "clack", Name: "咔嗒"}},
						"has_more": false, "skipped": 0}, nil
				}
				return map[string]any{"plugins": listed(), "has_more": true, "skipped": 1}, nil
			case "plugin_detail":
				for _, p := range listed() {
					if p.ID == a["id"] {
						return p, nil
					}
				}
				return nil, rusttest.Failf("community_not_found", nil)
			case "plugin_install":
				p := pluginkit.Package{ID: a["plugin_id"].(string), Name: "装好", Kind: a["kind"].(string)}
				f.installed = append(f.installed, p)
				return p, nil
			case "plugin_pack_preview":
				return communityplugins.PackPreview{SuggestedName: "我的短语", SuggestedDescription: "常用", Version: "1.0.0", License: "CC0-1.0", FileCount: 2, Size: 1024}, nil
			case "plugin_publish":
				return communityplugins.Plugin{ID: a["id"].(string), Kind: a["kind"].(string), PluginID: a["plugin_id"].(string), Name: a["name"].(string), Owned: true}, nil
			}
			return nil, nil
		})
	c.Handle(rust.Method{Name: pluginkit.Method, Shape: "buf", Args: []rust.Arg{{Name: "request", Enc: rust.EncJSON}}, Ret: "envelope"},
		func(json.RawMessage) (any, error) {
			f.mu.Lock()
			defer f.mu.Unlock()
			return pluginkit.Catalog{Packages: f.local}, nil
		})
	host := map[string]json.RawMessage{"script_plugins": json.RawMessage(`true`)}
	if !scripts {
		host = map[string]json.RawMessage{}
	}
	f.app = nsgotest.Start(t, func(cx *core.Scope) core.Node {
		client, err := rust.NewClient(context.Background(), c, rust.Options{Graph: cx, PollWait: 200 * time.Millisecond})
		if err != nil {
			t.Fatalf("NewClient: %v", err)
		}
		cx.Cleanup(func() { _ = client.Close() })
		st := prefs.Open(cx, client, dir)
		shell.Provide(cx, shell.Deps{Env: hostenv.Env{Platform: hostenv.PlatformMacOS}, Paths: hostenv.Paths{PreferencesDirectory: dir, AccountDirectory: dir + "/account"},
			Client: client, Prefs: st, Shell: noShell{}, Caps: caps.Caps{Platform: hostenv.PlatformMacOS, Host: host, Shell: noShell{}}})
		return communityplugins.Gallery(cx, communityplugins.Options{Kinds: kinds, OnInstalled: func(p pluginkit.Package) {
			f.mu.Lock()
			f.opened = append(f.opened, p)
			f.mu.Unlock()
		}})
	}, nsgotest.Environment(core.Environment{Locale: "zh-Hans", Idiom: core.IdiomDesktop}), nsgotest.Size(900, 3000))
	f.app.WaitFor("plugin-gallery", wait)
	f.app.WaitFor("plugin-"+sigID, wait)
	return f
}

func TestThePagesCountWhatTheGalleryLeavesOut(t *testing.T) {
	f := start(t, []string{pluginkit.KindCommandTable, pluginkit.KindSound}, false)
	f.app.WaitFor("plugin-"+sigID, wait)
	if len(f.app.Query("plugin-"+fxID)) != 0 || len(f.app.Query("plugin-"+scriptID)) != 0 {
		t.Fatal("kinds this page does not list are shown")
	}
	f.app.Press("load-more")
	f.app.WaitFor("text:咔嗒", wait)
	// One shown, one the host skipped, two this page left out: the next page starts at the fourth.
	if got := f.ops("plugin_list")[1]["offset"]; got != float64(4) {
		t.Errorf("the next page asks from %v", got)
	}
	f.app.Press("kind-" + pluginkit.KindCommandTable)
	f.app.WaitUntil(wait, func() bool { return len(f.ops("plugin_list")) == 3 })
	if a := f.ops("plugin_list")[2]; a["kind"] != pluginkit.KindCommandTable || a["offset"] != float64(0) {
		t.Errorf("filtering asks %v", a)
	}
}

func TestInstallingOverAnInstalledPackAsksFirst(t *testing.T) {
	f := start(t, nil, true)
	f.app.Press("plugin-" + sigID)
	f.app.WaitFor("plugin-detail", wait)
	f.app.WaitForGone("text:正在读取插件详情…", wait)
	f.app.Find("text:sig · 授权 CC0-1.0 · 0.0 MB")
	f.app.Press("install")
	f.app.WaitFor("replace-confirm", wait)
	if len(f.ops("plugin_install")) != 0 {
		t.Fatal("it installed over the local pack without asking")
	}
	f.app.Find("text:已安装同 id 的指令表“sig”，安装会整体替换它。")
	f.app.Press("replace-ok")
	f.app.WaitFor("installed", wait)
	a := f.ops("plugin_install")[0]
	if a["id"] != sigID || a["kind"] != pluginkit.KindCommandTable || a["plugin_id"] != "sig" {
		t.Errorf("install %v", a)
	}
	f.mu.Lock()
	state := f.requests[len(f.requests)-1]["state_root"]
	f.mu.Unlock()
	if state != f.dir {
		t.Errorf("install names state root %v", state)
	}
}

func TestAScriptPluginShowsItsCapabilitiesAndOpensItsGrant(t *testing.T) {
	f := start(t, nil, true)
	f.app.WaitFor("text:申请：读取输入的文字、修改输入的文字、teleport", wait)
	f.app.Press("plugin-" + scriptID)
	f.app.WaitFor("capabilities", wait)
	f.app.WaitForGone("text:正在读取插件详情…", wait)
	if got := f.app.Find("capability-" + pluginkit.CapRewriteCommit).Text; !regexp.MustCompile(`^注意：修改输入的文字 —— `).MatchString(got) {
		t.Errorf("the flagged capability reads %q", got)
	}
	f.app.Find("text:这个插件申请了这个版本的输入法还不认识的能力，安装会失败，请先更新输入法。")
	f.app.Press("install")
	f.app.WaitFor("text:已安装，但还不会运行：要在「我的插件 → 脚本插件（实验）」里启用并授权。", wait)
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.opened) != 1 || f.opened[0].Kind != pluginkit.KindScript || f.opened[0].ID != "spacer" {
		t.Errorf("after the install %v", f.opened)
	}
}

func TestPublishingSendsTheCheckedPackWithOneID(t *testing.T) {
	f := start(t, nil, false)
	f.app.Press("publish-open")
	f.app.WaitFor("publish-dialog", wait)
	f.app.WaitFor("publish-name", wait)
	// Built-in packs are not offered; the first of one's own is checked at once.
	if a := f.ops("plugin_pack_preview")[0]; a["kind"] != pluginkit.KindCommandTable || a["plugin_id"] != "sig" {
		t.Errorf("preview %v", a)
	}
	if f.app.Enabled("publish-submit") {
		t.Fatal("it publishes before the rights are agreed")
	}
	f.app.Press("publish-agree")
	f.mu.Lock()
	f.refuse["plugin_publish"] = rusttest.Failf("community_rate_limited", nil)
	f.mu.Unlock()
	f.app.Press("publish-submit")
	f.app.WaitFor("text:每小时最多发布 10 次，请稍后再试。", wait)
	f.app.Press("publish-submit")
	f.app.WaitFor("text:已发布到社区。", wait)
	all := f.ops("plugin_publish")
	if len(all) != 2 || all[0]["id"] != all[1]["id"] || all[1]["name"] != "我的短语" || all[1]["description"] != "常用" {
		t.Errorf("publications %v", all)
	}
}

func TestFailuresAreWorded(t *testing.T) {
	f := start(t, nil, false)
	f.app.Press("plugin-" + sigID)
	f.app.WaitFor("plugin-detail", wait)
	f.app.WaitForGone("text:正在读取插件详情…", wait)
	f.mu.Lock()
	f.local = nil
	f.refuse["plugin_install"] = rusttest.Failf("plugin_community_mismatch", nil)
	f.mu.Unlock()
	f.app.Press("install")
	f.app.WaitFor("text:下载的插件与作品信息不符，已停止安装。", wait)
}
