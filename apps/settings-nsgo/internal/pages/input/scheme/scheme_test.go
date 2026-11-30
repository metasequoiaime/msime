package scheme_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"msime/settings-nsgo/internal/caps"
	"msime/settings-nsgo/internal/hostenv"
	"msime/settings-nsgo/internal/pages/input/scheme"
	"msime/settings-nsgo/internal/platform"
	"msime/settings-nsgo/internal/prefs"
	"msime/settings-nsgo/internal/rust"
	"msime/settings-nsgo/internal/rust/rusttest"
	"msime/settings-nsgo/internal/shell"
)

func TestMain(m *testing.M) { nsgotest.Main(m) }

const dir = "/prefs"

const wait = 5 * time.Second

// noShell is a platform shell that can do nothing; the tab never needs one.
type noShell struct{}

func (noShell) Can(platform.Capability) bool                { return false }
func (noShell) OpenPanel(context.Context, string) error     { return platform.ErrUnavailable }
func (noShell) OpenLegacy(context.Context, string) error    { return platform.ErrUnavailable }
func (noShell) OpenURL(context.Context, string) error       { return platform.ErrUnavailable }
func (noShell) OpenDirectory(context.Context, string) error { return platform.ErrUnavailable }
func (noShell) CallNative(context.Context, string, any) (any, error) {
	return nil, platform.ErrUnavailable
}

// options configure one start of the tab.
type options struct {
	platform string
	doc      map[string]any
	host     map[string]any
	// hostOptions is the HostOptions document's path, "" for none.
	hostOptions string
	// setup registers the methods the test needs on the core before the client reads dispatch.describe.
	setup func(c *rusttest.Core)
	// transport, when set, is what the client calls instead of the core itself.
	transport func(c *rusttest.Core) rust.Transport
}

type fixture struct {
	app   *nsgotest.App
	core  *rusttest.Core
	prefs *rusttest.Preferences
	store *prefs.Store
}

func raw(v any) json.RawMessage {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return b
}

// start shows the scheme tab as the input page would on o.platform, over an in-memory core.
func start(t *testing.T, o options) *fixture {
	t.Helper()
	if o.platform == "" {
		o.platform = hostenv.PlatformMacOS
	}
	f := &fixture{core: rusttest.New(rusttest.Options{Platform: o.platform})}
	mobile := hostenv.IsMobile(o.platform)
	if mobile {
		f.prefs = f.core.ServePhonePreferences(dir, o.doc)
	} else {
		f.prefs = f.core.ServePreferences(dir, o.doc)
	}
	if o.setup != nil {
		o.setup(f.core)
	}
	host := map[string]json.RawMessage{}
	for k, v := range o.host {
		host[k] = raw(v)
	}
	idiom := core.IdiomDesktop
	if mobile {
		idiom = core.IdiomPhone
	}
	var tr rust.Transport = f.core
	if o.transport != nil {
		tr = o.transport(f.core)
	}
	f.app = nsgotest.Start(t, func(cx *core.Scope) core.Node {
		client, err := rust.NewClient(context.Background(), tr, rust.Options{Graph: cx, PollWait: 200 * time.Millisecond})
		if err != nil {
			t.Fatalf("NewClient: %v", err)
		}
		cx.Cleanup(func() { _ = client.Close() })
		f.store = prefs.Open(cx, client, dir)
		shell.Provide(cx, shell.Deps{
			Env:    hostenv.Env{Platform: o.platform, Mobile: mobile, HostOptions: o.hostOptions},
			Paths:  hostenv.Paths{PreferencesDirectory: dir, Resources: "/resources"},
			Client: client,
			Prefs:  f.store,
			Caps:   caps.Caps{Platform: o.platform, Mobile: mobile, Host: host, Shell: noShell{}},
			Shell:  noShell{},
		})
		return core.View{Style: core.Style{Padding: core.All(16), Gap: 12}, Children: []core.Node{
			prefs.StatusBanner(cx, f.store),
			scheme.New(cx),
		}}
	}, nsgotest.Environment(core.Environment{Locale: "zh-Hans", Idiom: idiom}), nsgotest.Size(900, 6000))
	f.app.WaitUntil(wait, func() bool { return f.store.State() == prefs.Ready })
	// Another process's write reaches the store through its watch, which the store asks for on a goroutine: a test's prefs.Write before it is in place is never heard.
	f.app.WaitUntil(5*time.Second, func() bool { return len(f.core.Watched()) == 1 })
	return f
}

// advanceUntil moves the app's clock while it waits, for work behind a timer such as the editor's validation delay.
func (f *fixture) advanceUntil(t *testing.T, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(wait)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("the condition did not hold after %v\n%s", wait, f.app.Dump())
		}
		f.app.Advance(50 * time.Millisecond)
		time.Sleep(time.Millisecond)
	}
}

func (f *fixture) choose(selectID, option string) {
	f.app.Press(selectID + "-select")
	f.app.Press("role:option " + option)
}

func (f *fixture) saves() []rusttest.Call { return f.core.CallsTo("settings.save_preferences") }

// savedPreferences decodes the n-th save's document.
func (f *fixture) savedPreferences(t *testing.T, n int) map[string]any {
	t.Helper()
	var req struct {
		Snapshot struct {
			Preferences map[string]any `json:"preferences"`
		} `json:"snapshot"`
	}
	saves := f.saves()
	if len(saves) <= n {
		t.Fatalf("%d saves, want more than %d", len(saves), n)
	}
	if err := json.Unmarshal(saves[n].Params, &req); err != nil {
		t.Fatal(err)
	}
	return req.Snapshot.Preferences
}

func macHost() map[string]any {
	return map[string]any{
		"input_schemes":         []string{"quanpin", "shuangpin", "wubi", "japanese", "korean", "cantonese", "zhuyin", "vietnamese", "tibetan", "stroke"},
		"shuangpin_keymap_hint": true, "shuangpin_preedit": true, "korean_romaja": true, "helpcode_trigger_key": true,
	}
}

// tableMethods registers the custom shuangpin checks: zh on b collides with the single-letter initial, and the built-in xiaohe table.
func tableMethods(c *rusttest.Core) {
	c.Handle(rust.Method{Name: "settings.validate_shuangpin_custom_profile", Shape: "multi", Args: []rust.Arg{{Name: "profile", Enc: rust.EncJSON}}},
		func(p json.RawMessage) (any, error) {
			var req struct {
				Profile map[string]map[string]string `json:"profile"`
			}
			if err := json.Unmarshal(p, &req); err != nil {
				return nil, err
			}
			if req.Profile["initials"]["zh"] == "b" {
				return map[string]any{"kind": "initial_key_taken", "part": "initials", "unit": "zh", "key": "b"}, nil
			}
			if req.Profile["finals"]["a"] == "" {
				return map[string]any{"kind": "missing_unit", "part": "finals", "unit": "a"}, nil
			}
			return nil, nil
		})
	c.Handle(rust.Method{Name: "settings.builtin_shuangpin_table", Shape: "multi", Args: []rust.Arg{{Name: "name", Enc: rust.EncText}}},
		func(p json.RawMessage) (any, error) {
			var req struct {
				Name string `json:"name"`
			}
			_ = json.Unmarshal(p, &req)
			if req.Name == "custom" {
				return nil, nil
			}
			return xiaohe(), nil
		})
}

func xiaohe() map[string]map[string]string {
	return map[string]map[string]string{
		"initials":      {"zh": "v", "ch": "i", "sh": "u"},
		"finals":        {"a": "a", "o": "o", "ang": "h"},
		"zero_initials": {"a": "aa", "ang": "ah"},
	}
}

func TestSwitchingTheShuangpinSchemeWritesThePreference(t *testing.T) {
	f := start(t, options{doc: map[string]any{"scheme": "shuangpin", "shuangpin_profile": "xiaohe", "candidate_page_size": 7}, host: macHost()})
	f.choose("shuangpin-profile", "自然码双拼")
	f.app.WaitUntil(wait, func() bool { return f.prefs.Get("shuangpin_profile") == "ziranma" })
	if len(f.saves()) != 1 || f.prefs.Revision() != 2 {
		t.Fatalf("%d saves, revision %d", len(f.saves()), f.prefs.Revision())
	}
	if got := f.prefs.Get("candidate_page_size"); got != json.Number("7") {
		t.Errorf("an untouched member became %#v", got)
	}
}

func TestShuangpinRowsFollowTheScheme(t *testing.T) {
	f := start(t, options{doc: map[string]any{"scheme": "quanpin"}, host: macHost(), setup: tableMethods})
	if f.app.Exists("shuangpin-profile") || f.app.Exists("keymap-hint") {
		t.Fatal("shuangpin rows show for quanpin")
	}
	f.choose("chinese-scheme", "双拼")
	f.app.WaitFor("shuangpin-profile", wait)
	f.app.Find("keymap-hint")
	f.app.Find("shuangpin-preedit")
	f.app.WaitUntil(wait, func() bool { return f.prefs.Get("scheme") == "shuangpin" })
	doc := f.savedPreferences(t, 0)
	if doc["scheme"] != "shuangpin" || doc["last_chinese_scheme"] != "shuangpin" || len(f.saves()) != 1 {
		t.Errorf("one save should carry scheme and last_chinese_scheme: %v, %d saves", doc, len(f.saves()))
	}
	f.choose("shuangpin-preedit", "拼音分词")
	f.app.WaitUntil(wait, func() bool { return f.prefs.Get("shuangpin_preedit_uses_raw") == false })
	if f.prefs.Get("shuangpin_preedit_separated") != false {
		t.Errorf("separated = %v", f.prefs.Get("shuangpin_preedit_separated"))
	}
}

func TestInputLanguageRemembersTheChineseSchemeAndSaysWhatIsMissing(t *testing.T) {
	host := macHost()
	host["input_schemes"] = []string{"quanpin", "shuangpin", "wubi", "japanese"}
	f := start(t, options{doc: map[string]any{"scheme": "shuangpin"}, host: host})
	f.app.Find("input-language >> text:此平台暂不支持韩文、越南文、藏文")
	f.app.Find("chinese-scheme >> text:此平台暂不支持粤拼、注音、笔画")
	f.choose("input-language", "日文")
	f.app.WaitUntil(wait, func() bool { return f.prefs.Get("scheme") == "japanese" })
	if f.prefs.Get("last_chinese_scheme") != "shuangpin" {
		t.Fatalf("last_chinese_scheme = %v", f.prefs.Get("last_chinese_scheme"))
	}
	f.app.WaitFor("japanese-scheme", wait)
	f.app.Find("japanese-scheme >> text:罗马音")
	f.app.Find("label:日语方案的说明")
	f.choose("input-language", "中文")
	f.app.WaitUntil(wait, func() bool { return f.prefs.Get("scheme") == "shuangpin" })
}

// packCore serves input.resource_packs with wubi and japanese missing, and an install that reports progress until the test lets it finish or cancels it.
type packCore struct {
	mu        sync.Mutex
	installed map[string]bool
	release   chan struct{} // lets a download report its done phase
	finish    chan struct{} // then lets it return
	requests  []map[string]any
}

func (p *packCore) setup(c *rusttest.Core) {
	p.installed = map[string]bool{}
	p.release = make(chan struct{})
	p.finish = make(chan struct{})
	c.Handle(rust.Method{Name: "input.resource_packs", Shape: "multi", Args: []rust.Arg{{Name: "state_root", Enc: rust.EncText},
		{Name: "edition", Enc: rust.EncOptText}, {Name: "host_options_path", Enc: rust.EncOptText}}},
		func(json.RawMessage) (any, error) {
			p.mu.Lock()
			defer p.mu.Unlock()
			state := func(id string) string {
				if p.installed[id] {
					return "installed"
				}
				return "missing"
			}
			return []map[string]any{
				{"id": "japanese", "state": state("japanese"), "size": 64_000_000, "schemes": []string{"japanese"}},
				{"id": "wubi", "state": state("wubi"), "size": 12_000_000, "schemes": []string{"wubi"}},
			}, nil
		})
	c.HandleJob(rust.Method{Name: "resource_pack_install", Shape: "buf", Args: []rust.Arg{{Name: "request", Enc: rust.EncJSON}}, Job: rust.JobRequired,
		Cancel: raw("resource_pack_cancel")},
		func(job *rusttest.Job, params json.RawMessage) (any, error) {
			var req map[string]any
			_ = json.Unmarshal(params, &req)
			p.mu.Lock()
			p.requests = append(p.requests, req)
			p.mu.Unlock()
			id, _ := req["pack"].(string)
			job.Progress(map[string]any{"phase": "download", "done": 50, "total": 100})
			select {
			case <-job.Cancelled():
				return nil, rusttest.Failf("local_model_cancelled", nil)
			case <-p.release:
			}
			job.Progress(map[string]any{"phase": "done", "done": 100, "total": 100})
			<-p.finish
			p.mu.Lock()
			p.installed[id] = true
			p.mu.Unlock()
			return map[string]any{"path": dir + "/resource-packs/" + id}, nil
		})
	c.Handle(rust.Method{Name: "resource_pack_remove", Shape: "buf", Args: []rust.Arg{{Name: "request", Enc: rust.EncJSON}}},
		func(params json.RawMessage) (any, error) {
			var req map[string]string
			_ = json.Unmarshal(params, &req)
			p.mu.Lock()
			defer p.mu.Unlock()
			delete(p.installed, req["pack"])
			return map[string]bool{"removed": true}, nil
		})
}

func (p *packCore) lastRequest() map[string]any {
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(p.requests) == 0 {
		return nil
	}
	return p.requests[len(p.requests)-1]
}

func TestChoosingWubiDownloadsItsTableToTheEndAndRemovingAsksFirst(t *testing.T) {
	packs := &packCore{}
	f := start(t, options{doc: map[string]any{"scheme": "quanpin", "update_channel": "beta", "voice_input": map[string]any{"asr_model_mirror": "https://mirror.example/"}},
		host: macHost(), setup: packs.setup})
	f.choose("chinese-scheme", "五笔")
	f.app.WaitFor("scheme-pack-progress", wait)
	f.app.WaitFor("scheme-pack >> text:50%", wait)
	req := packs.lastRequest()
	if req["state_root"] != dir || req["pack"] != "wubi" || req["channel"] != "beta" {
		t.Fatalf("install request %v", req)
	}
	if src, _ := req["sources"].([]any); len(src) != 1 || src[0] != "https://mirror.example/" {
		t.Errorf("sources %v, want the saved mirror", req["sources"])
	}
	close(packs.release)
	close(packs.finish)
	f.app.WaitFor("scheme-pack >> text:已安装", wait)
	if f.app.Exists("scheme-pack-progress") {
		t.Error("the progress bar stays after the download")
	}
	f.app.Press("scheme-pack-remove")
	alerts := f.app.Alerts()
	if len(alerts) != 1 || alerts[0].Title != "删除五笔码表" {
		t.Fatalf("alerts %v", alerts)
	}
	f.app.Answer(1)
	f.app.WaitFor("scheme-pack-install", wait)
	if n := len(f.core.CallsTo("resource_pack_remove")); n != 1 {
		t.Errorf("%d removals", n)
	}
}

func TestADownloadReportsFullProgressBeforeItEnds(t *testing.T) {
	packs := &packCore{}
	f := start(t, options{doc: map[string]any{"scheme": "japanese"}, host: macHost(), setup: packs.setup})
	// The pack list is read after the page opens.
	f.app.WaitFor("scheme-pack-install", wait)
	f.app.Press("scheme-pack-install")
	f.app.WaitFor("scheme-pack >> text:50%", wait)
	f.app.Find("scheme-pack >> text:下载中")
	close(packs.release)
	f.app.WaitFor("scheme-pack >> text:100%", wait)
	f.app.Find("scheme-pack >> text:完成")
	close(packs.finish)
	f.app.WaitFor("scheme-pack >> text:已安装", wait)
	f.app.WaitForGone("scheme-pack-progress", wait)
}

func TestCancellingADownloadStopsItWithoutAnError(t *testing.T) {
	packs := &packCore{}
	f := start(t, options{doc: map[string]any{"scheme": "japanese"}, host: macHost(), setup: packs.setup})
	// The pack list is read after the page opens.
	f.app.WaitFor("scheme-pack-install", wait)
	f.app.Press("scheme-pack-install")
	f.app.WaitFor("scheme-pack-cancel", wait)
	f.app.Press("scheme-pack-cancel")
	f.app.WaitFor("scheme-pack-install", wait)
	if n := len(f.core.CallsTo("job.cancel")); n != 1 {
		t.Fatalf("%d job.cancel calls", n)
	}
	if f.app.Exists("scheme-pack-problem") {
		t.Errorf("a cancelled download shows a failure: %v", f.app.Texts())
	}
}

// startGate holds job.start until hold is closed, so a press lands before the job is known.
type startGate struct {
	*rusttest.Core
	hold chan struct{}
}

func (g startGate) Call(ctx context.Context, method string, params []byte) ([]byte, error) {
	if method == "job.start" {
		<-g.hold
	}
	return g.Core.Call(ctx, method, params)
}

// 取消 shows as soon as 下载 is pressed, before job.start answers; a press then still cancels the download once it is known.
func TestCancellingBeforeTheDownloadStartedStillStopsIt(t *testing.T) {
	packs := &packCore{}
	hold := make(chan struct{})
	release := sync.OnceFunc(func() { close(hold) })
	f := start(t, options{doc: map[string]any{"scheme": "japanese"}, host: macHost(), setup: packs.setup,
		transport: func(c *rusttest.Core) rust.Transport { return startGate{Core: c, hold: hold} }})
	t.Cleanup(release)
	f.app.WaitFor("scheme-pack-install", wait)
	f.app.Press("scheme-pack-install")
	f.app.Press("scheme-pack-cancel")
	release()
	f.app.WaitFor("scheme-pack-install", wait)
	if n := len(f.core.CallsTo("job.cancel")); n != 1 {
		t.Fatalf("%d job.cancel calls", n)
	}
	if f.app.Exists("scheme-pack-problem") {
		t.Errorf("a cancelled download shows a failure: %v", f.app.Texts())
	}
}

func TestAFailedDownloadOffersTheMirror(t *testing.T) {
	f := start(t, options{doc: map[string]any{"scheme": "japanese"}, host: macHost(), setup: func(c *rusttest.Core) {
		(&packCore{}).setup(c)
		c.HandleJob(rust.Method{Name: "resource_pack_install", Shape: "buf", Args: []rust.Arg{{Name: "request", Enc: rust.EncJSON}}, Job: rust.JobRequired},
			func(*rusttest.Job, json.RawMessage) (any, error) {
				return nil, rusttest.Failf("local_model_network", nil)
			})
	}})
	// The pack list is read after the page opens.
	f.app.WaitFor("scheme-pack-install", wait)
	f.app.Press("scheme-pack-install")
	f.app.WaitFor("scheme-pack >> text:下载失败：无法连接下载服务器", wait)
	f.app.Find("scheme-pack-mirror")
	f.app.Type("scheme-pack-mirror-input", "http://plain")
	f.app.Submit("scheme-pack-mirror-input")
	f.app.Find("scheme-pack-mirror-problem")
	f.app.Clear("scheme-pack-mirror-input")
	f.app.Type("scheme-pack-mirror-input", "https://mirror.example/")
	f.app.Submit("scheme-pack-mirror-input")
	f.app.WaitUntil(wait, func() bool { return f.prefs.Get("voice_input.asr_model_mirror") == "https://mirror.example/" })
}

func TestCustomKeyConflictsShowInTheOffendingCell(t *testing.T) {
	f := start(t, options{doc: map[string]any{"scheme": "shuangpin", "shuangpin_profile": "xiaohe", "shuangpin_custom_profile": map[string]any{
		"initials": map[string]any{"zh": "v", "ch": "i", "sh": "u"}, "finals": map[string]any{"a": "a"}, "zero_initials": map[string]any{}}},
		host: macHost(), setup: tableMethods})
	f.choose("shuangpin-profile", "自定义双拼")
	f.app.WaitFor("shuangpin-editor", wait)
	if f.prefs.Get("shuangpin_profile") != "xiaohe" {
		t.Fatal("choosing the custom scheme switched before a table was saved")
	}
	f.advanceUntil(t, func() bool { return f.app.Exists("editor-save >> text:这张表可以用。") })
	f.app.Clear("key-initials-zh")
	f.app.Type("key-initials-zh", "b")
	f.advanceUntil(t, func() bool { return f.app.Exists("editor-problem") })
	if !f.app.Exists("editor-problem >> text:声母「zh」不能放在 b 键上") {
		t.Fatalf("problem text: %v", f.app.Texts())
	}
	if !f.app.Find("key-initials-zh").Props.Invalid {
		t.Error("the offending cell is not marked invalid")
	}
	if f.app.Find("key-initials-ch").Props.Invalid {
		t.Error("another cell is marked invalid")
	}
	if f.app.Enabled("editor-save-button") {
		t.Error("an unusable table can be saved")
	}
	f.app.Clear("key-initials-zh")
	f.app.Type("key-initials-zh", "v")
	f.advanceUntil(t, func() bool { return !f.app.Exists("editor-problem") && f.app.Enabled("editor-save-button") })
	if f.app.Find("key-initials-zh").Props.Invalid {
		t.Error("the fixed cell stays invalid")
	}
}

func TestRestoringTheBuiltinTableEqualsTheHostsTable(t *testing.T) {
	f := start(t, options{doc: map[string]any{"scheme": "shuangpin", "shuangpin_profile": "custom",
		"shuangpin_custom_profile": map[string]any{"initials": map[string]any{"zh": "q"}, "finals": map[string]any{"a": "z"}}},
		host: macHost(), setup: tableMethods})
	f.app.Press("custom-edit-button")
	f.app.WaitFor("shuangpin-editor", wait)
	f.app.Press("editor-fill")
	alerts := f.app.Alerts()
	if len(alerts) != 1 || alerts[0].Title != "换成内置方案" {
		t.Fatalf("filling over a draft asks first: %v", alerts)
	}
	f.app.Answer(1)
	f.app.WaitFor("editor-notice >> text:已填入小鹤双拼的键位", wait)
	want := xiaohe()
	for part, units := range want {
		for unit, key := range units {
			if got := f.app.Find("key-" + part + "-" + unit).Text; got != key {
				t.Errorf("%s %s = %q, want %q", part, unit, got, key)
			}
		}
	}
	f.advanceUntil(t, func() bool { return f.app.Enabled("editor-save-button") })
	f.app.Press("editor-save-button")
	f.app.WaitUntil(wait, func() bool { return len(f.saves()) == 1 && !f.store.Dirty() })
	got, _ := json.Marshal(f.prefs.Get("shuangpin_custom_profile"))
	wantJSON, _ := json.Marshal(want)
	if string(got) != string(wantJSON) {
		t.Errorf("saved table %s, want the host's %s", got, wantJSON)
	}
	if f.prefs.Get("shuangpin_profile") != "custom" {
		t.Errorf("profile %v", f.prefs.Get("shuangpin_profile"))
	}
}

func TestImportingAndExportingATable(t *testing.T) {
	f := start(t, options{doc: map[string]any{"scheme": "shuangpin", "shuangpin_profile": "xiaohe"}, host: macHost(), setup: tableMethods})
	tmp := t.TempDir()
	bad := filepath.Join(tmp, "bad.json")
	good := filepath.Join(tmp, "good.json")
	if err := os.WriteFile(bad, []byte(`{"initials":{"zh":"v"},"tones":{}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(good, []byte(`{"initials":{"zh":"V","ch":"i","sh":"u"},"finals":{"a":"a"},"zero_initials":{"a":"aa"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	f.choose("shuangpin-profile", "自定义双拼")
	f.app.WaitFor("shuangpin-editor", wait)
	pick := bad
	f.app.PickFiles = func(core.FilesRequest) []core.File {
		info, _ := os.Stat(pick)
		return []core.File{{Name: filepath.Base(pick), Path: pick, Size: info.Size()}}
	}
	f.app.Press("editor-import")
	f.advanceUntil(t, func() bool {
		return f.app.Exists("editor-failure >> text:没有导入：文件里有不认识的部分「tones」")
	})
	pick = good
	f.app.Press("editor-import")
	f.advanceUntil(t, func() bool { return f.app.Exists("editor-notice >> text:已导入 good.json，保存后生效。") })
	if got := f.app.Find("key-initials-zh").Text; got != "v" {
		t.Errorf("imported zh = %q, want the lower-cased v", got)
	}
	out := filepath.Join(tmp, "export.json")
	f.app.SaveFile = func(r core.SaveRequest) string {
		if r.Name != "msime-shuangpin-custom.json" {
			t.Errorf("suggested name %q", r.Name)
		}
		return out
	}
	f.advanceUntil(t, func() bool { return f.app.Enabled("editor-export") })
	f.app.Press("editor-export")
	f.app.WaitFor("editor-notice >> text:已导出到", wait)
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	var exported map[string]map[string]string
	if err := json.Unmarshal(data, &exported); err != nil || exported["initials"]["zh"] != "v" || exported["zero_initials"]["a"] != "aa" {
		t.Errorf("exported %s", data)
	}
	f.app.Press("editor-back")
	alerts := f.app.Alerts()
	if len(alerts) != 1 || alerts[0].Title != "放弃改动" {
		t.Fatalf("leaving an unsaved table asks first: %v", alerts)
	}
	f.app.Answer(1)
	f.app.WaitFor("shuangpin-profile", wait)
	if len(f.saves()) != 0 {
		t.Error("leaving saved the draft")
	}
}

func TestWubiOptionsAndTheirFactoryValues(t *testing.T) {
	host := macHost()
	host["edition"] = map[string]any{"id": "wubi", "display_name": "水杉五笔", "input_schemes": []string{"wubi", "japanese"},
		"default_scheme": "wubi", "temporary_japanese": false, "neural_keyboard": false, "offline_glosses": false, "handwriting": true,
		"wubi_mixed_pinyin_default": true}
	f := start(t, options{doc: map[string]any{"scheme": "wubi"}, host: host})
	if !f.app.Find("wubi-mixed-switch").Props.Checked {
		t.Error("the mixed pinyin switch ignores the edition's default")
	}
	if f.app.Exists("chinese-scheme") {
		t.Error("an edition with one Chinese scheme lists a Chinese scheme select")
	}
	f.app.Press("wubi-quick-switch")
	f.app.WaitFor("wubi-second", wait)
	f.app.Clear("wubi-second-input")
	f.app.Type("wubi-second-input", "'")
	f.app.Find("wubi-keys-problem")
	f.app.Clear("wubi-third-input")
	f.app.Type("wubi-third-input", ";")
	f.app.WaitForGone("wubi-keys-problem", wait)
	f.app.Press("wubi-keys-save")
	f.app.WaitUntil(wait, func() bool {
		m, _ := f.prefs.Get("wubi_candidate_selection").(map[string]any)
		return m["second_key"] == "'" && m["third_key"] == ";" && m["enabled"] == true
	})
}

func TestWubiLookupSendsTheHostOptionsAndListsTheCodes(t *testing.T) {
	hostOptions := filepath.Join(t.TempDir(), "runtime-options.json")
	if err := os.WriteFile(hostOptions, []byte(`{"api_version":1,"resources":"/r"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	f := start(t, options{doc: map[string]any{"scheme": "wubi", "wubi_profile": "wubi98"}, host: macHost(), hostOptions: hostOptions,
		setup: func(c *rusttest.Core) {
			c.HandleJob(rust.Method{Name: "settings_dictionary", Shape: "buf", Args: []rust.Arg{{Name: "request", Enc: rust.EncJSON}}},
				func(_ *rusttest.Job, p json.RawMessage) (any, error) {
					var req struct {
						Options map[string]any `json:"options"`
						Action  map[string]any `json:"action"`
					}
					_ = json.Unmarshal(p, &req)
					if req.Options["resources"] != "/r" || req.Action["operation"] != "wubi_codes" || req.Action["text"] != "水杉" {
						return nil, rusttest.Failf("unexpected request", nil)
					}
					return map[string]any{
						"phrase":     map[string]any{"text": "水杉", "wubi86": []string{"iisf"}, "wubi98": []string{"iisf"}, "wubixsj": []string{}},
						"characters": []any{map[string]any{"text": "水", "wubi86": []string{"ii"}, "wubi98": []string{"ii"}, "wubixsj": []string{"ii"}}},
						"truncated":  false,
					}, nil
				})
		}})
	f.app.Type("wubi-lookup-input", "水杉")
	f.app.Press("wubi-lookup-button")
	f.app.WaitFor("wubi-lookup-results", wait)
	f.app.Find("wubi-lookup-header >> text:98 五笔（当前）")
	if n := len(f.app.Query("wubi-lookup-row-0 >> text:iisf")); n != 2 {
		t.Errorf("the phrase shows %d iisf codes, want 86 and 98", n)
	}
	f.app.Find("wubi-lookup-row-0 >> text:—")
	f.app.Find("wubi-lookup-row-1 >> text:水")
}

func TestHelpcodeFollowsTheSchemeAndPicksAPlugin(t *testing.T) {
	f := start(t, options{doc: map[string]any{"scheme": "shuangpin"}, host: macHost(), setup: func(c *rusttest.Core) {
		c.Handle(rust.Method{Name: "helpcode_schemas", Shape: "multi", Args: []rust.Arg{{Name: "resources", Enc: rust.EncText}, {Name: "state_root", Enc: rust.EncOptText}}},
			func(json.RawMessage) (any, error) {
				return []any{map[string]any{"schema": "custom/mine", "file_stem": "mine", "name": "我的", "name_en": "Mine"}}, nil
			})
		c.Handle(rust.Method{Name: "plugins", Shape: "buf", Args: []rust.Arg{{Name: "request", Enc: rust.EncJSON}}},
			func(json.RawMessage) (any, error) {
				return map[string]any{"packages": []any{
					map[string]any{"id": "hc", "name": "码表", "kind": "helpcode"},
					map[string]any{"id": "snd", "name": "声音", "kind": "sound"},
				}, "issues": []any{}}, nil
			})
	}})
	f.app.Find("shuangpin_helpcode-enabled")
	f.app.Find("mode-manual_tab")
	if f.app.Exists("quanpin_helpcode-enabled") {
		t.Fatal("the other family is not folded under 更多选项")
	}
	f.app.Press("shuangpin_helpcode-schema-select")
	f.app.Find("role:option 我的 (Mine)")
	if f.app.Exists("role:option 声音（插件）") {
		t.Error("a sound pack is offered as a helpcode table")
	}
	f.app.Press("role:option 码表（插件）")
	f.app.WaitUntil(wait, func() bool { return f.prefs.Get("plugins.helpcode_pack_shuangpin") == "hc" })
	f.app.Press("shuangpin_helpcode-schema-select")
	f.app.Press("role:option 小鹤")
	f.app.WaitUntil(wait, func() bool { return f.prefs.Get("plugins.helpcode_pack_shuangpin") == "" })
	hc, _ := f.prefs.Get("shuangpin_helpcode").(map[string]any)
	if hc["schema"] != "xiaohe" || hc["enabled"] != true {
		t.Errorf("shuangpin_helpcode %v", hc)
	}
	if n := len(f.saves()); n != 2 {
		t.Errorf("%d saves, want the plugin and then the schema with the plugin cleared in one", n)
	}
	f.app.Press("mode-direct-switch")
	f.app.WaitUntil(wait, func() bool {
		hc, _ := f.prefs.Get("shuangpin_helpcode").(map[string]any)
		modes, _ := hc["modes"].(map[string]any)
		return modes["direct"] == false && modes["trigger_semicolon"] == true
	})
	// With both direct modes off the end-of-syllable triggers count again.
	if !f.app.Enabled("mode-trigger_backtick-switch") {
		t.Error("the end triggers stay disabled with both direct modes off")
	}
}

func TestMacOSMenuEntriesNameWhatIsMissing(t *testing.T) {
	const id = "app.msime.inputmethod.MetasequoiaIME"
	f := start(t, options{doc: map[string]any{"scheme": "cantonese"}, host: macHost(), setup: func(c *rusttest.Core) {
		c.Handle(rust.Method{Name: "macos.enabled_input_modes", Shape: "void"}, func(json.RawMessage) (any, error) {
			return []string{id + ".Hans", id + ".Shuangpin", id + ".Wubi", id + ".Japanese", id + ".Korean", id + ".Roman"}, nil
		})
	}})
	f.app.WaitFor("menu-entries >> text:菜单栏里还没有「水杉粤语」，到「粤语」下添加后才能从菜单栏切过去。", wait)
	f.app.Press("menu-entries-list >> role:button")
	f.app.Find("menu-language-languageTraditional >> text:水杉注音")
	f.app.Find("menu-language-languageSimplified >> text:水杉笔画")
}

func TestPhonesListTouchKeyboardsAndKeepOneShown(t *testing.T) {
	f := start(t, options{platform: hostenv.PlatformAndroid, doc: map[string]any{"scheme": "quanpin",
		"touch_keyboard_schemes": map[string]any{"enabled": []string{"quanpin", "xiaohe"}, "selected": "quanpin"}},
		host: map[string]any{"input_schemes": []string{"quanpin", "shuangpin", "wubi", "japanese", "korean"}, "helpcode_shift_entry": true},
		setup: func(c *rusttest.Core) {
			c.Handle(rust.Method{Name: "nine_key_shuangpin_layout", Shape: "buf", Args: []rust.Arg{{Name: "request", Enc: rust.EncJSON}}},
				func(json.RawMessage) (any, error) {
					return map[string]any{"effective": "migala3", "table": map[string]any{}, "problem": nil}, nil
				})
		}})
	if f.app.Exists("input-language") || f.app.Exists("chinese-scheme") {
		t.Fatal("desktop scheme rows show on a phone")
	}
	f.app.Find("touch-quanpin >> text:当前")
	f.app.Press("touch-select-xiaohe")
	f.app.WaitUntil(wait, func() bool { return f.prefs.Get("scheme") == "shuangpin" })
	if f.prefs.Get("shuangpin_profile") != "xiaohe" || f.prefs.Get("touch_keyboard_layout") != "twenty_six_key" || len(f.saves()) != 0 {
		t.Errorf("selecting xiaohe: profile %v layout %v", f.prefs.Get("shuangpin_profile"), f.prefs.Get("touch_keyboard_layout"))
	}
	if n := len(f.core.CallsTo("save_preferences")); n != 1 {
		t.Errorf("%d phone saves, want one patch", n)
	}
	f.app.Press("touch-show-nine_key_shuangpin")
	f.app.WaitUntil(wait, func() bool {
		m, _ := f.prefs.Get("touch_keyboard_schemes").(map[string]any)
		l, _ := m["enabled"].([]any)
		return len(l) == 3
	})
	f.app.Press("touch-select-nine_key_shuangpin")
	f.app.WaitFor("nine-key-group", wait)
	f.app.Press("touch-show-xiaohe")
	f.app.Press("touch-show-quanpin")
	f.app.WaitUntil(wait, func() bool {
		m, _ := f.prefs.Get("touch_keyboard_schemes").(map[string]any)
		l, _ := m["enabled"].([]any)
		return len(l) == 1
	})
	if f.app.Enabled("touch-show-nine_key_shuangpin") {
		t.Error("the last shown keyboard can be hidden")
	}
	f.app.Find("helpcode-group")
	f.app.Find("quanpin_helpcode-enabled")
	f.app.Find("shuangpin_helpcode-show >> text:在候选栏中显示双拼辅助码")
}

// allMethods registers every method the tab uses, described as the real dispatcher describes it.
func allMethods(c *rusttest.Core) {
	tableMethods(c)
	(&packCore{}).setup(c)
	request := []rust.Arg{{Name: "request", Enc: rust.EncJSON}}
	none := func(json.RawMessage) (any, error) { return nil, nil }
	c.HandleJob(rust.Method{Name: "resource_pack_check_grammar_updates", Shape: "buf", Args: request},
		func(*rusttest.Job, json.RawMessage) (any, error) { return []any{}, nil })
	c.Handle(rust.Method{Name: "nine_key_shuangpin_layout", Shape: "buf", Args: request}, none)
	c.Handle(rust.Method{Name: "helpcode_schemas", Shape: "multi", Args: []rust.Arg{{Name: "resources", Enc: rust.EncText}, {Name: "state_root", Enc: rust.EncOptText}}},
		func(json.RawMessage) (any, error) { return []any{}, nil })
	c.Handle(rust.Method{Name: "plugins", Shape: "buf", Args: request}, func(json.RawMessage) (any, error) { return map[string]any{"packages": []any{}}, nil })
	c.HandleJob(rust.Method{Name: "settings_dictionary", Shape: "buf", Args: request}, func(*rusttest.Job, json.RawMessage) (any, error) { return nil, nil })
	c.Handle(rust.Method{Name: "macos.enabled_input_modes", Shape: "void"}, func(json.RawMessage) (any, error) { return nil, nil })
	c.Handle(rust.Method{Name: "macos.shuangpin_keymap_legacy", Shape: "void"}, func(json.RawMessage) (any, error) { return true, nil })
}

func TestPageMethodsMatchTheirDescription(t *testing.T) {
	f := start(t, options{host: macHost(), setup: allMethods})
	raw, err := f.core.Call(context.Background(), "dispatch.describe", nil)
	if err != nil {
		t.Fatal(err)
	}
	var env struct {
		Value rust.Describe `json:"value"`
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		t.Fatal(err)
	}
	if err := rust.CheckMethods(env.Value, scheme.MethodSpecs(hostenv.PlatformMacOS)...); err != nil {
		t.Fatal(err)
	}
}

func TestTheLegacyKeymapSwitchShowsUntilTheSharedPreferenceExists(t *testing.T) {
	f := start(t, options{doc: map[string]any{"scheme": "shuangpin"}, host: macHost(), setup: allMethods})
	f.app.WaitUntil(wait, func() bool { return f.app.Find("keymap-hint-switch").Props.Checked })
	f.prefs.Write("shuangpin_keymap_hint", false)
	f.app.WaitUntil(wait, func() bool { return !f.app.Find("keymap-hint-switch").Props.Checked })
}

func TestTheGrammarCheckRunsAsAJobWithTheSavedChannel(t *testing.T) {
	c := rusttest.New(rusttest.Options{Platform: hostenv.PlatformMacOS})
	c.ServePreferences(dir, map[string]any{"update_channel": "nightly"})
	allMethods(c)
	var got json.RawMessage
	c.HandleJob(rust.Method{Name: "resource_pack_check_grammar_updates", Shape: "buf", Args: []rust.Arg{{Name: "request", Enc: rust.EncJSON}}},
		func(_ *rusttest.Job, p json.RawMessage) (any, error) {
			got = append(json.RawMessage(nil), p...)
			return []any{map[string]any{"pack": "grammar-model-wanxiang", "source_commit": "abc", "size": 10}}, nil
		})
	var store *prefs.Store
	var packs *scheme.Packs
	var updates []scheme.GrammarUpdate
	var checkErr error
	answered := false
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		client, err := rust.NewClient(context.Background(), c, rust.Options{Graph: cx, PollWait: 200 * time.Millisecond})
		if err != nil {
			t.Fatal(err)
		}
		cx.Cleanup(func() { _ = client.Close() })
		store = prefs.Open(cx, client, dir)
		packs = scheme.NewPacks(cx, client, store, dir, "", "")
		return core.View{}
	})
	app.WaitUntil(wait, func() bool { return store.State() == prefs.Ready })
	packs.CheckGrammarUpdates(func(u []scheme.GrammarUpdate, err error) { updates, checkErr, answered = u, err, true })
	app.WaitUntil(wait, func() bool { return answered })
	if checkErr != nil || len(updates) != 1 || updates[0].Pack != "grammar-model-wanxiang" {
		t.Fatalf("updates %v, %v", updates, checkErr)
	}
	var req map[string]string
	if json.Unmarshal(got, &req) != nil || req["state_root"] != dir || req["channel"] != "nightly" {
		t.Errorf("request %s", got)
	}
	if len(c.CallsTo("job.start")) != 1 {
		t.Error("the check did not run as a job")
	}
}
