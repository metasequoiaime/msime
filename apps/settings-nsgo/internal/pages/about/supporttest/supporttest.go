// Package supporttest runs one of the support pages (about, feedback, help, usage reporting, download, developer) as the shell shows it, over an in-memory core and a platform shell that records what the page asks of the OS instead of doing it. Only _test.go files import it.
package supporttest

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
	"msime/settings-nsgo/internal/platform"
	"msime/settings-nsgo/internal/prefs"
	"msime/settings-nsgo/internal/rust"
	"msime/settings-nsgo/internal/rust/rusttest"
	"msime/settings-nsgo/internal/shell"
)

// Directories the fixture's host reports.
const (
	PreferencesDirectory = "/prefs"
	StateDirectory       = "/state"
)

// Shell records the requests that leave the app.
type Shell struct {
	CanDo map[platform.Capability]bool
	// Fail makes every request fail with it.
	Fail error

	mu       sync.Mutex
	urls     []string
	legacy   []string
	folders  []string
	native   []string
	panels   []string
	nativeFn func(name string, data any) (any, error)
}

func (s *Shell) Can(c platform.Capability) bool { return s.CanDo[c] }

func (s *Shell) record(list *[]string, v string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	*list = append(*list, v)
	return s.Fail
}

func (s *Shell) OpenPanel(_ context.Context, surface string) error {
	return s.record(&s.panels, surface)
}
func (s *Shell) OpenLegacy(_ context.Context, route string) error { return s.record(&s.legacy, route) }
func (s *Shell) OpenURL(_ context.Context, u string) error        { return s.record(&s.urls, u) }
func (s *Shell) OpenDirectory(_ context.Context, p string) error  { return s.record(&s.folders, p) }
func (s *Shell) CallNative(_ context.Context, name string, data any) (any, error) {
	if err := s.record(&s.native, name); err != nil {
		return nil, err
	}
	s.mu.Lock()
	fn := s.nativeFn
	s.mu.Unlock()
	if fn != nil {
		return fn(name, data)
	}
	return nil, nil
}

// OnNative answers native calls with fn.
func (s *Shell) OnNative(fn func(name string, data any) (any, error)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.nativeFn = fn
}

func (s *Shell) seen(list *[]string) []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), *list...)
}

// URLs, Legacy, Folders and Native are what the page opened, oldest first.
func (s *Shell) URLs() []string    { return s.seen(&s.urls) }
func (s *Shell) Legacy() []string  { return s.seen(&s.legacy) }
func (s *Shell) Folders() []string { return s.seen(&s.folders) }
func (s *Shell) Native() []string  { return s.seen(&s.native) }

// Options say what host the page runs in.
type Options struct {
	Platform string
	Can      []platform.Capability
	// Host is settings.host_capabilities' value beyond the platform.
	Host map[string]any
	// Preferences is the preferences document; nil serves none, so the page has no store.
	Preferences map[string]any
	// Version is support.app_info's version; "" leaves the method out.
	Version     string
	ReleaseDate string
	// AccountDirectory is the desktop's account directory (settings.host_paths); "" names none.
	AccountDirectory string
	// Size is the window; 720 x 900 when zero.
	Width, Height core.Points
	// AppOptions are more nsgotest options.
	AppOptions []nsgotest.Option
}

// Fixture is the running page.
type Fixture struct {
	App   *nsgotest.App
	Core  *rusttest.Core
	Prefs *rusttest.Preferences
	Shell *Shell
	Store *prefs.Store
	Caps  caps.Caps
}

// Start serves what the test registered on the core in prepare and runs page as the shell would show it on opts.Platform.
func Start(t *testing.T, opts Options, prepare func(*rusttest.Core), page func(cx *core.Scope) core.Node) *Fixture {
	t.Helper()
	f := &Fixture{Core: rusttest.New(rusttest.Options{Platform: opts.Platform}), Shell: &Shell{CanDo: map[platform.Capability]bool{}}}
	for _, c := range opts.Can {
		f.Shell.CanDo[c] = true
	}
	if opts.Version != "" {
		f.Core.Handle(rust.Method{Name: "support.app_info", Shape: "void", Ret: "envelope"}, func(json.RawMessage) (any, error) {
			var date any
			if opts.ReleaseDate != "" {
				date = opts.ReleaseDate
			}
			return map[string]any{"version": opts.Version, "release_date": date}, nil
		})
	}
	if opts.Preferences != nil {
		if hostenv.IsMobile(opts.Platform) {
			f.Prefs = f.Core.ServePhonePreferences(PreferencesDirectory, opts.Preferences)
		} else {
			f.Prefs = f.Core.ServePreferences(PreferencesDirectory, opts.Preferences)
		}
	}
	if prepare != nil {
		prepare(f.Core)
	}
	host := map[string]json.RawMessage{"platform": mustJSON(opts.Platform)}
	for k, v := range opts.Host {
		host[k] = mustJSON(v)
	}
	mobile := hostenv.IsMobile(opts.Platform)
	f.Caps = caps.Caps{Platform: opts.Platform, Mobile: mobile, Host: host, Shell: f.Shell}
	idiom := core.IdiomDesktop
	if mobile {
		idiom = core.IdiomPhone
	}
	w, h := opts.Width, opts.Height
	if w == 0 {
		w, h = 720, 900
	}
	appOptions := append([]nsgotest.Option{nsgotest.Environment(core.Environment{Locale: "zh-Hans", Idiom: idiom}), nsgotest.Size(w, h)}, opts.AppOptions...)
	f.App = nsgotest.Start(t, func(cx *core.Scope) core.Node {
		client, err := rust.NewClient(context.Background(), f.Core, rust.Options{Graph: cx, PollWait: 200 * time.Millisecond})
		if err != nil {
			t.Fatalf("NewClient: %v", err)
		}
		cx.Cleanup(func() { _ = client.Close() })
		if opts.Preferences != nil {
			f.Store = prefs.Open(cx, client, PreferencesDirectory)
		}
		shell.Provide(cx, shell.Deps{
			Env:    hostenv.Env{Platform: opts.Platform, Mobile: mobile},
			Paths:  hostenv.Paths{PreferencesDirectory: PreferencesDirectory, StateDirectory: StateDirectory, AccountDirectory: opts.AccountDirectory},
			Client: client,
			Prefs:  f.Store,
			Caps:   f.Caps,
			Shell:  f.Shell,
		})
		return core.View{Style: core.Style{Padding: core.All(16), Gap: 12}, Children: []core.Node{page(cx)}}
	}, appOptions...)
	if f.Store != nil {
		f.App.WaitUntil(5*time.Second, func() bool { return f.Store.State() == prefs.Ready })
	}
	return f
}

// Describe is the core's dispatch.describe.
func (f *Fixture) Describe(t *testing.T) rust.Describe {
	t.Helper()
	raw, err := f.Core.Call(context.Background(), "dispatch.describe", nil)
	if err != nil {
		t.Fatal(err)
	}
	var env struct {
		Value rust.Describe `json:"value"`
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		t.Fatal(err)
	}
	return env.Value
}

// Params decodes the params of the n-th call of method into out.
func (f *Fixture) Params(t *testing.T, method string, n int, out any) {
	t.Helper()
	calls := f.Core.CallsTo(method)
	if len(calls) <= n {
		t.Fatalf("%d calls of %s, want more than %d", len(calls), method, n)
	}
	if err := json.Unmarshal(calls[n].Params, out); err != nil {
		t.Fatalf("%s params %s: %v", method, calls[n].Params, err)
	}
}

func mustJSON(v any) json.RawMessage {
	raw, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return raw
}

// Text is the text of the view id names, "" while there is none.
func (f *Fixture) Text(id string) string {
	if !f.App.Exists(id) {
		return ""
	}
	return f.App.Find(id).Text
}

// WaitText waits until the view id names reads want.
func (f *Fixture) WaitText(t *testing.T, id, want string) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for f.Text(id) != want {
		if time.Now().After(deadline) {
			t.Fatalf("%s reads %q, want %q", id, f.Text(id), want)
		}
		f.App.WaitUntil(100*time.Millisecond, func() bool { return true })
	}
}
