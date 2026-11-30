package habits_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"msime/settings-nsgo/internal/caps"
	"msime/settings-nsgo/internal/hostenv"
	"msime/settings-nsgo/internal/pages/input/habits"
	"msime/settings-nsgo/internal/platform"
	"msime/settings-nsgo/internal/prefs"
	"msime/settings-nsgo/internal/rust"
	"msime/settings-nsgo/internal/rust/rusttest"
	"msime/settings-nsgo/internal/shell"
)

func TestMain(m *testing.M) { nsgotest.Main(m) }

const dir = "/prefs"

// noShell is a platform shell that can do nothing; the tabs never leave the app.
type noShell struct{}

func (noShell) Can(platform.Capability) bool                { return false }
func (noShell) OpenPanel(context.Context, string) error     { return platform.ErrUnavailable }
func (noShell) OpenLegacy(context.Context, string) error    { return platform.ErrUnavailable }
func (noShell) OpenURL(context.Context, string) error       { return platform.ErrUnavailable }
func (noShell) OpenDirectory(context.Context, string) error { return platform.ErrUnavailable }
func (noShell) CallNative(context.Context, string, any) (any, error) {
	return nil, platform.ErrUnavailable
}

type fixture struct {
	t     *testing.T
	app   *nsgotest.App
	core  *rusttest.Core
	prefs *rusttest.Preferences
	store *prefs.Store
}

// setup prepares a fixture's core before the app starts: its preferences document and host capabilities.
type setup struct {
	platform string
	doc      map[string]any
	host     map[string]any
	// hostOptions is the HostOptions document's path the app was launched with.
	hostOptions string
	// core registers further methods.
	core func(c *rusttest.Core)
	// transport, when set, is what the client calls instead of the core itself.
	transport func(c *rusttest.Core) rust.Transport
}

// start runs view (a tab, or the whole input page) as the shell shows it, over an in-memory core.
func start(t *testing.T, s setup, view func(cx *core.Scope) core.Node) *fixture {
	t.Helper()
	f := &fixture{t: t, core: rusttest.New(rusttest.Options{Platform: s.platform})}
	if s.doc == nil {
		s.doc = map[string]any{}
	}
	f.prefs = f.core.ServePreferences(dir, s.doc)
	if s.core != nil {
		s.core(f.core)
	}
	host := map[string]json.RawMessage{}
	for k, v := range s.host {
		raw, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		host[k] = raw
	}
	mobile := hostenv.IsMobile(s.platform)
	idiom := core.IdiomDesktop
	if mobile {
		idiom = core.IdiomPhone
	}
	var tr rust.Transport = f.core
	if s.transport != nil {
		tr = s.transport(f.core)
	}
	f.app = nsgotest.Start(t, func(cx *core.Scope) core.Node {
		client, err := rust.NewClient(context.Background(), tr, rust.Options{Graph: cx, PollWait: 200 * time.Millisecond})
		if err != nil {
			t.Fatalf("NewClient: %v", err)
		}
		cx.Cleanup(func() { _ = client.Close() })
		f.store = prefs.Open(cx, client, dir)
		shell.Provide(cx, shell.Deps{
			Env:    hostenv.Env{Platform: s.platform, Mobile: mobile, HostOptions: s.hostOptions},
			Paths:  hostenv.Paths{PreferencesDirectory: dir},
			Client: client,
			Prefs:  f.store,
			Caps:   caps.Caps{Platform: s.platform, Mobile: mobile, Host: host, Shell: noShell{}},
			Shell:  noShell{},
		})
		return core.View{Style: core.Style{Padding: core.All(16), Gap: 12}, Children: []core.Node{
			prefs.StatusBanner(cx, f.store),
			view(cx),
		}}
	}, nsgotest.Environment(core.Environment{Locale: "zh-Hans", Idiom: idiom}), nsgotest.Size(900, 2400))
	f.app.WaitUntil(5*time.Second, func() bool { return f.store.State() == prefs.Ready })
	// Another process's write reaches the store through its watch, which the store asks for on a goroutine: a test's prefs.Write before it is in place is never heard.
	f.app.WaitUntil(5*time.Second, func() bool { return len(f.core.Watched()) == 1 })
	return f
}

// packList is input.resource_packs as host-api describes it.
var packList = rust.Method{Name: habits.MethodResourcePacks, Shape: "multi", Args: []rust.Arg{{Name: "state_root", Enc: rust.EncText},
	{Name: "edition", Enc: rust.EncOptText}, {Name: "host_options_path", Enc: rust.EncOptText}}}

// saved waits until the document's member at path is want, as JSON compares it.
func (f *fixture) saved(path string, want any) {
	f.t.Helper()
	wantJSON := mustJSON(f.t, want)
	f.app.WaitUntil(5*time.Second, func() bool { return mustJSON(f.t, f.prefs.Get(path)) == wantJSON })
}

func mustJSON(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// chooseOption opens the select with test id and chooses the option labelled label.
func (f *fixture) chooseOption(id, label string) {
	f.t.Helper()
	f.app.Press(id)
	f.app.Press(`role:option "` + label + `"`)
}

// waitText waits until the text view with test id says want.
func (f *fixture) waitText(id, want string) {
	f.t.Helper()
	f.app.WaitUntil(5*time.Second, func() bool {
		return f.app.Exists(id) && strings.Contains(f.app.Find(id).Text, want)
	})
}
