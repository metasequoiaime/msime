package devices_test

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
	"github.com/nsgo-dev/nsgo/ui"

	"msime/settings-nsgo/internal/caps"
	"msime/settings-nsgo/internal/hostenv"
	"msime/settings-nsgo/internal/pages/devices"
	"msime/settings-nsgo/internal/pages/devices/locales"
	"msime/settings-nsgo/internal/platform"
	"msime/settings-nsgo/internal/rust"
	"msime/settings-nsgo/internal/rust/rusttest"
	"msime/settings-nsgo/internal/shell"
)

func TestMain(m *testing.M) { nsgotest.Main(m) }

// store is the session store id the host registered, which the client injects into every account call.
const store = 7

// hostShell is the phone shell as the app has it: native calls go to the embedding host over NSGo's host channel, here an nsgotest.Host.
type hostShell struct{ root *core.Scope }

func (s *hostShell) Can(c platform.Capability) bool {
	return c == platform.CanCallNative || c == platform.CanOpenLegacy
}
func (s *hostShell) OpenPanel(context.Context, string) error     { return platform.ErrUnavailable }
func (s *hostShell) OpenLegacy(context.Context, string) error    { return nil }
func (s *hostShell) OpenURL(context.Context, string) error       { return platform.ErrUnavailable }
func (s *hostShell) OpenDirectory(context.Context, string) error { return platform.ErrUnavailable }
func (s *hostShell) CallNative(ctx context.Context, name string, data any) (any, error) {
	type reply struct {
		v   any
		err error
	}
	ch := make(chan reply, 1)
	s.root.Post(func() {
		s.root.CallHostTimeout(name, data, 10*time.Second, func(v any, err error) { ch <- reply{v, err} })
	})
	select {
	case r := <-ch:
		return r.v, r.err
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// account is the server and Rust's session as the page sees them.
type account struct {
	mu        sync.Mutex
	users     []string // the signed-in user each status answers, the last one repeating; "" is none
	statuses  int
	sessions  []devices.Session
	revokeErr string
	// forget makes a revoke of the current session sign this device out, as Rust does before it asks the server.
	forget bool
	ops    []map[string]any
}

func (a *account) handle(params json.RawMessage) (any, error) {
	var req struct {
		SessionStore int            `json:"session_store"`
		Action       map[string]any `json:"action"`
	}
	if err := json.Unmarshal(params, &req); err != nil || req.SessionStore != store {
		return nil, rusttest.Failf("account_invalid", nil)
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.ops = append(a.ops, req.Action)
	switch req.Action["operation"] {
	case "status":
		user := a.users[min(a.statuses, len(a.users)-1)]
		a.statuses++
		if user == "" {
			return map[string]any{"user": nil}, nil
		}
		return map[string]any{"user": map[string]any{"id": user}}, nil
	case "sessions_list":
		return map[string]any{"sessions": a.sessions}, nil
	case "session_revoke":
		id, _ := req.Action["id"].(string)
		i := slices.IndexFunc(a.sessions, func(s devices.Session) bool { return s.ID == id })
		if i < 0 {
			return nil, rusttest.Failf("account_not_found", nil)
		}
		current := a.sessions[i].Current
		if current && a.forget {
			a.users = []string{""}
		}
		if a.revokeErr != "" {
			return nil, rusttest.Failf(a.revokeErr, nil)
		}
		a.sessions = slices.Delete(a.sessions, i, i+1)
		if current {
			a.users = []string{""}
		}
		return map[string]any{"signed_out": current}, nil
	}
	return nil, rusttest.Failf("account_invalid", nil)
}

func (a *account) operations() []string {
	a.mu.Lock()
	defer a.mu.Unlock()
	var out []string
	for _, op := range a.ops {
		out = append(out, op["operation"].(string))
	}
	return out
}

type fixture struct {
	app     *nsgotest.App
	account *account
	mu      sync.Mutex
	native  []string
}

func start(t *testing.T, a *account) *fixture {
	t.Helper()
	f := &fixture{account: a}
	c := rusttest.New(rusttest.Options{Platform: hostenv.PlatformAndroid})
	c.Handle(rust.Method{Name: devices.Method, Store: true}, a.handle)
	h := core.NewHost()
	h.Handle(platform.NativeSignedOut, func(call *core.HostCall) {
		f.mu.Lock()
		f.native = append(f.native, call.Name)
		f.mu.Unlock()
		call.Resolve(map[string]any{})
	})
	f.app = nsgotest.Start(t, func(cx *core.Scope) core.Node {
		client, err := rust.NewClient(context.Background(), c, rust.Options{Graph: cx, SessionStore: store, PollWait: 200 * time.Millisecond})
		if err != nil {
			t.Fatalf("NewClient: %v", err)
		}
		cx.Cleanup(func() { _ = client.Close() })
		sh := &hostShell{root: cx}
		shell.Provide(cx, shell.Deps{Env: hostenv.Env{Platform: hostenv.PlatformAndroid, Mobile: true, SessionStore: store}, Client: client, Shell: sh,
			Caps: caps.Caps{Platform: hostenv.PlatformAndroid, Mobile: true, Shell: sh}})
		return ui.ScrollView{Style: ui.FillRest, ContentStyle: core.Style{Padding: core.All(16)}, Children: []core.Node{devices.New(cx)}}
	}, nsgotest.Host(h), nsgotest.Environment(core.Environment{Locale: "zh-Hans", Idiom: core.IdiomPhone}), nsgotest.Size(420, 1200))
	return f
}

func (f *fixture) signedOut() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.native)
}

func (f *fixture) waitText(id, want string) {
	f.app.WaitUntil(5*time.Second, func() bool { return f.app.Exists(id) && strings.Contains(f.app.Find(id).Text, want) })
}

func ago(d time.Duration) string { return time.Now().Add(-d).UTC().Format(time.RFC3339) }

func twoDevices() []devices.Session {
	return []devices.Session{
		{ID: "s1", Platform: "android", Name: "Pixel 9", AppVersion: "1.2.3", LastActive: ago(10 * time.Second), Current: true},
		{ID: "s2", Platform: "ios", Name: "", LastActive: ago(5*time.Minute + 30*time.Second)},
	}
}

func TestTheListShowsEachSessionAndBindsTheAccount(t *testing.T) {
	f := start(t, &account{users: []string{"u1"}, sessions: twoDevices()})
	f.waitText("device-1-status", "iOS · 最近活跃 5 分钟前")
	f.app.Find("text:Pixel 9")
	f.app.Find("text:未知设备")
	f.app.Find("text:本机")
	if got := f.app.Find("device-0-status").Text; got != "Android 1.2.3 · 当前在用" {
		t.Errorf("this device reads %q", got)
	}
	f.waitText("devices-group-note", "共 2 台。")
	if got := f.account.operations(); !slices.Equal(got, []string{"status", "status", "sessions_list", "status"}) {
		t.Errorf("operations %v", got)
	}
}

func TestRemovingAnotherDeviceAsksAndReloads(t *testing.T) {
	f := start(t, &account{users: []string{"u1"}, sessions: twoDevices()})
	f.app.WaitFor("device-1-remove", 5*time.Second)
	f.app.Press("device-1-remove")
	f.app.WaitFor("remove-confirm-ok", 5*time.Second)
	f.app.Find("text:移除「未知设备」")
	f.app.Find("text:那台设备会退出登录")
	f.app.Press("remove-confirm-ok")
	f.waitText("devices-notice", "已移除")
	f.waitText("devices-group-note", "共 1 台。")
	if f.signedOut() != 0 {
		t.Error("removing another device signed this one out")
	}
	if got := f.account.operations(); !slices.Contains(got, "session_revoke") {
		t.Errorf("operations %v", got)
	}
}

func TestRemovingThisDeviceSignsOutThroughTheHost(t *testing.T) {
	f := start(t, &account{users: []string{"u1"}, sessions: twoDevices()})
	f.app.WaitFor("device-0-remove", 5*time.Second)
	f.app.Press("device-0-remove")
	f.app.WaitFor("remove-confirm-ok", 5*time.Second)
	f.app.Find("text:这是本机，移除就是退出登录")
	f.app.Find("text:退出登录并移除")
	f.app.Press("remove-confirm-ok")
	f.app.WaitFor("signed-out-ok", 5*time.Second)
	if f.signedOut() != 1 {
		t.Errorf("%d native.signed_out", f.signedOut())
	}
	f.app.Press("signed-out-ok")
	f.app.WaitForGone("signed-out-ok", 5*time.Second)
}

func TestAServerFailureAfterRustSignedOutStillSignsOut(t *testing.T) {
	f := start(t, &account{users: []string{"u1"}, sessions: twoDevices(), revokeErr: "account_network", forget: true})
	f.app.WaitFor("device-0-remove", 5*time.Second)
	f.app.Press("device-0-remove")
	f.app.Press("remove-confirm-ok")
	f.app.WaitFor("text:已在本机退出登录；连不上服务器，这台设备的登录要到过期后才在服务端失效", 5*time.Second)
	if f.signedOut() != 1 {
		t.Errorf("%d native.signed_out", f.signedOut())
	}
}

func TestAFailedRemovalOfAnotherDeviceSaysWhy(t *testing.T) {
	f := start(t, &account{users: []string{"u1"}, sessions: twoDevices(), revokeErr: "account_network"})
	f.app.WaitFor("device-1-remove", 5*time.Second)
	f.app.Press("device-1-remove")
	f.app.Press("remove-confirm-ok")
	f.waitText("devices-problem", "连不上服务器，请检查网络后再试")
	if f.signedOut() != 0 {
		t.Error("a failed removal signed out")
	}
}

func TestWithoutASignInOrAfterTheAccountChangedTheListSaysSo(t *testing.T) {
	f := start(t, &account{users: []string{""}})
	f.waitText("devices-failure", "")
	f.app.Find("text:登录后可以在这里查看和移除登录过的设备。")
	g := start(t, &account{users: []string{"u1", "u1", "u2"}, sessions: twoDevices()})
	g.app.WaitFor("text:登录已改变，请重新打开设备列表", 5*time.Second)
	g.app.Press("devices-reload")
	g.app.WaitFor("device-1", 5*time.Second)
}

func TestRelativeTimesCountWholeMinutes(t *testing.T) {
	m := locales.In("zh-Hans")
	now := time.Date(2026, 11, 15, 12, 0, 0, 0, time.UTC)
	for then, want := range map[string]string{
		"":                          "",
		"garbage":                   "",
		"2026-11-15T11:59:30Z":      "刚刚",
		"2026-11-15T12:05:00Z":      "刚刚",
		"2026-11-15T11:01:00Z":      "59 分钟前",
		"2026-11-15T11:00:00Z":      "1 小时前",
		"2026-11-14T12:00:01+00:00": "23 小时前",
		"2026-11-13T20:00:00+08:00": "2 天前",
	} {
		if got := devices.RelativeTime(m, now, then); got != want {
			t.Errorf("RelativeTime(%q) = %q, want %q", then, got, want)
		}
	}
	if got := devices.PlatformName(m, "harmony-pc"); got != "HarmonyOS 电脑" {
		t.Error(got)
	}
	if got := devices.PlatformName(m, "beos"); got != "beos" {
		t.Error(got)
	}
	if got := devices.Detail(m, devices.Session{Platform: "macos", AppVersion: "2.0"}, now); got != "macOS 2.0" {
		t.Errorf("an unknown last activity reads %q", got)
	}
}
