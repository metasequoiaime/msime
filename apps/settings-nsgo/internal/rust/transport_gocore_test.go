package rust

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"

	"msime/core/router"
	"msime/core/svc"
	"msime/core/wire"
	"msime/settings-nsgo/internal/hostenv"
)

// loopPoster runs posted functions one at a time on a goroutine of its own, the graph goroutine of these tests.
type loopPoster struct {
	ch   chan func()
	stop chan struct{}
}

func newLoopPoster(t *testing.T) *loopPoster {
	p := &loopPoster{ch: make(chan func(), 1024), stop: make(chan struct{})}
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			select {
			case fn := <-p.ch:
				fn()
			case <-p.stop:
				return
			}
		}
	}()
	t.Cleanup(func() {
		close(p.stop)
		<-done
	})
	return p
}

func (p *loopPoster) Post(fn func()) {
	select {
	case p.ch <- fn:
	case <-p.stop:
	}
}

// initTransport and sendTransport add the optional abilities to a wire.Core standing in for the Rust core.
type initTransport struct {
	*wire.Core
	inits chan []byte
}

func (t initTransport) Init(_ context.Context, params []byte) ([]byte, error) {
	t.inits <- params
	return []byte(`{"ok":true,"value":null}`), nil
}

type sendTransport struct {
	*wire.Core
	sent chan string
}

func (t sendTransport) Send(method string, _ []byte) { t.sent <- method }

type initSendTransport struct {
	initTransport
	sent chan string
}

func (t initSendTransport) Send(method string, _ []byte) { t.sent <- method }

func TestRoutedKeepsExactlyTheFallbacksAbilities(t *testing.T) {
	t.Setenv(router.EnvRoute, "events.unwatch=rust")
	inits, sent := make(chan []byte, 1), make(chan string, 1)
	cases := []struct {
		name      string
		fallback  Transport
		init, snd bool
	}{
		{"plain", wire.New(wire.Options{}), false, false},
		{"init", initTransport{wire.New(wire.Options{}), inits}, true, false},
		{"send", sendTransport{wire.New(wire.Options{}), sent}, false, true},
		{"both", initSendTransport{initTransport{wire.New(wire.Options{}), inits}, sent}, true, true},
	}
	for _, tc := range cases {
		tr, err := routed(tc.fallback, gocoreSetup{})
		if err != nil {
			t.Fatal(err)
		}
		in, hasInit := tr.(initializer)
		s, hasSend := tr.(graphSender)
		if hasInit != tc.init || hasSend != tc.snd {
			t.Errorf("%s: initializer %v, graphSender %v; want %v, %v", tc.name, hasInit, hasSend, tc.init, tc.snd)
		}
		if hasInit {
			if _, err := in.Init(context.Background(), []byte(`{"platform":"macos"}`)); err != nil {
				t.Fatal(err)
			}
			if got := string(<-inits); got != `{"platform":"macos"}` {
				t.Errorf("%s: Init reached the fallback with %s", tc.name, got)
			}
		}
		if hasSend {
			s.Send("events.unwatch", []byte(`{"watch":1}`))
			select {
			case got := <-sent:
				if got != "events.unwatch" {
					t.Errorf("%s: Send reached the fallback as %s", tc.name, got)
				}
			default:
				t.Errorf("%s: Send did not reach the fallback", tc.name)
			}
		}
		_ = tr.Close()
	}
}

func TestRoutedRefusesABrokenRouteAndClosesTheFallback(t *testing.T) {
	t.Setenv(router.EnvRoute, "test.unregistered_method=go")
	rustCore := wire.New(wire.Options{})
	if _, err := routed(rustCore, gocoreSetup{}); err == nil {
		t.Fatal("a go route without a Go handler was accepted")
	}
	if _, err := rustCore.Call(context.Background(), "dispatch.describe", nil); err != wire.ErrClosed {
		t.Fatalf("the fallback was left open: %v", err)
	}
}

// TestClientOverTheRouter 用仍由 Rust 回答的 echo/stream 合成调用验证客户端：进度、增量、事件和宿主调用保持原行为，其它方法遵循当前正式默认路由。
func TestClientOverTheRouter(t *testing.T) {
	rustCore := wire.New(wire.Options{Platform: "test"})
	rustCore.Handle(wire.Method{Name: "echo"}, func(_ context.Context, p json.RawMessage) (any, error) { return p, nil })
	rustCore.HandleJob(wire.Method{Name: "stream"}, func(j *wire.Job, _ json.RawMessage) (any, error) {
		j.Progress(map[string]int{"done": 1})
		j.Delta("he")
		j.Delta("llo")
		return "streamed", nil
	})
	rustCore.Emit("stale", 1) // from before the client: never delivered to it
	tr, err := routed(rustCore, gocoreSetup{})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	c, err := NewClient(ctx, tr, Options{Graph: newLoopPoster(t), PollWait: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if d := c.Describe(); d.ABI != WantABI || d.Platform != "test" || !c.Has("echo") || !c.Has("stream") {
		t.Fatalf("describe = %+v", d)
	}
	var echoed string
	if err := c.Call(ctx, "echo", "hi", &echoed); err != nil || echoed != "hi" {
		t.Fatalf("echo = %q, %v", echoed, err)
	}

	events := make(chan Event, 16)
	stopStale := c.On("stale", func(ev Event) { events <- ev })
	defer stopStale()
	stopChanged := c.On(EventPreferencesChanged, func(ev Event) { events <- ev })
	defer stopChanged()
	rustCore.Emit(EventPreferencesChanged, map[string]int{"revision": 3})
	select {
	case ev := <-events:
		if ev.Type != EventPreferencesChanged || string(ev.Data) != `{"revision":3}` {
			t.Fatalf("event = %+v", ev)
		}
	case <-ctx.Done():
		t.Fatal("a Rust event never reached the client")
	}

	j, err := c.Start(ctx, "stream", nil)
	if err != nil {
		t.Fatal(err)
	}
	if j.ID&router.GoTag != 0 {
		t.Fatalf("a Rust job got the Go tag: %d", j.ID)
	}
	var out string
	if err := j.Wait(ctx, &out); err != nil || out != "streamed" {
		t.Fatalf("job = %q, %v", out, err)
	}
	j.mu.Lock()
	text := j.text.String()
	j.mu.Unlock()
	if text != "hello" {
		t.Fatalf("job text = %q", text)
	}

	var mu sync.Mutex
	var opened string
	c.ServeHost("open_url", func(_ context.Context, data json.RawMessage) (any, error) {
		mu.Lock()
		opened = string(data)
		mu.Unlock()
		return "ok", nil
	})
	for !rustCore.Serves("open_url") {
		if ctx.Err() != nil {
			t.Fatal("host.serve never reached the Rust core")
		}
		time.Sleep(time.Millisecond)
	}
	got, err := rustCore.HostCall(ctx, "open_url", map[string]string{"url": "https://example.invalid"}, 10*time.Second)
	if err != nil || string(got) != `"ok"` {
		t.Fatalf("Rust host call = %s, %v", got, err)
	}
	mu.Lock()
	if opened != `{"url":"https://example.invalid"}` {
		t.Fatalf("host op data = %s", opened)
	}
	mu.Unlock()
	select {
	case ev := <-events:
		t.Fatalf("unexpected event %+v (the stale event must not replay)", ev)
	default:
	}
	if err := c.Close(); err != nil {
		t.Fatal(err)
	}
	if rustCore.Serves("open_url") {
		t.Fatal("Close did not withdraw the host op from the Rust core")
	}
}

// TestOpenUsesExternalBridgeDescriptor 验证外部 bridge 的描述和调用由同一个进程负责。
func TestOpenUsesExternalBridgeDescriptor(t *testing.T) {
	t.Setenv("RUSTTEST_ACT_AS_BRIDGE", "1")
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	p := newLoopPoster(t)
	root := core.NewRoot(core.RootOptions{Post: p.Post})
	t.Cleanup(root.Dispose)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	c, err := open(ctx, root, hostenv.Env{Bridge: exe, Platform: hostenv.PlatformLinux}, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if c.Has("settings.builtin_shuangpin_table") {
		t.Fatal("the client added a local method to the bridge descriptor")
	}
	var s string
	if err := c.Call(ctx, "echo", "external bridge", &s); err != nil || s != "external bridge" {
		t.Fatalf("echo = %q, %v", s, err)
	}
}

// gocoreLibrary stands in for libmsime_settings_host: a wire.Core answering the calls, with msime_settings_host_init recorded. Every call and the init are logged in order, and the init notes whether svc.Init had already recorded its params.
type gocoreLibrary struct {
	*wire.Core
	mu       sync.Mutex
	log      []string
	initWith []byte
	goParams bool // svc.Params held params when the library's init ran
	initErr  []byte
}

func (l *gocoreLibrary) Init(_ context.Context, params []byte) ([]byte, error) {
	_, ok := svc.Params()
	l.mu.Lock()
	defer l.mu.Unlock()
	l.log = append(l.log, "init")
	l.initWith = append([]byte(nil), params...)
	l.goParams = ok
	if l.initErr != nil {
		return l.initErr, nil
	}
	return []byte(`{"ok":true,"value":{"platform":"macos","settings_host":1}}`), nil
}

func (l *gocoreLibrary) Call(ctx context.Context, method string, params []byte) ([]byte, error) {
	l.mu.Lock()
	l.log = append(l.log, method)
	l.mu.Unlock()
	return l.Core.Call(ctx, method, params)
}

func (l *gocoreLibrary) calls() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return slices.Clone(l.log)
}

// gocoreRouterOf returns the router a routed transport stands on.
func gocoreRouterOf(t *testing.T, tr Transport) *router.Router {
	t.Helper()
	switch x := tr.(type) {
	case routedTransport:
		return x.r
	case routedInit:
		return x.r
	case routedSender:
		return x.r
	case routedInitSender:
		return x.r
	}
	t.Fatalf("transport %T is not routed", tr)
	return nil
}

func gocoreCtx(t *testing.T) context.Context {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	t.Cleanup(cancel)
	return ctx
}

// TestGocoreOpenInitializesTheGoCoreBeforeTheLibraryAndEveryCall opens over a library that needs msime_settings_host_init: svc.Init runs first with the request the library then gets, the library's init precedes every routed call, and dispatch.describe reports the identity svc.Init recorded.
func TestGocoreOpenInitializesTheGoCoreBeforeTheLibraryAndEveryCall(t *testing.T) {
	t.Setenv(router.EnvRoute, "")
	lib := &gocoreLibrary{Core: wire.New(wire.Options{Platform: "test"})}
	env := hostenv.Env{Platform: hostenv.CurrentPlatform(), HostOptions: "/nonexistent/host-options.toml"}
	c, err := gocoreOpen(gocoreCtx(t), newLoopPoster(t), env, 0, lib)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	want, err := gocoreInitParams(env)
	if err != nil {
		t.Fatal(err)
	}
	lib.mu.Lock()
	initWith, goParams := string(lib.initWith), lib.goParams
	lib.mu.Unlock()
	if initWith != string(want) {
		t.Errorf("the library's init got %s, want %s", initWith, want)
	}
	if !goParams {
		t.Error("the library's init ran before svc.Init recorded its params")
	}
	p, ok := svc.Params()
	if !ok || p.Platform.AsStr() != env.Platform || p.HostOptionsPath != env.HostOptions || p.Edition != nil {
		t.Errorf("svc.Params = %+v, %v", p, ok)
	}
	if calls := lib.calls(); len(calls) == 0 || calls[0] != "init" || slices.Index(calls[1:], "init") >= 0 {
		t.Errorf("the library saw %v; want its init once, before every call", calls)
	}
	d := c.Describe()
	if d.Platform != env.Platform || d.SettingsHost == nil || *d.SettingsHost != svc.SettingsHostABI {
		t.Errorf("describe reports platform %q, settings_host %v; want svc's identity", d.Platform, d.SettingsHost)
	}
	r := gocoreRouterOf(t, c.t)
	for name, route := range router.Generated() {
		want := route.On(runtime.GOOS)
		if st := r.State(name); st != want {
			t.Errorf("%s routes %s, want phase default %s", name, st, want)
		}
	}
}

// TestGocoreOpenRefusesAnInvalidInitAsTheLibraryDoes: a request svc.Init refuses never reaches the library, closes the transport and fails open with the error the library's own refusal of it gives.
func TestGocoreOpenRefusesAnInvalidInitAsTheLibraryDoes(t *testing.T) {
	other := hostenv.PlatformWindows
	if hostenv.CurrentPlatform() == hostenv.PlatformWindows {
		other = hostenv.PlatformLinux
	}
	for _, env := range []hostenv.Env{
		{Platform: other},
		{Platform: "plan9"},
		{Platform: hostenv.CurrentPlatform(), HostOptions: "relative/host-options.toml"},
		{Platform: hostenv.CurrentPlatform(), Edition: "no-such-edition"},
	} {
		params, err := gocoreInitParams(env)
		if err != nil {
			t.Fatal(err)
		}
		refusal := svc.Init(params)
		// The library answers the same refusal for the same request; initHost reports it as open always has.
		libErr := initHost(context.Background(), &gocoreLibrary{Core: wire.New(wire.Options{}), initErr: refusal}, params)
		lib := &gocoreLibrary{Core: wire.New(wire.Options{})}
		_, err = gocoreOpen(gocoreCtx(t), newLoopPoster(t), env, 0, lib)
		if err == nil || libErr == nil {
			t.Fatalf("%+v: open = %v, the library's refusal = %v; want both to fail", env, err, libErr)
		}
		if err.Error() != libErr.Error() {
			t.Errorf("%+v: open fails with %q, the library's refusal with %q", env, err, libErr)
		}
		var e *Error
		if !errors.As(err, &e) || e.Code != wire.CodeInvalidParams {
			t.Errorf("%+v: open fails with %v, want a %s *Error", env, err, wire.CodeInvalidParams)
		}
		if calls := lib.calls(); len(calls) != 0 {
			t.Errorf("%+v: the library saw %v after svc.Init refused", env, calls)
		}
		if _, err := lib.Core.Call(context.Background(), "dispatch.describe", nil); err != wire.ErrClosed {
			t.Errorf("%+v: the transport was left open: %v", env, err)
		}
	}
}

// TestGocoreOpenReportsTheLibrarysOwnInitFailure: when svc.Init accepts the request and the library refuses it, open fails with the library's error and closes the transport.
func TestGocoreOpenReportsTheLibrarysOwnInitFailure(t *testing.T) {
	lib := &gocoreLibrary{Core: wire.New(wire.Options{}), initErr: []byte(`{"ok":false,"error":"settings_host_unavailable"}`)}
	_, err := gocoreOpen(gocoreCtx(t), newLoopPoster(t), hostenv.Env{Platform: hostenv.CurrentPlatform()}, 0, lib)
	if !IsCode(err, "settings_host_unavailable") || !strings.HasPrefix(err.Error(), "rust: msime_settings_host_init: ") {
		t.Fatalf("open = %v", err)
	}
	if _, err := lib.Core.Call(context.Background(), "dispatch.describe", nil); err != wire.ErrClosed {
		t.Fatalf("the transport was left open: %v", err)
	}
}

// TestGocoreOpenWithoutInitLeavesTheIdentityToTheRustCore 验证无 init 能力的传输仍由 Rust 决定描述身份，不泄漏进程内另一客户端的 svc.Init；路由遵循当前 GOOS 的正式默认。
func TestGocoreOpenWithoutInitLeavesTheIdentityToTheRustCore(t *testing.T) {
	t.Setenv(router.EnvRoute, "")
	if env := svc.Init([]byte(`{"platform":"` + hostenv.CurrentPlatform() + `"}`)); !strings.HasPrefix(string(env), `{"ok":true`) {
		t.Fatalf("svc.Init = %s", env)
	}
	rustCore := wire.New(wire.Options{Platform: "test"})
	c, err := gocoreOpen(gocoreCtx(t), newLoopPoster(t), hostenv.Env{Platform: hostenv.PlatformAndroid}, 0, rustCore)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if d := c.Describe(); d.Platform != "test" || d.SettingsHost != nil {
		t.Fatalf("describe reports platform %q, settings_host %v; want the Rust core's", d.Platform, d.SettingsHost)
	}
	r := gocoreRouterOf(t, c.t)
	for name, route := range router.Generated() {
		want := route.On(runtime.GOOS)
		if st := r.State(name); st != want {
			t.Errorf("%s routes %s, want phase default %s", name, st, want)
		}
	}
}

func TestGocoreSetupForPicksTheHookScopeByFallback(t *testing.T) {
	for _, tc := range []struct {
		name        string
		initializes bool
		want        gocoreSetup
	}{
		{"desktop library", true, gocoreSetup{initialized: true, rustHooks: true}},
		{"mobile transport", false, gocoreSetup{}},
	} {
		got := gocoreSetupFor(tc.initializes)
		if got.initialized != tc.want.initialized || got.rustHooks != tc.want.rustHooks || got.dictionaryValidationEngine != nil || got.wubiCodesEngine != nil || got.personalDictionaryEngine != nil || got.maintenance != nil {
			t.Errorf("%s: setup = %+v, want initialized=%t rustHooks=%t and no runtime providers", tc.name, got, tc.want.initialized, tc.want.rustHooks)
		}
	}
}

func TestGocoreHookScopesMakeEveryHookGoRoutedOverTheSettingsHost(t *testing.T) {
	fn := func(_ context.Context, _ string, _, envelope []byte) []byte { return envelope }
	hooks := []router.Hook{{Method: "a", Scope: router.Always, Fn: fn}, {Method: "b", Scope: router.GoRouted, Fn: fn}}
	for i, h := range gocoreHookScopes(hooks, true) {
		if h.Scope != router.GoRouted || h.Method != hooks[i].Method || h.Fn == nil {
			t.Errorf("over the settings host hook %d = %+v, want %s GoRouted", i, h, hooks[i].Method)
		}
	}
	if hooks[0].Scope != router.Always {
		t.Error("gocoreHookScopes changed the areas' hooks in place")
	}
	for i, h := range gocoreHookScopes(hooks, false) {
		if h.Scope != hooks[i].Scope {
			t.Errorf("elsewhere hook %d has scope %d, want the declared %d", i, h.Scope, hooks[i].Scope)
		}
	}
}

// TestGocoreOptionsServeTheGoAreas: the router options carry svc's registration with the Rust caller, and the identity only after this client's svc.Init.
func TestGocoreOptionsServeTheGoAreas(t *testing.T) {
	if env := svc.Init([]byte(`{"platform":"` + hostenv.CurrentPlatform() + `"}`)); !strings.HasPrefix(string(env), `{"ok":true`) {
		t.Fatalf("svc.Init = %s", env)
	}
	for _, setup := range []gocoreSetup{{}, {rustHooks: true}, {initialized: true}, {initialized: true, rustHooks: true}} {
		opts := gocoreOptions(setup)
		if opts.RegisterWithRust == nil {
			t.Errorf("%+v: no RegisterWithRust", setup)
		}
		if got := opts.Identity != nil; got != setup.initialized {
			t.Errorf("%+v: identity %+v", setup, opts.Identity)
		}
		if opts.Identity != nil && (opts.Identity.Platform != hostenv.CurrentPlatform() || opts.Identity.SettingsHost == nil || *opts.Identity.SettingsHost != svc.SettingsHostABI) {
			t.Errorf("%+v: identity %+v", setup, *opts.Identity)
		}
	}
}
