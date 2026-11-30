// Package aitest runs a page of the AI and expression work (ai, mcp, chat, expression and their shared providers controls) as the shell shows it, over the in-memory core of rusttest, for their behaviour tests.
package aitest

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
	"msime/settings-nsgo/internal/platform"
	"msime/settings-nsgo/internal/prefs"
	"msime/settings-nsgo/internal/rust"
	"msime/settings-nsgo/internal/rust/rusttest"
	"msime/settings-nsgo/internal/shell"
)

// Dir is the preferences directory the core serves.
const Dir = "/prefs"

// Shell is a platform shell that records what pages ask of it; it can open URLs when CanURL is set.
type Shell struct {
	CanURL bool
	mu     sync.Mutex
	urls   []string
}

func (s *Shell) Can(c platform.Capability) bool              { return c == platform.CanOpenURL && s.CanURL }
func (s *Shell) OpenPanel(context.Context, string) error     { return platform.ErrUnavailable }
func (s *Shell) OpenLegacy(context.Context, string) error    { return platform.ErrUnavailable }
func (s *Shell) OpenDirectory(context.Context, string) error { return platform.ErrUnavailable }
func (s *Shell) CallNative(context.Context, string, any) (any, error) {
	return nil, platform.ErrUnavailable
}

// OpenURL records u.
func (s *Shell) OpenURL(_ context.Context, u string) error {
	if !s.CanURL {
		return platform.ErrUnavailable
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.urls = append(s.urls, u)
	return nil
}

// URLs are the URLs opened so far.
func (s *Shell) URLs() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.urls...)
}

// Setup prepares the core and the host before the page starts.
type Setup struct {
	Platform string
	Doc      map[string]any
	// Host are settings.host_capabilities' members.
	Host map[string]any
	// HostOptions is the HostOptions document's path the app was launched with; Route the launch route.
	HostOptions string
	Route       hostenv.Route
	// AccountDirectory, or SessionStore on phones, is where the account session lives.
	AccountDirectory string
	SessionStore     uint64
	Shell            *Shell
	// Core registers further methods.
	Core func(c *rusttest.Core)
	// Transport, when set, is what the client calls instead of the core itself.
	Transport func(c *rusttest.Core) rust.Transport
}

// Fixture is a running page.
type Fixture struct {
	T     *testing.T
	App   *nsgotest.App
	Core  *rusttest.Core
	Prefs *rusttest.Preferences
	Store *prefs.Store
	Shell *Shell
}

// Start runs view as the shell shows it.
func Start(t *testing.T, s Setup, view func(cx *core.Scope) core.Node) *Fixture {
	t.Helper()
	if s.Platform == "" {
		s.Platform = hostenv.PlatformMacOS
	}
	f := &Fixture{T: t, Core: rusttest.New(rusttest.Options{Platform: s.Platform}), Shell: s.Shell}
	if f.Shell == nil {
		f.Shell = &Shell{}
	}
	if s.Doc == nil {
		s.Doc = map[string]any{}
	}
	mobile := hostenv.IsMobile(s.Platform)
	if mobile {
		f.Prefs = f.Core.ServePhonePreferences(Dir, s.Doc)
	} else {
		f.Prefs = f.Core.ServePreferences(Dir, s.Doc)
	}
	if s.Core != nil {
		s.Core(f.Core)
	}
	host := map[string]json.RawMessage{}
	for k, v := range s.Host {
		raw, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		host[k] = raw
	}
	idiom := core.IdiomDesktop
	if mobile {
		idiom = core.IdiomPhone
	}
	var tr rust.Transport = f.Core
	if s.Transport != nil {
		tr = s.Transport(f.Core)
	}
	f.App = nsgotest.Start(t, func(cx *core.Scope) core.Node {
		client, err := rust.NewClient(context.Background(), tr, rust.Options{Graph: cx, PollWait: 200 * time.Millisecond})
		if err != nil {
			t.Fatalf("NewClient: %v", err)
		}
		cx.Cleanup(func() { _ = client.Close() })
		f.Store = prefs.Open(cx, client, Dir)
		shell.Provide(cx, shell.Deps{
			Env: hostenv.Env{Platform: s.Platform, Mobile: mobile, HostOptions: s.HostOptions, Route: s.Route, SessionStore: s.SessionStore,
				PreferencesDirectory: Dir},
			Paths:  hostenv.Paths{PreferencesDirectory: Dir, AccountDirectory: s.AccountDirectory},
			Client: client,
			Prefs:  f.Store,
			Caps:   caps.Caps{Platform: s.Platform, Mobile: mobile, Host: host, Shell: f.Shell},
			Shell:  f.Shell,
		})
		return core.View{Style: core.Style{Padding: core.All(16), Gap: 12}, Children: []core.Node{
			prefs.StatusBanner(cx, f.Store),
			view(cx),
		}}
	}, nsgotest.Environment(core.Environment{Locale: "zh-Hans", Idiom: idiom}), nsgotest.Size(900, 3200))
	f.App.WaitUntil(5*time.Second, func() bool { return f.Store.State() == prefs.Ready })
	return f
}

// Saved waits until the document's member at path is want, as JSON compares it.
func (f *Fixture) Saved(path string, want any) {
	f.T.Helper()
	wantJSON := JSON(f.T, want)
	f.App.WaitUntil(5*time.Second, func() bool { return JSON(f.T, f.Prefs.Get(path)) == wantJSON })
}

// JSON is v as compact JSON.
func JSON(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// Choose opens the select with test id and chooses the option labelled label.
func (f *Fixture) Choose(id, label string) {
	f.T.Helper()
	f.App.Press(id)
	f.App.Press(`role:option "` + label + `"`)
}

// WaitText waits until the view with test id says something containing want.
func (f *Fixture) WaitText(id, want string) {
	f.T.Helper()
	f.App.WaitUntil(5*time.Second, func() bool { return f.App.Exists(id) && strings.Contains(f.App.Find(id).Text, want) })
}

// Params decodes the params of the last call to method.
func (f *Fixture) Params(method string, out any) bool {
	f.T.Helper()
	calls := f.Core.CallsTo(method)
	if len(calls) == 0 {
		return false
	}
	if err := json.Unmarshal(calls[len(calls)-1].Params, out); err != nil {
		f.T.Fatal(err)
	}
	return true
}

// WaitCall waits until method was called at least n times.
func (f *Fixture) WaitCall(method string, n int) {
	f.T.Helper()
	f.App.WaitUntil(5*time.Second, func() bool { return len(f.Core.CallsTo(method)) >= n })
}

// Text is a Buf method of one text argument, as table.rs describes such builtins.
func Text(name, arg string) rust.Method {
	return rust.Method{Name: name, Shape: "buf", Args: []rust.Arg{{Name: arg, Enc: rust.EncText}}, Ret: "envelope", Job: rust.JobNever}
}

// JSONMethod is a Buf method of one JSON request.
func JSONMethod(name, job string) rust.Method {
	return rust.Method{Name: name, Shape: "buf", Args: []rust.Arg{{Name: "request", Enc: rust.EncJSON}}, Ret: "envelope", Job: job}
}

// Void is a method without params.
func Void(name string) rust.Method {
	return rust.Method{Name: name, Shape: "void", Ret: "envelope", Job: rust.JobNever}
}

// Ext is an extension method with free-form params, as the cancellable checks are.
func Ext(name, job string) rust.Method {
	return rust.Method{Name: name, Shape: "multi", Ret: "envelope", Job: job}
}
