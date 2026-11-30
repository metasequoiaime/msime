package shell_test

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
	"github.com/nsgo-dev/nsgo/ui"

	"msime/settings-nsgo/internal/hostenv"
	_ "msime/settings-nsgo/internal/pages/all"
	"msime/settings-nsgo/internal/platform"
	"msime/settings-nsgo/internal/rust"
	"msime/settings-nsgo/internal/rust/rusttest"
	"msime/settings-nsgo/internal/shell"
)

// The test binary doubles as msime-host-bridge, answering from an in-memory core, so the shell runs its real connection path: rust.Connect over the stdio transport, settings.host_paths, settings.host_capabilities, load_preferences and events.watch.
const (
	bridgeEnv = "SHELLTEST_ACT_AS_BRIDGE"
	prefsEnv  = "SHELLTEST_PREFERENCES"
)

func TestMain(m *testing.M) {
	if os.Getenv(bridgeEnv) == "1" {
		actAsBridge(os.Getenv(prefsEnv))
		os.Exit(0)
	}
	nsgotest.Main(m)
}

func actAsBridge(dir string) {
	c := rusttest.New(rusttest.Options{})
	c.ServePreferences(dir, map[string]any{"handwriting_theme": "follow"})
	c.Handle(rust.Method{Name: "settings.host_paths"}, func(json.RawMessage) (any, error) {
		return hostenv.Paths{PreferencesDirectory: dir, AccountDirectory: filepath.Join(dir, "account"), StateDirectory: dir}, nil
	})
	c.Handle(rust.Method{Name: "settings.host_capabilities"}, func(json.RawMessage) (any, error) {
		return map[string]any{"typing_statistics": true, "floating_toolbar": true, "ai_generation": true}, nil
	})
	var out sync.Mutex
	w := bufio.NewWriter(os.Stdout)
	sc := bufio.NewScanner(os.Stdin)
	var wg sync.WaitGroup
	for sc.Scan() {
		var req struct {
			ID     uint64          `json:"id"`
			Method string          `json:"method"`
			Params json.RawMessage `json:"params"`
		}
		if json.Unmarshal(sc.Bytes(), &req) != nil {
			continue
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			env, _ := c.Call(context.Background(), req.Method, req.Params)
			line, _ := json.Marshal(map[string]any{"id": req.ID, "envelope": json.RawMessage(env)})
			out.Lock()
			w.Write(append(line, '\n'))
			w.Flush()
			out.Unlock()
		}()
	}
	_ = c.Close()
	wg.Wait()
}

// recorder is a platform shell that records instead of launching the legacy settings or panels.
type recorder struct {
	can    map[platform.Capability]bool
	mu     sync.Mutex
	legacy []string
}

func (r *recorder) Can(c platform.Capability) bool          { return r.can[c] }
func (r *recorder) OpenPanel(context.Context, string) error { return nil }
func (r *recorder) OpenLegacy(_ context.Context, route string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.legacy = append(r.legacy, route)
	return nil
}
func (r *recorder) OpenURL(context.Context, string) error       { return nil }
func (r *recorder) OpenDirectory(context.Context, string) error { return nil }
func (r *recorder) CallNative(context.Context, string, any) (any, error) {
	return nil, platform.ErrUnavailable
}
func (r *recorder) opened() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]string(nil), r.legacy...)
}

func bridge(t *testing.T) string {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv(bridgeEnv, "1")
	t.Setenv(prefsEnv, t.TempDir())
	return exe
}

func desktopEnv() nsgotest.Option {
	return nsgotest.Environment(core.Environment{Locale: "zh-Hans", Idiom: core.IdiomDesktop})
}

// startDesktop runs the whole app on route, connected through the bridge.
func startDesktop(t *testing.T, route string) (*nsgotest.App, *recorder) {
	t.Helper()
	r, _ := hostenv.ParseRoute(route)
	rec := &recorder{can: map[platform.Capability]bool{platform.CanOpenLegacy: true, platform.CanOpenPanel: true}}
	env := hostenv.Env{Route: r, Platform: hostenv.PlatformMacOS, Bridge: bridge(t)}
	app := nsgotest.Start(t, shell.App(shell.Options{Env: env, Shell: rec}), desktopEnv(), nsgotest.Size(1040, 720))
	app.WaitFor("shell", 10*time.Second)
	return app, rec
}

func title(app *nsgotest.App) string { return app.Find("page-title").Text }

func TestDesktopRoutes(t *testing.T) {
	for _, tc := range []struct {
		route, title string
		legacy       []string
	}{
		{"settings:handwriting", "手写输入", nil},
		{"settings:mcp", "AI 辅助", nil},
		{"settings:feedback", "关于", nil},
		{"settings:nope", "输入", nil},
		{"", "输入", nil},
	} {
		t.Run(tc.route, func(t *testing.T) {
			app, rec := startDesktop(t, tc.route)
			if got := title(app); got != tc.title {
				t.Fatalf("route %q shows %q, want %q", tc.route, got, tc.title)
			}
			if len(tc.legacy) > 0 {
				app.WaitUntil(5*time.Second, func() bool { return len(rec.opened()) == len(tc.legacy) })
			}
			if got := rec.opened(); len(got) != len(tc.legacy) || len(got) > 0 && got[0] != tc.legacy[0] {
				t.Errorf("legacy settings opened on %v, want %v", got, tc.legacy)
			}
		})
	}
}

func TestSidebarSearchAndSubPages(t *testing.T) {
	app, _ := startDesktop(t, "settings:handwriting")
	app.Find("handwriting")
	app.Press("nav-about")
	if title(app) != "关于" {
		t.Fatalf("title = %q after choosing about", title(app))
	}
	if app.Exists("nav-feedback") || app.Exists("nav-mcp") {
		t.Error("merged pages are listed in the sidebar")
	}
	app.Type("search", "手写")
	app.WaitFor("search-results >> nav-handwriting", 5*time.Second)
	app.Press("search-results >> nav-handwriting")
	if title(app) != "手写输入" {
		t.Fatalf("title = %q after choosing a search result", title(app))
	}
	app.Type("search", "没有这一页")
	app.WaitFor("search-empty", 5*time.Second)
}

func TestTheSubPageRouteOpensUnderItsParent(t *testing.T) {
	app, _ := startDesktop(t, "settings:chat")
	if title(app) != "AI 对话" {
		t.Fatalf("title = %q", title(app))
	}
	app.Press("back")
	if title(app) != "AI 辅助" {
		t.Fatalf("back led to %q", title(app))
	}
}

func TestAFailedConnectionOffersTheLegacySettings(t *testing.T) {
	rec := &recorder{can: map[platform.Capability]bool{platform.CanOpenLegacy: true}}
	env := hostenv.Env{Platform: hostenv.PlatformMacOS, Bridge: filepath.Join(t.TempDir(), "missing-bridge")}
	app := nsgotest.Start(t, shell.App(shell.Options{Env: env, Shell: rec}), desktopEnv())
	app.WaitFor("connect-failed", 10*time.Second)
	app.Find("text:无法连接输入法核心")
	app.Press("connect-legacy")
	app.WaitUntil(5*time.Second, func() bool { return len(rec.opened()) == 1 })
	if got := rec.opened(); got[0] != "settings" {
		t.Errorf("opened %v", got)
	}
}

func TestPhonesNavigateAStackAndFollowRouteEvents(t *testing.T) {
	exe := bridge(t)
	t.Setenv(hostenv.EnvBridge, exe)
	h := core.NewHost()
	if err := h.SetParams(map[string]any{"route": "settings:help", "platform": "android", "preferences_directory": os.Getenv(prefsEnv), "session_store": 5}); err != nil {
		t.Fatal(err)
	}
	rec := &recorder{can: map[platform.Capability]bool{platform.CanOpenLegacy: true}}
	app := nsgotest.Start(t, shell.App(shell.Options{Env: hostenv.Env{Platform: hostenv.PlatformAndroid, Mobile: true}, Shell: rec}),
		nsgotest.Host(h), nsgotest.Environment(core.Environment{Locale: "zh-Hans", Idiom: core.IdiomPhone}))
	app.WaitUntil(10*time.Second, func() bool {
		if app.Exists("connect-failed") {
			t.Fatalf("connection failed: %v", app.Texts())
		}
		return app.Exists("page-help")
	})
	if err := h.Send(platform.EventRoute, "settings:about"); err != nil {
		t.Fatal(err)
	}
	app.WaitFor("page-about", 5*time.Second)
	app.Back()
	app.WaitFor("root-list", 5*time.Second)
	app.Find("nav-phrases")
	app.Find("nav-feedback")
	if err := h.Send(platform.EventRoute, "home"); err != nil {
		t.Fatal(err)
	}
	app.WaitUntil(5*time.Second, func() bool {
		for _, r := range rec.opened() {
			if r == "home" {
				return true
			}
		}
		return false
	})
}

func TestBlockingCallsFailOnTheGraphGoroutine(t *testing.T) {
	c := rusttest.New(rusttest.Options{})
	c.Handle(rust.Method{Name: "debug.echo"}, func(p json.RawMessage) (any, error) { return p, nil })
	var pressErr, offGraphErr error
	var client *rust.Client
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		var err error
		client, err = rust.NewClient(context.Background(), c, rust.Options{Graph: cx, PollWait: 100 * time.Millisecond})
		if err != nil {
			t.Fatal(err)
		}
		cx.Cleanup(func() { _ = client.Close() })
		return ui.Button{Text: "call", TestID: "call", OnPress: func() {
			pressErr = client.Call(context.Background(), "debug.echo", 1, nil)
			rust.Do(cx, func(ctx context.Context) error { return client.Call(ctx, "debug.echo", 1, nil) }, func(err error) { offGraphErr = err })
		}}
	}, desktopEnv())
	app.Press("call")
	if !errors.Is(pressErr, rust.ErrGraphGoroutine) {
		t.Fatalf("Call in a press handler = %v, want ErrGraphGoroutine", pressErr)
	}
	app.WaitUntil(5*time.Second, func() bool { return len(c.CallsTo("debug.echo")) == 1 })
	app.Settle()
	if offGraphErr != nil {
		t.Fatalf("Call through rust.Do = %v", offGraphErr)
	}
}

// Retry runs in the failure view's press handler, and the connecting state it sets replaces that view in the same flush: the new connection must still report back, here once the core it could not reach is there.
func TestRetryAfterAFailedConnectionConnects(t *testing.T) {
	rec := &recorder{can: map[platform.Capability]bool{platform.CanOpenLegacy: true}}
	path := filepath.Join(t.TempDir(), "bridge")
	route, _ := hostenv.ParseRoute("settings:handwriting")
	env := hostenv.Env{Route: route, Platform: hostenv.PlatformMacOS, Bridge: path}
	app := nsgotest.Start(t, shell.App(shell.Options{Env: env, Shell: rec}), desktopEnv(), nsgotest.Size(1040, 720))
	app.WaitFor("connect-failed", 10*time.Second)
	if err := os.Symlink(bridge(t), path); err != nil {
		t.Fatal(err)
	}
	app.Press("connect-retry")
	app.WaitFor("shell", 10*time.Second)
	if got := title(app); got != "手写输入" {
		t.Errorf("title = %q after retrying", got)
	}
}

// A phone tells its host about each save of the user's edits with native.preferences_saved, so the host marks the settings for its cloud sync as its own pages do after a write.
func TestAPhonePostsItsSavesToTheHost(t *testing.T) {
	exe := bridge(t)
	t.Setenv(hostenv.EnvBridge, exe)
	h := core.NewHost()
	if err := h.SetParams(map[string]any{"route": "settings:privacy", "platform": "ios", "preferences_directory": os.Getenv(prefsEnv)}); err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	var posts []any
	h.Handle(platform.NativePreferencesSaved, func(call *core.HostCall) {
		mu.Lock()
		defer mu.Unlock()
		if call.IsPost() {
			posts = append(posts, call.Data)
		}
	})
	app := nsgotest.Start(t, shell.App(shell.Options{Env: hostenv.Env{Platform: hostenv.PlatformIOS, Mobile: true}, Shell: &recorder{}}),
		nsgotest.Host(h), nsgotest.Environment(core.Environment{Locale: "zh-Hans", Idiom: core.IdiomPhone}))
	app.WaitUntil(10*time.Second, func() bool {
		if app.Exists("connect-failed") {
			t.Fatalf("connection failed: %v", app.Texts())
		}
		return app.Exists("page-privacy")
	})
	app.WaitUntil(5*time.Second, func() bool { return !app.Find("usage-reporting-switch").Props.Disabled })
	app.Press("usage-reporting-switch")
	app.WaitUntil(5*time.Second, func() bool {
		mu.Lock()
		defer mu.Unlock()
		return len(posts) > 0
	})
	mu.Lock()
	defer mu.Unlock()
	if got, _ := posts[0].(map[string]any); len(posts) != 1 || got["revision"] != "2" {
		t.Fatalf("posts %v, want one with revision \"2\"", posts)
	}
}
