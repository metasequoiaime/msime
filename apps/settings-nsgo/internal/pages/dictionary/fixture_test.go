package dictionary_test

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"msime/settings-nsgo/internal/caps"
	"msime/settings-nsgo/internal/hostenv"
	"msime/settings-nsgo/internal/pages/dictionary"
	"msime/settings-nsgo/internal/platform"
	"msime/settings-nsgo/internal/prefs"
	"msime/settings-nsgo/internal/rust"
	"msime/settings-nsgo/internal/rust/rusttest"
	"msime/settings-nsgo/internal/shell"
)

func TestMain(m *testing.M) { nsgotest.Main(m) }

const (
	prefsDir    = "/prefs"
	accountDir  = "/account"
	hostOptions = "/opt/msime/runtime-options.json"
)

// recorder is a platform shell that records what it is asked to open.
type recorder struct {
	can    map[platform.Capability]bool
	mu     sync.Mutex
	opened []string
}

func (r *recorder) Can(c platform.Capability) bool { return r.can[c] }
func (r *recorder) OpenPanel(_ context.Context, s string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.opened = append(r.opened, "panel:"+s)
	return nil
}
func (r *recorder) OpenLegacy(context.Context, string) error { return platform.ErrUnavailable }
func (r *recorder) OpenURL(_ context.Context, u string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.opened = append(r.opened, "url:"+u)
	return nil
}
func (r *recorder) OpenDirectory(context.Context, string) error { return platform.ErrUnavailable }
func (r *recorder) CallNative(context.Context, string, any) (any, error) {
	return nil, platform.ErrUnavailable
}

func (r *recorder) seen() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]string(nil), r.opened...)
}

// fakeDictionary is dictionary.settings over an in-memory dictionary: entries by kind, bundled ones marked, with the refusal a test sets per operation.
type fakeDictionary struct {
	mu       sync.Mutex
	entries  map[string][]dictionary.Entry
	pending  int
	failures []dictionary.Failure
	refuse   map[string]string
	update   dictionary.UpdateStatus
	actions  []map[string]any
	exported map[string]string
}

func newFakeDictionary() *fakeDictionary {
	return &fakeDictionary{entries: map[string][]dictionary.Entry{}, refuse: map[string]string{}, exported: map[string]string{},
		update: dictionary.UpdateStatus{Enabled: true, Version: "2026.11.1", Phase: "current"}}
}

func (d *fakeDictionary) add(e dictionary.Entry) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.entries[e.Kind] = append(d.entries[e.Kind], e)
}

// calls are the actions sent so far with the given operation.
func (d *fakeDictionary) calls(operation string) []map[string]any {
	d.mu.Lock()
	defer d.mu.Unlock()
	var out []map[string]any
	for _, a := range d.actions {
		if a["operation"] == operation {
			out = append(out, a)
		}
	}
	return out
}

func number(v any) int {
	f, _ := v.(float64)
	return int(f)
}

func matches(e dictionary.Entry, query string) bool {
	if query == "" {
		return true
	}
	if strings.ContainsFunc(query, func(r rune) bool { return r > 127 }) {
		return strings.Contains(e.Value, query)
	}
	return strings.HasPrefix(strings.ReplaceAll(e.Key, "'", ""), query)
}

func (d *fakeDictionary) handle(params json.RawMessage) (any, error) {
	var req struct {
		HostOptions string         `json:"host_options"`
		Action      map[string]any `json:"action"`
	}
	if err := json.Unmarshal(params, &req); err != nil || req.HostOptions != hostOptions {
		return nil, rusttest.Failf("storage", nil)
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	a := req.Action
	d.actions = append(d.actions, a)
	op, _ := a["operation"].(string)
	if code := d.refuse[op]; code != "" {
		return nil, rusttest.Failf(code, nil)
	}
	switch op {
	case "list", "browse":
		kind, _ := a["kind"].(string)
		query, _ := a["query"].(string)
		var all []dictionary.Entry
		for _, e := range d.entries[kind] {
			if matches(e, query) && (op == "browse" || e.Source != "bundled") {
				all = append(all, e)
			}
		}
		offset, limit := number(a["offset"]), number(a["limit"])
		end := min(len(all), offset+limit)
		page := []dictionary.Entry{}
		if offset < len(all) {
			page = all[offset:end]
		}
		answer := map[string]any{"entries": page, "has_more": end < len(all)}
		if op == "list" {
			answer["pending_count"] = d.pending
			answer["failed_requests"] = d.failures
			answer["snapshot_error"] = nil
		} else {
			answer["available"] = kind != "zhuyin"
		}
		return answer, nil
	case "edit":
		decode := func(v any) *dictionary.Entry {
			if v == nil {
				return nil
			}
			raw, _ := json.Marshal(v)
			var e dictionary.Entry
			_ = json.Unmarshal(raw, &e)
			return &e
		}
		previous, replacement := decode(a["previous"]), decode(a["replacement"])
		if previous != nil {
			list := d.entries[previous.Kind]
			for i, e := range list {
				if e.Key == previous.Key && e.Value == previous.Value {
					d.entries[previous.Kind] = append(list[:i:i], list[i+1:]...)
					break
				}
			}
		}
		if replacement != nil {
			d.entries[replacement.Kind] = append(d.entries[replacement.Kind], *replacement)
		}
		return map[string]any{"applied": true}, nil
	case "import":
		text, _ := a["text"].(string)
		lines := 0
		for _, l := range strings.Split(text, "\n") {
			if strings.TrimSpace(l) != "" {
				lines++
			}
		}
		return map[string]any{"applied": lines, "failed": 0, "truncated": false, "swapped": false, "first_failures": []any{}}, nil
	case "export":
		kind, _ := a["kind"].(string)
		text := d.exported[kind]
		if number(a["offset"]) > 0 {
			text = ""
		}
		return map[string]any{"text": text, "has_more": false}, nil
	case "retry", "dismiss_failure":
		d.failures = nil
		return nil, nil
	case "reset":
		d.entries = map[string][]dictionary.Entry{}
		return map[string]any{"reset": true}, nil
	case "updates":
		if a["command"] == "configure" {
			d.update.Enabled, _ = a["enabled"].(bool)
		}
		return d.update, nil
	}
	return nil, rusttest.Failf("storage", nil)
}

// setup describes one start of the page.
type setup struct {
	platform    string
	mobile      bool
	hostOptions string
	// noHostOptions starts the page without a HostOptions document.
	noHostOptions bool
	account       string
	doc           map[string]any
	can           []platform.Capability
	core          func(c *rusttest.Core)
}

type fixture struct {
	t     *testing.T
	app   *nsgotest.App
	core  *rusttest.Core
	dict  *fakeDictionary
	prefs *rusttest.Preferences
	store *prefs.Store
	shell *recorder
}

// settingsMethod is dictionary.settings as host-api describes it.
var settingsMethod = rust.Method{Name: "dictionary.settings", Shape: "multi", Job: rust.JobAllowed,
	Args: []rust.Arg{{Name: "host_options", Enc: rust.EncText}, {Name: "action", Enc: rust.EncJSON}}}

func start(t *testing.T, s setup) *fixture {
	t.Helper()
	if s.platform == "" {
		s.platform = hostenv.PlatformMacOS
	}
	if s.hostOptions == "" && !s.noHostOptions {
		s.hostOptions = hostOptions
	}
	f := &fixture{t: t, core: rusttest.New(rusttest.Options{Platform: s.platform}), dict: newFakeDictionary(), shell: &recorder{can: map[platform.Capability]bool{}}}
	for _, c := range s.can {
		f.shell.can[c] = true
	}
	f.prefs = f.core.ServePreferences(prefsDir, s.doc)
	f.core.Handle(settingsMethod, f.dict.handle)
	if s.core != nil {
		s.core(f.core)
	}
	idiom := core.IdiomDesktop
	if s.mobile {
		idiom = core.IdiomPhone
	}
	f.app = nsgotest.Start(t, func(cx *core.Scope) core.Node {
		client, err := rust.NewClient(context.Background(), f.core, rust.Options{Graph: cx, PollWait: 200 * time.Millisecond})
		if err != nil {
			t.Fatalf("NewClient: %v", err)
		}
		cx.Cleanup(func() { _ = client.Close() })
		f.store = prefs.Open(cx, client, prefsDir)
		shell.Provide(cx, shell.Deps{
			Env:    hostenv.Env{Platform: s.platform, Mobile: s.mobile, HostOptions: s.hostOptions},
			Paths:  hostenv.Paths{PreferencesDirectory: prefsDir, AccountDirectory: s.account},
			Client: client, Prefs: f.store, Shell: f.shell,
			Caps: caps.Caps{Platform: s.platform, Mobile: s.mobile, Host: map[string]json.RawMessage{}, Shell: f.shell},
		})
		return core.View{Style: core.Style{Padding: core.All(16)}, Children: []core.Node{core.Dynamic(func(cx *core.Scope) core.Node {
			if f.store.State() != prefs.Ready {
				return core.View{}
			}
			return dictionary.New(cx)
		})}}
	}, nsgotest.Environment(core.Environment{Locale: "zh-Hans", Idiom: idiom}), nsgotest.Size(1000, 6400))
	f.app.WaitUntil(5*time.Second, func() bool { return f.store.State() == prefs.Ready })
	return f
}

// settle lets the query delay pass and the answers land. The list runs on a goroutine of its own and Settle does not wait for it, so settle waits until the page is no longer busy, which add-entry shows: every button that writes stays disabled while a list runs.
func (f *fixture) settle() {
	f.t.Helper()
	f.app.Advance(300 * time.Millisecond)
	f.app.Settle()
	f.app.WaitUntil(5*time.Second, func() bool {
		f.app.Advance(20 * time.Millisecond)
		return !f.app.Exists("add-entry") || f.app.Enabled("add-entry")
	})
}

// waitCalls waits until n actions of operation were sent and returns them.
func (f *fixture) waitCalls(operation string, n int) []map[string]any {
	f.t.Helper()
	f.app.WaitUntil(5*time.Second, func() bool {
		f.app.Advance(50 * time.Millisecond)
		return len(f.dict.calls(operation)) >= n
	})
	return f.dict.calls(operation)
}

// waitText waits until the view with test id says want.
func (f *fixture) waitText(id, want string) {
	f.t.Helper()
	f.app.WaitUntil(5*time.Second, func() bool {
		f.app.Advance(20 * time.Millisecond)
		return f.app.Exists(id) && strings.Contains(f.app.Find(id).Text, want)
	})
}

func (f *fixture) chooseOption(id, label string) {
	f.t.Helper()
	f.app.Press(id)
	f.app.Press(`role:option "` + label + `"`)
}

func quickPhrases(n int) []dictionary.Entry {
	out := make([]dictionary.Entry, 0, n)
	for i := 0; i < n; i++ {
		out = append(out, dictionary.Entry{Kind: "quick_phrase", Key: fmt.Sprintf("qp%03d", i), Value: fmt.Sprintf("短语%d", i), Weight: 10, Source: "user"})
	}
	return out
}
