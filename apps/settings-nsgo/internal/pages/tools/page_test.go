package tools_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"sort"
	"sync"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"msime/settings-nsgo/internal/caps"
	"msime/settings-nsgo/internal/hostenv"
	"msime/settings-nsgo/internal/pages/tools"
	"msime/settings-nsgo/internal/platform"
	"msime/settings-nsgo/internal/prefs"
	"msime/settings-nsgo/internal/rust"
	"msime/settings-nsgo/internal/rust/rusttest"
	"msime/settings-nsgo/internal/shell"
)

func TestMain(m *testing.M) { nsgotest.Main(m) }

const (
	dir       = "/prefs"
	account   = "/account"
	phoneRoot = "/group"
)

// recorder is a platform shell that answers native.* calls with native and records them.
type recorder struct {
	can    map[platform.Capability]bool
	mu     sync.Mutex
	calls  []string
	native func(string) (any, error)
}

func (r *recorder) Can(c platform.Capability) bool           { return r.can[c] }
func (r *recorder) OpenPanel(context.Context, string) error  { return nil }
func (r *recorder) OpenLegacy(context.Context, string) error { return platform.ErrUnavailable }
func (r *recorder) OpenURL(context.Context, string) error    { return platform.ErrUnavailable }
func (r *recorder) OpenDirectory(context.Context, string) error {
	return platform.ErrUnavailable
}
func (r *recorder) CallNative(_ context.Context, name string, _ any) (any, error) {
	r.mu.Lock()
	r.calls = append(r.calls, name)
	answer := r.native
	r.mu.Unlock()
	if answer != nil {
		return answer(name)
	}
	return nil, nil
}

func (r *recorder) nativeCalls() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]string(nil), r.calls...)
}

// fixture runs the page over an in-memory core that keeps a clipboard history and a cloud clipboard as the real exports do.
type fixture struct {
	app   *nsgotest.App
	core  *rusttest.Core
	prefs *rusttest.Preferences
	store *prefs.Store
	shell *recorder

	mu      sync.Mutex
	entries []tools.Entry
	// cloudErr fails the cloud list; e2e is its end-to-end status.
	cloudErr error
	e2e      string
	added    []string
	// probeErr fails the next 测试连接.
	probeErr error
}

type options struct {
	platform string
	mobile   bool
	doc      map[string]any
	entries  int
	can      []platform.Capability
	native   func(string) (any, error)
	e2e      string
	cloudErr error
}

func (f *fixture) list() []tools.Entry {
	out := append([]tools.Entry(nil), f.entries...)
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Pinned != out[j].Pinned {
			return out[i].Pinned
		}
		return out[i].TimestampMs > out[j].TimestampMs
	})
	return out
}

func (f *fixture) history(raw json.RawMessage, mobile bool) (any, error) {
	var req struct {
		Directory   string `json:"directory"`
		Preferences string `json:"preferences_directory"`
		Action      struct {
			Operation string `json:"operation"`
			Text      string `json:"text"`
			Pinned    bool   `json:"pinned"`
		} `json:"action"`
	}
	if err := json.Unmarshal(raw, &req); err != nil {
		return nil, rusttest.Failf("clipboard_history_invalid", nil)
	}
	if (!mobile && req.Directory != dir) || (mobile && (req.Directory != phoneRoot || req.Preferences != dir)) {
		return nil, rusttest.Failf("clipboard_history_invalid", nil)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	switch req.Action.Operation {
	case "clear":
		f.entries = nil
	case "clear_if_disabled":
		if f.prefs.Get("clipboard_history") == false {
			f.entries = nil
		}
	case "remove":
		for i, e := range f.entries {
			if e.Text == req.Action.Text {
				f.entries = append(f.entries[:i], f.entries[i+1:]...)
				break
			}
		}
	case "set_pinned":
		for i := range f.entries {
			if f.entries[i].Text == req.Action.Text {
				f.entries[i].Pinned = req.Action.Pinned
			}
		}
	case "capture":
		f.capture(req.Action.Text)
	}
	return map[string]any{"enabled": true, "entries": f.list()}, nil
}

func (f *fixture) capture(text string) {
	for i, e := range f.entries {
		if e.Text == text {
			f.entries = append(f.entries[:i], f.entries[i+1:]...)
			break
		}
	}
	f.entries = append(f.entries, tools.Entry{Text: text, TimestampMs: 1_800_000_000_000})
}

func start(t *testing.T, o options) *fixture {
	t.Helper()
	if o.platform == "" {
		o.platform = hostenv.PlatformLinux
	}
	f := &fixture{core: rusttest.New(rusttest.Options{Platform: o.platform}), shell: &recorder{can: map[platform.Capability]bool{}, native: o.native},
		e2e: o.e2e, cloudErr: o.cloudErr}
	for _, c := range o.can {
		f.shell.can[c] = true
	}
	for i := range o.entries {
		f.entries = append(f.entries, tools.Entry{Text: fmt.Sprintf("记录 %02d", i), TimestampMs: 1_767_000_000_000 + int64(i)*1000})
	}
	doc := o.doc
	if doc == nil {
		doc = map[string]any{"clipboard_history": true, "clipboard_history_limit": 50}
	}
	if o.mobile {
		f.prefs = f.core.ServePhonePreferences(dir, doc)
	} else {
		f.prefs = f.core.ServePreferences(dir, doc)
	}
	request := []rust.Arg{{Name: "request", Enc: rust.EncJSON}}
	f.core.Handle(rust.Method{Name: tools.MethodDesktopHistory, Shape: "buf", Args: request, Ret: "envelope"},
		func(raw json.RawMessage) (any, error) { return f.history(raw, false) })
	f.core.Handle(rust.Method{Name: tools.MethodMobileHistory, Shape: "buf", Args: request, Ret: "envelope"},
		func(raw json.RawMessage) (any, error) { return f.history(raw, true) })
	f.core.Handle(rust.Method{Name: tools.MethodCapture, Shape: "buf", Args: request, Ret: "envelope"}, func(raw json.RawMessage) (any, error) {
		var req struct{ Directory, Text string }
		if json.Unmarshal(raw, &req) != nil || req.Directory != dir {
			return nil, rusttest.Failf("invalid", nil)
		}
		f.mu.Lock()
		f.capture(req.Text)
		f.mu.Unlock()
		return map[string]any{"captured": true}, nil
	})
	f.core.Handle(rust.Method{Name: tools.MethodCloudSource, Shape: "buf", Args: []rust.Arg{{Name: "directory", Enc: rust.EncText}}, Ret: "envelope"},
		func(json.RawMessage) (any, error) {
			if url, _ := f.prefs.Get("cloud_clipboard_relay.url").(string); url != "" {
				return map[string]any{"source": "relay", "backend": "relay", "revision": f.prefs.Revision()}, nil
			}
			return map[string]any{"source": "account", "revision": f.prefs.Revision()}, nil
		})
	cloud := func(raw json.RawMessage) (any, error) {
		var req struct {
			Action struct {
				Operation string `json:"operation"`
				Text      string `json:"text"`
			} `json:"action"`
		}
		_ = json.Unmarshal(raw, &req)
		f.mu.Lock()
		defer f.mu.Unlock()
		if f.cloudErr != nil {
			return nil, f.cloudErr
		}
		switch req.Action.Operation {
		case "add":
			f.added = append(f.added, req.Action.Text)
			return map[string]any{"id": "1"}, nil
		}
		status := f.e2e
		if status == "" {
			status = "ready"
		}
		return map[string]any{"enabled": true, "items": []any{}, "e2e": map[string]any{"status": status}}, nil
	}
	f.core.Handle(rust.Method{Name: tools.MethodAccountCloud, Shape: "buf", Args: request, Ret: "envelope", Store: true}, cloud)
	f.core.Handle(rust.Method{Name: tools.MethodRelayCloud, Shape: "buf", Args: request, Ret: "envelope"}, cloud)
	f.core.Handle(rust.Method{Name: tools.MethodWebDavProbe, Shape: "buf", Args: request, Ret: "envelope"}, func(json.RawMessage) (any, error) {
		f.mu.Lock()
		defer f.mu.Unlock()
		err := f.probeErr
		f.probeErr = nil
		if err != nil {
			return nil, err
		}
		return map[string]any{}, nil
	})
	idiom := core.IdiomDesktop
	var store uint64
	env := hostenv.Env{Platform: o.platform, Mobile: o.mobile}
	paths := hostenv.Paths{PreferencesDirectory: dir}
	if o.mobile {
		idiom, store = core.IdiomPhone, 9
		env.SessionStore, env.ClipboardDirectory = store, phoneRoot
	} else {
		paths.AccountDirectory = account
	}
	f.app = nsgotest.Start(t, func(cx *core.Scope) core.Node {
		client, err := rust.NewClient(context.Background(), f.core, rust.Options{Graph: cx, PollWait: 200 * time.Millisecond, SessionStore: store})
		if err != nil {
			t.Fatalf("NewClient: %v", err)
		}
		cx.Cleanup(func() { _ = client.Close() })
		f.store = prefs.Open(cx, client, dir)
		shell.Provide(cx, shell.Deps{Env: env, Paths: paths, Client: client, Prefs: f.store,
			Caps: caps.Caps{Platform: o.platform, Mobile: o.mobile, Shell: f.shell}, Shell: f.shell})
		return core.View{Style: core.Style{Padding: core.All(16)}, Children: []core.Node{tools.New(cx)}}
	}, nsgotest.Environment(core.Environment{Locale: "zh-Hans", Idiom: idiom}), nsgotest.Size(900, 2400))
	f.app.WaitUntil(5*time.Second, func() bool { return f.store.State() == prefs.Ready })
	return f
}

func (f *fixture) operations(method string) []string {
	var out []string
	for _, c := range f.core.CallsTo(method) {
		var req struct {
			Action struct {
				Operation string `json:"operation"`
			} `json:"action"`
		}
		_ = json.Unmarshal(c.Params, &req)
		out = append(out, req.Action.Operation)
	}
	return out
}

func (f *fixture) openHistory() {
	f.app.Press("tab-" + tools.TabHistory)
	f.app.WaitFor("history-list", 5*time.Second)
}

func TestPinDeleteAndCopyWork(t *testing.T) {
	f := start(t, options{entries: 3})
	f.openHistory()
	if got := f.app.Find("entry-0-text").Text; got != "记录 02" {
		t.Fatalf("first entry %q", got)
	}
	f.app.Press("entry-2-pin")
	f.app.WaitUntil(5*time.Second, func() bool { return f.app.Find("entry-0-text").Text == "记录 00" })
	if got := f.app.Find("entry-0-meta").Text; len(got) < len("已固定 · ") || got[:len("已固定 · ")] != "已固定 · " {
		t.Errorf("pinned entry meta %q", got)
	}
	f.app.Find("label:取消固定剪贴板记录")

	f.app.Press("entry-1-remove")
	f.app.WaitUntil(5*time.Second, func() bool { return len(f.app.Query("history-list >> text:记录 02")) == 0 })
	f.mu.Lock()
	left := len(f.entries)
	f.mu.Unlock()
	if left != 2 {
		t.Errorf("%d entries after removing one", left)
	}

	f.app.Press("entry-1-copy")
	f.app.WaitUntil(5*time.Second, func() bool { return f.app.Clipboard == "记录 01" })
	f.app.WaitUntil(5*time.Second, func() bool { return len(f.core.CallsTo(tools.MethodCapture)) == 1 })
	f.app.WaitUntil(5*time.Second, func() bool {
		return f.app.Find("entry-1-text").Text == "记录 01" && f.app.Find("entry-0-text").Text == "记录 00"
	})
}

func TestClearingTakesTwoPresses(t *testing.T) {
	f := start(t, options{entries: 2})
	f.openHistory()
	f.app.Press("history-clear")
	f.app.WaitFor("text:确认清空", 5*time.Second)
	for _, op := range f.operations(tools.MethodDesktopHistory) {
		if op == "clear" {
			t.Fatal("the first press cleared")
		}
	}
	f.app.Press("history-clear")
	f.app.WaitFor("text:暂无历史记录", 5*time.Second)
}

func (f *fixture) saved() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.entries)
}

func (f *fixture) sent(method, operation string) bool {
	return slices.Contains(f.operations(method), operation)
}

func TestTurningTheHistoryOffLeavesClearingToTheSave(t *testing.T) {
	f := start(t, options{entries: 2})
	f.openHistory()
	f.app.Press("tab-" + tools.TabSettings)
	f.app.Press("history-switch")
	f.app.WaitUntil(5*time.Second, func() bool { return f.prefs.Get("clipboard_history") == false && !f.store.Dirty() })
	f.app.Press("tab-" + tools.TabHistory)
	f.app.WaitFor("text:请先在「剪贴板」中开启剪贴板历史", 5*time.Second)
	// The desktop save empties the saved history itself; the page sends no clear of its own.
	if f.sent(tools.MethodDesktopHistory, "clear") || f.sent(tools.MethodDesktopHistory, "clear_if_disabled") {
		t.Errorf("turning the switch off cleared from the page: %v", f.operations(tools.MethodDesktopHistory))
	}
}

func TestADiscardedSwitchKeepsTheHistory(t *testing.T) {
	f := start(t, options{entries: 2})
	f.openHistory()
	f.app.Press("tab-" + tools.TabSettings)
	f.prefs.RejectNextSave(rusttest.Failf(rusttest.ConflictError, nil))
	f.app.Press("history-switch")
	f.app.WaitUntil(5*time.Second, func() bool { return f.store.State() == prefs.Conflict })
	f.app.Post(f.store.Discard)
	f.app.WaitUntil(5*time.Second, func() bool { return f.store.State() == prefs.Ready && f.app.Find("history-switch").Props.Checked })
	f.app.Press("tab-" + tools.TabHistory)
	f.app.WaitFor("history-list", 5*time.Second)
	f.app.Find("text:记录 01")
	if f.saved() != 2 || f.sent(tools.MethodDesktopHistory, "clear") {
		t.Errorf("%d saved entries after discarding, operations %v", f.saved(), f.operations(tools.MethodDesktopHistory))
	}
}

func TestPhonesClearOnlyWhileTheSavedSwitchIsOff(t *testing.T) {
	f := start(t, options{platform: hostenv.PlatformAndroid, mobile: true, entries: 2, can: []platform.Capability{platform.CanCallNative}})
	f.app.Press("history-switch")
	f.app.WaitUntil(5*time.Second, func() bool { return f.sent(tools.MethodMobileHistory, "clear_if_disabled") && f.saved() == 0 })
	if f.prefs.Get("clipboard_history") != false {
		t.Errorf("switch %v, %d saved entries", f.prefs.Get("clipboard_history"), f.saved())
	}
	if f.sent(tools.MethodMobileHistory, "clear") {
		t.Errorf("the phone cleared unconditionally: %v", f.operations(tools.MethodMobileHistory))
	}

	// Turning it on again asks for nothing more: what is recorded from then on stays. A clear_if_disabled still on its way finds the switch on under the preferences lock and leaves it (mobile_clipboard_retention.rs).
	f.mu.Lock()
	f.entries = append(f.entries, tools.Entry{Text: "新记录", TimestampMs: 1_800_000_000_000})
	f.mu.Unlock()
	f.app.Press("history-switch")
	f.app.WaitUntil(5*time.Second, func() bool { return f.prefs.Get("clipboard_history") == true && !f.store.Dirty() })
	if got := f.operations(tools.MethodMobileHistory); f.saved() != 1 || slices.Contains(got, "clear") || len(slices.DeleteFunc(slices.Clone(got), func(op string) bool { return op != "clear_if_disabled" })) != 1 {
		t.Errorf("%d saved entries, operations %v", f.saved(), got)
	}
}

func TestTheLimitIsSaved(t *testing.T) {
	f := start(t, options{})
	f.app.Press("limit-select")
	f.app.Press("role:option 200 条")
	f.app.WaitUntil(5*time.Second, func() bool { return f.prefs.Get("clipboard_history_limit") == json.Number("200") })
}

func TestAnOutsideChangeReadsTheHistoryAgain(t *testing.T) {
	f := start(t, options{entries: 1})
	f.openHistory()
	f.app.WaitUntil(5*time.Second, func() bool { return len(f.core.Watched()) >= 2 })
	f.mu.Lock()
	f.capture("新复制的文字")
	f.mu.Unlock()
	f.core.Emit(rust.EventClipboardHistoryChanged, map[string]any{"directory": dir})
	f.app.WaitFor("text:新复制的文字", 5*time.Second)
}

func TestLongHistoriesArePaged(t *testing.T) {
	f := start(t, options{entries: 25})
	f.openHistory()
	if got := f.app.Find("history-page").Text; got != "第 1 / 2 页 · 共 25 条" {
		t.Errorf("page status %q", got)
	}
	if got := len(f.app.Query("history-list >> role:button 重新复制")); got != 20 {
		t.Errorf("%d entries on the first page", got)
	}
	f.app.Press("history-next")
	f.app.WaitUntil(5*time.Second, func() bool { return f.app.Find("history-page").Text == "第 2 / 2 页 · 共 25 条" })
	if got := f.app.Find("entry-20-text").Text; got != "记录 04" {
		t.Errorf("second page starts with %q", got)
	}
}

func TestAnEntryGoesToTheCloudClipboard(t *testing.T) {
	f := start(t, options{entries: 1})
	f.openHistory()
	f.app.WaitUntil(5*time.Second, func() bool { return f.app.Enabled("entry-0-cloud") })
	f.app.Press("entry-0-cloud")
	f.app.WaitFor("text:已发到云剪贴板", 5*time.Second)
	f.mu.Lock()
	added := append([]string(nil), f.added...)
	f.mu.Unlock()
	if len(added) != 1 || added[0] != "记录 00" {
		t.Errorf("added %v", added)
	}
	var req struct {
		Directory   string `json:"directory"`
		Preferences string `json:"preferences_directory"`
	}
	_ = json.Unmarshal(f.core.CallsTo(tools.MethodAccountCloud)[0].Params, &req)
	if req.Directory != account || req.Preferences != dir {
		t.Errorf("account request %+v", req)
	}
}

func TestAPendingDeviceCannotSend(t *testing.T) {
	f := start(t, options{entries: 1, e2e: "pending"})
	f.openHistory()
	f.app.WaitFor("text:本设备还没有获准使用云剪贴板：请打开云剪贴板查看本设备的核对码，再到一台已在使用云剪贴板的设备上点「允许」", 5*time.Second)
	if f.app.Enabled("entry-0-cloud") {
		t.Error("a pending device may send")
	}
}

func TestASignedOutAccountSaysSo(t *testing.T) {
	f := start(t, options{entries: 1, cloudErr: rusttest.Failf("account_unauthorized", nil)})
	f.openHistory()
	f.app.WaitFor("text:登录水杉账号后可在设备间同步剪贴板", 5*time.Second)
}

func TestTheRelayIsValidatedThenSaved(t *testing.T) {
	f := start(t, options{entries: 1})
	f.app.Press("mode-relay")
	f.app.WaitFor("relay-url-input", 5*time.Second)
	f.app.Type("relay-url-input", "http://relay.example.com")
	f.app.WaitFor("text:中继必须使用 HTTPS；HTTP 只支持本机回环地址（127.0.0.1、localhost）。", 5*time.Second)
	if f.app.Enabled("relay-save") {
		t.Fatal("an insecure relay may be saved")
	}
	f.app.Clear("relay-url-input")
	f.app.Type("relay-url-input", "https://relay.example.com/msime")
	f.app.Type("relay-token-input", "short")
	f.app.WaitFor("text:中继令牌应为 16 到 256 个字符。", 5*time.Second)
	f.app.Clear("relay-token-input")
	f.app.Type("relay-token-input", "abcdefghijklmnopqrstuvwx")
	f.app.WaitUntil(5*time.Second, func() bool { return f.app.Enabled("relay-save") })
	f.app.Press("relay-save")
	f.app.WaitUntil(5*time.Second, func() bool { return f.prefs.Get("cloud_clipboard_relay.url") == "https://relay.example.com/msime" })
	if f.prefs.Get("cloud_clipboard_relay.token") != "abcdefghijklmnopqrstuvwx" || f.prefs.Get("cloud_clipboard_webdav.url") != "" {
		t.Errorf("saved relay %v / webdav %v", f.prefs.Get("cloud_clipboard_relay"), f.prefs.Get("cloud_clipboard_webdav"))
	}
	f.app.WaitFor("relay-active", 5*time.Second)
	// The history's cloud route follows the saved relay.
	f.openHistory()
	f.app.WaitUntil(5*time.Second, func() bool { return len(f.core.CallsTo(tools.MethodRelayCloud)) >= 1 })
	var req struct {
		Preferences string  `json:"preferences_directory"`
		Directory   string  `json:"directory"`
		Revision    *uint64 `json:"expected_revision"`
	}
	_ = json.Unmarshal(f.core.CallsTo(tools.MethodRelayCloud)[0].Params, &req)
	if req.Preferences != dir || req.Directory != account || req.Revision == nil {
		t.Errorf("relay request %s", f.core.CallsTo(tools.MethodRelayCloud)[0].Params)
	}
	f.app.Press("tab-" + tools.TabSettings)
	f.app.Press("mode-account")
	f.app.WaitFor("switch-to-account", 5*time.Second)
	f.app.Press("switch-to-account")
	f.app.WaitUntil(5*time.Second, func() bool { return f.prefs.Get("cloud_clipboard_relay.url") == "" })
}

func TestTheDriveIsSavedOnlyAfterItsProbePasses(t *testing.T) {
	f := start(t, options{})
	f.app.Press("mode-webdav")
	f.app.WaitFor("webdav-url-input", 5*time.Second)
	f.app.Type("webdav-url-input", "https://dav.jianguoyun.com/dav/")
	f.app.Type("webdav-username-input", "me@example.com")
	f.app.Type("webdav-password-input", "app password")
	f.mu.Lock()
	f.probeErr = rusttest.Failf("webdav_unsupported", nil)
	f.mu.Unlock()
	f.app.WaitUntil(5*time.Second, func() bool { return f.app.Enabled("webdav-save") })
	f.app.Press("webdav-save")
	f.app.WaitFor("text:这个网盘不支持云剪贴板需要的文件操作（独占创建、列目录），请换一个 WebDAV 服务或文件夹。", 5*time.Second)
	if f.prefs.Revision() != 1 {
		t.Fatal("a drive that failed its probe was saved")
	}
	f.app.Press("webdav-save")
	f.app.WaitUntil(5*time.Second, func() bool { return f.prefs.Get("cloud_clipboard_webdav.url") == "https://dav.jianguoyun.com/dav/" })
	if f.prefs.Get("cloud_clipboard_webdav.password") != "app password" || f.prefs.Get("cloud_clipboard_relay.url") != "" {
		t.Errorf("saved drive %v", f.prefs.Get("cloud_clipboard_webdav"))
	}
	var probe struct {
		Directory string `json:"directory"`
		Username  string `json:"username"`
	}
	_ = json.Unmarshal(f.core.CallsTo(tools.MethodWebDavProbe)[0].Params, &probe)
	if probe.Directory != account || probe.Username != "me@example.com" {
		t.Errorf("probe %+v", probe)
	}
	f.app.WaitFor("webdav-active", 5*time.Second)
}

func TestMacOSPointsAtTheInputMethodsMenu(t *testing.T) {
	f := start(t, options{platform: hostenv.PlatformMacOS, can: []platform.Capability{platform.CanOpenPanel}})
	f.app.Find("text:云剪贴板需要当前输入法进程提供输入会话才能直接粘贴；请从输入法菜单中的「云剪贴板…」打开。")
	if f.app.Exists("open-cloud") {
		t.Error("macOS offers to open the cloud clipboard from settings")
	}
}

func TestOtherDesktopsOpenTheCloudPanel(t *testing.T) {
	f := start(t, options{platform: hostenv.PlatformWindows, can: []platform.Capability{platform.CanOpenPanel}})
	f.app.Find("open-cloud-button")
}

// authAnswer is one native.authenticate reply the fake host gives.
type authAnswer struct {
	value any
	err   error
}

func phoneWithAnswers(t *testing.T, answers chan authAnswer) *fixture {
	return start(t, options{platform: hostenv.PlatformAndroid, mobile: true, entries: 2, can: []platform.Capability{platform.CanCallNative},
		native: func(string) (any, error) {
			a := <-answers
			return a.value, a.err
		}})
}

func TestPhonesAuthenticateBeforeShowingTheHistory(t *testing.T) {
	answers := make(chan authAnswer, 3)
	f := phoneWithAnswers(t, answers)
	f.app.WaitFor("history-gate", 5*time.Second)
	f.app.Find("history-switch")
	if len(f.core.CallsTo(tools.MethodMobileHistory)) != 0 {
		t.Fatal("the history was read before authentication")
	}
	// A dismissed prompt answers authenticated false without an error and keeps the history hidden.
	answers <- authAnswer{value: map[string]any{"authenticated": false}}
	f.app.WaitFor("text:未完成身份验证，请重试。", 5*time.Second)
	f.app.WaitUntil(5*time.Second, func() bool { return f.app.Enabled("history-gate-verify") })
	if f.app.Exists("history-list") || len(f.core.CallsTo(tools.MethodMobileHistory)) != 0 {
		t.Fatal("a dismissed authentication showed the history")
	}
	answers <- authAnswer{err: errors.New("host failed")}
	f.app.Press("history-gate-verify")
	f.app.WaitUntil(5*time.Second, func() bool { return len(f.shell.nativeCalls()) == 2 && f.app.Enabled("history-gate-verify") })
	if f.app.Exists("history-list") {
		t.Fatal("a failed authentication showed the history")
	}
	answers <- authAnswer{value: map[string]any{"authenticated": true}}
	f.app.Press("history-gate-verify")
	f.app.WaitFor("history-list", 5*time.Second)
	if got := f.operations(tools.MethodMobileHistory); len(got) == 0 || got[0] != "load" {
		t.Errorf("mobile history operations %v", got)
	}
	f.app.Find("text:记录 01")
}

func TestPhonesWithoutACredentialOpenTheHistory(t *testing.T) {
	answers := make(chan authAnswer, 1)
	answers <- authAnswer{value: map[string]any{"authenticated": false, "unavailable": true}}
	f := phoneWithAnswers(t, answers)
	f.app.WaitFor("history-list", 5*time.Second)
	f.app.Find("text:记录 01")
}

func TestPageMethodsMatchTheirDescription(t *testing.T) {
	f := start(t, options{})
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
	if err := rust.CheckMethods(env.Value, tools.Specs()...); err != nil {
		t.Fatal(err)
	}
}
