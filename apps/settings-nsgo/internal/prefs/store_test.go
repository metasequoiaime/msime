package prefs_test

import (
	"context"
	"encoding/json"
	"sync/atomic"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"msime/settings-nsgo/internal/prefs"
	"msime/settings-nsgo/internal/rust"
	"msime/settings-nsgo/internal/rust/rusttest"
)

func TestMain(m *testing.M) { nsgotest.Main(m) }

const dir = "/prefs"

// gate holds settings.save_preferences until released, to observe edits made while a save is in flight.
type gate struct {
	*rusttest.Core
	hold chan struct{}
}

func (g gate) Call(ctx context.Context, method string, params []byte) ([]byte, error) {
	if method == "settings.save_preferences" && g.hold != nil {
		<-g.hold
	}
	return g.Core.Call(ctx, method, params)
}

func start(t *testing.T, tr rust.Transport) (*nsgotest.App, *prefs.Store) {
	t.Helper()
	var s *prefs.Store
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		c, err := rust.NewClient(context.Background(), tr, rust.Options{Graph: cx, PollWait: 100 * time.Millisecond})
		if err != nil {
			t.Fatal(err)
		}
		cx.Cleanup(func() { _ = c.Close() })
		s = prefs.Open(cx, c, dir)
		return core.View{}
	})
	return app, s
}

func TestEditsDuringASaveGoInTheNextOne(t *testing.T) {
	c := rusttest.New(rusttest.Options{})
	p := c.ServePreferences(dir, map[string]any{"voice_input": map[string]any{"enabled": false}, "candidate_page_size": 5})
	g := gate{Core: c, hold: make(chan struct{})}
	app, s := start(t, g)
	app.WaitUntil(5*time.Second, func() bool { return s.State() == prefs.Ready })

	s.Set("voice_input.enabled", true)
	app.WaitUntil(5*time.Second, func() bool { return len(c.Calls()) > 0 && s.Dirty() })
	s.Set("candidate_page_size", 9)
	if got := prefs.Bool(s, "voice_input.enabled", false)(); !got {
		t.Fatal("the first edit does not show while it saves")
	}
	if got := prefs.Int(s, "candidate_page_size", 0)(); got != 9 {
		t.Fatalf("candidate_page_size = %d while saving, want the edit", got)
	}
	close(g.hold)
	app.WaitUntil(5*time.Second, func() bool { return p.Revision() == 3 && !s.Dirty() })
	if len(c.CallsTo("settings.save_preferences")) != 2 {
		t.Errorf("%d saves, want 2", len(c.CallsTo("settings.save_preferences")))
	}
	if p.Get("voice_input.enabled") != true || p.Get("candidate_page_size") != json.Number("9") {
		t.Errorf("saved %v and %v", p.Get("voice_input.enabled"), p.Get("candidate_page_size"))
	}
	if s.Revision() != 3 {
		t.Errorf("store revision %d, want 3", s.Revision())
	}
}

// Pages read whole objects (ai_assistant) and write their members (ai_assistant.model); what they read must be what the save will write, also before it lands.
func TestEditsShowAtEveryDepthWhileTheySave(t *testing.T) {
	c := rusttest.New(rusttest.Options{})
	c.ServePreferences(dir, map[string]any{"ai_assistant": map[string]any{"model": "old", "endpoint": "https://a.example"}})
	g := gate{Core: c, hold: make(chan struct{})}
	app, s := start(t, g)
	app.WaitUntil(5*time.Second, func() bool { return s.State() == prefs.Ready })
	defer close(g.hold)

	s.SetMany(map[string]any{"ai_assistant.model": "new", "ai_assistant.tokens.origin": "sk"})
	ai, _ := s.Get("ai_assistant").(map[string]any)
	tokens, _ := ai["tokens"].(map[string]any)
	if ai["model"] != "new" || ai["endpoint"] != "https://a.example" || tokens["origin"] != "sk" {
		t.Fatalf("ai_assistant = %v while its members save, want them in it", ai)
	}
	if got := s.Get("ai_assistant.tokens"); tokens == nil || got.(map[string]any)["origin"] != "sk" {
		t.Fatalf("ai_assistant.tokens = %v", got)
	}
	s.Set("ai_assistant", map[string]any{"model": "whole"})
	if got := s.Get("ai_assistant.model"); got != "whole" {
		t.Fatalf("ai_assistant.model = %v after the object was replaced", got)
	}
	if got := s.Get("ai_assistant.endpoint"); got != nil {
		t.Fatalf("ai_assistant.endpoint = %v after the object was replaced without it", got)
	}
	s.Set("ai_assistant.endpoint", "https://b.example")
	ai, _ = s.Get("ai_assistant").(map[string]any)
	if ai["model"] != "whole" || ai["endpoint"] != "https://b.example" || len(ai) != 2 {
		t.Fatalf("ai_assistant = %v", ai)
	}
	// Reading never changes the edits it overlays.
	if again, _ := s.Get("ai_assistant").(map[string]any); len(again) != 2 {
		t.Fatalf("a second read = %v", again)
	}
}

// lateLoad answers a load_preferences read while armed only once released: the document it returns is the file as it was when the read was made. It refuses events.watch, so no preferences.changed of the store's own save can make up for a stale read and the test sees what the read alone does.
type lateLoad struct {
	*rusttest.Core
	armed    *atomic.Bool
	release  chan struct{}
	answered chan struct{} // closed once the held read has returned
}

func (l lateLoad) Call(ctx context.Context, method string, params []byte) ([]byte, error) {
	if method == "events.watch" {
		return nil, rusttest.Failf("watch_unavailable", nil)
	}
	out, err := l.Core.Call(ctx, method, params)
	if method == "load_preferences" && l.armed.CompareAndSwap(true, false) {
		<-l.release
		defer close(l.answered)
	}
	return out, err
}

// A read made before a save and answered after it holds the file as it was before the save; it must not put that back under the page, or the next save would expect a revision the file has left.
func TestAReadAnsweredAfterASaveDoesNotUndoIt(t *testing.T) {
	c := rusttest.New(rusttest.Options{})
	p := c.ServePreferences(dir, map[string]any{"theme": "system", "candidate_page_size": 5})
	l := lateLoad{Core: c, armed: &atomic.Bool{}, release: make(chan struct{}), answered: make(chan struct{})}
	app, s := start(t, l)
	app.WaitUntil(5*time.Second, func() bool { return s.State() == prefs.Ready })
	l.armed.Store(true)
	s.Reload()
	app.WaitUntil(5*time.Second, func() bool { return !l.armed.Load() })
	s.Set("theme", "dark")
	app.WaitUntil(5*time.Second, func() bool { return p.Revision() == 2 && !s.Dirty() })
	close(l.release)
	<-l.answered
	// The read's answer reaches the graph goroutine moments after the transport returns it; give it that long to undo the save.
	for range 50 {
		app.Settle()
		if got := s.Get("theme"); got != "dark" || s.Revision() != 2 {
			t.Fatalf("theme %v at revision %d after the late read, want the saved value at 2", got, s.Revision())
		}
		time.Sleep(2 * time.Millisecond)
	}
	s.Set("candidate_page_size", 9)
	app.WaitUntil(5*time.Second, func() bool { return !s.Dirty() })
	if s.State() != prefs.Ready || p.Get("candidate_page_size") != json.Number("9") {
		t.Fatalf("state %v, candidate_page_size %v: the save after the late read did not land", s.State(), p.Get("candidate_page_size"))
	}
}

func TestAnEditBeforeTheFirstLoadIsSavedAfterIt(t *testing.T) {
	c := rusttest.New(rusttest.Options{})
	p := c.ServePreferences(dir, map[string]any{"theme": "system"})
	app, s := start(t, c)
	s.Set("theme", "dark")
	app.WaitUntil(5*time.Second, func() bool { return p.Revision() == 2 && !s.Dirty() })
	if p.Get("theme") != "dark" {
		t.Errorf("theme = %v", p.Get("theme"))
	}
}

// A phone's core has no settings.* methods (msime-settings-host is desktop only), so the store saves through the save_preferences export with the same params.
func TestAPhoneSavesThroughTheExport(t *testing.T) {
	c := rusttest.New(rusttest.Options{})
	p := c.ServePhonePreferences(dir, map[string]any{"theme": "system", "kept": 7})
	app, s := start(t, c)
	app.WaitUntil(5*time.Second, func() bool { return s.State() == prefs.Ready })
	s.Set("theme", "dark")
	app.WaitUntil(5*time.Second, func() bool { return p.Revision() == 2 && !s.Dirty() })
	saves := c.CallsTo("save_preferences")
	if len(saves) != 1 || len(c.CallsTo("settings.save_preferences")) != 0 {
		t.Fatalf("saves %v, want one through save_preferences", c.Calls())
	}
	var req struct {
		Directory        string         `json:"directory"`
		ExpectedRevision uint64         `json:"expected_revision"`
		Snapshot         map[string]any `json:"snapshot"`
	}
	if err := json.Unmarshal(saves[0].Params, &req); err != nil || req.Directory != dir || req.ExpectedRevision != 1 || req.Snapshot == nil {
		t.Errorf("save params %s", saves[0].Params)
	}
	if p.Get("theme") != "dark" || p.Get("kept") != json.Number("7") {
		t.Errorf("saved theme %v kept %v", p.Get("theme"), p.Get("kept"))
	}
}

func TestALoadFailureIsReported(t *testing.T) {
	c := rusttest.New(rusttest.Options{})
	c.ServePreferences("/elsewhere", nil)
	app, s := start(t, c)
	app.WaitUntil(5*time.Second, func() bool { return s.State() == prefs.Failed })
	if s.Err() == "" {
		t.Error("no reason for the failure")
	}
}

func TestTypedValuesFallBackToTheirDefaults(t *testing.T) {
	c := rusttest.New(rusttest.Options{})
	c.ServePreferences(dir, map[string]any{"name": "x", "size": 3.5, "count": 4, "flag": true, "nested": map[string]any{"deep": "y"}})
	app, s := start(t, c)
	app.WaitUntil(5*time.Second, func() bool { return s.State() == prefs.Ready })
	if prefs.String(s, "name", "d")() != "x" || prefs.String(s, "missing", "d")() != "d" || prefs.String(s, "count", "d")() != "d" {
		t.Error("String")
	}
	if prefs.Float(s, "size", 0)() != 3.5 || prefs.Float(s, "name", 1)() != 1 {
		t.Error("Float")
	}
	if prefs.Int(s, "count", 0)() != 4 || prefs.Int(s, "size", 7)() != 7 {
		t.Error("Int")
	}
	if !prefs.Bool(s, "flag", false)() || prefs.Bool(s, "name", false)() {
		t.Error("Bool")
	}
	if prefs.String(s, "nested.deep", "")() != "y" || prefs.String(s, "name.deep", "z")() != "z" {
		t.Error("a nested path")
	}
}

// watchGate holds events.watch until hold is closed, telling asked when the store has sent it.
type watchGate struct {
	*rusttest.Core
	asked chan struct{}
	hold  chan struct{}
}

func (g watchGate) Call(ctx context.Context, method string, params []byte) ([]byte, error) {
	if method == "events.watch" {
		g.asked <- struct{}{}
		<-g.hold
	}
	return g.Core.Call(ctx, method, params)
}

// The core keeps a watch for as long as it lives, which outlasts the settings window on phones and the store's page everywhere, so a store ends its watch when its scope goes: also when the scope goes while events.watch is still on its way, and while the client is still open.
func TestADisposedStoreEndsItsWatch(t *testing.T) {
	for _, early := range []bool{false, true} {
		c := rusttest.New(rusttest.Options{})
		c.ServePreferences(dir, map[string]any{"theme": "system"})
		g := watchGate{Core: c, asked: make(chan struct{}, 1), hold: make(chan struct{})}
		var page *core.Scope
		var client *rust.Client
		app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
			var err error
			client, err = rust.NewClient(context.Background(), g, rust.Options{Graph: cx, PollWait: 100 * time.Millisecond})
			if err != nil {
				t.Fatal(err)
			}
			cx.Cleanup(func() { _ = client.Close() })
			page = cx.Child()
			return core.View{}
		})
		page.Post(func() { prefs.Open(page, client, dir) })
		app.Settle()
		select {
		case <-g.asked:
		case <-time.After(5 * time.Second):
			t.Fatal("the store never sent events.watch")
		}
		if !early {
			close(g.hold)
			app.WaitUntil(5*time.Second, func() bool { return len(c.Watched()) == 1 })
		}
		app.Post(page.Dispose)
		if early {
			app.Settle()
			close(g.hold)
		}
		app.WaitUntil(5*time.Second, func() bool { return len(c.Watched()) == 0 && len(c.CallsTo("events.unwatch")) == 1 })
	}
}

// ctxGate holds settings.save_preferences until released and then, as the purego and iOS transports do, refuses a call whose context ended before it reached Rust.
type ctxGate struct {
	*rusttest.Core
	hold chan struct{}
}

func (g ctxGate) Call(ctx context.Context, method string, params []byte) ([]byte, error) {
	if method == "settings.save_preferences" {
		<-g.hold
		if err := ctx.Err(); err != nil {
			return nil, err
		}
	}
	return g.Core.Call(ctx, method, params)
}

// A row's handler sets a preference and the same flush disposes the row (a Dynamic rendering again, or the page closing): the save belongs to the store, which outlives the row, so it still reaches the file.
func TestAnEditOutlivesTheScopeThatMadeIt(t *testing.T) {
	c := rusttest.New(rusttest.Options{})
	p := c.ServePreferences(dir, map[string]any{"theme": "system"})
	g := ctxGate{Core: c, hold: make(chan struct{})}
	var root *core.Scope
	var s *prefs.Store
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		root = cx
		client, err := rust.NewClient(context.Background(), g, rust.Options{Graph: cx, PollWait: 100 * time.Millisecond})
		if err != nil {
			t.Fatal(err)
		}
		cx.Cleanup(func() { _ = client.Close() })
		s = prefs.Open(cx, client, dir)
		return core.View{}
	})
	app.WaitUntil(5*time.Second, func() bool { return s.State() == prefs.Ready })

	row := root.Child()
	row.Run(func() { s.Set("theme", "dark") })
	row.Dispose()
	close(g.hold)
	app.WaitUntil(5*time.Second, func() bool { return !s.Dirty() })
	if p.Get("theme") != "dark" || p.Revision() != 2 {
		t.Errorf("file theme %v at revision %d, want the edit saved at 2", p.Get("theme"), p.Revision())
	}
	if e := s.SaveErr(); e != "" {
		t.Errorf("SaveErr = %q", e)
	}
}

// OnSaved hears the store's own saves with the revision the file is at afterwards, and neither a write another process made nor a save the file refused: a phone host marks its cloud sync's settings section from it, which must not echo what the sync wrote itself.
func TestOnSavedHearsOnlyTheStoresOwnSaves(t *testing.T) {
	c := rusttest.New(rusttest.Options{})
	p := c.ServePhonePreferences(dir, map[string]any{"theme": "system"})
	app, s := start(t, c)
	app.WaitUntil(5*time.Second, func() bool { return s.State() == prefs.Ready })
	var heard []uint64
	s.OnSaved(func(revision uint64) { heard = append(heard, revision) })

	s.Set("theme", "dark")
	app.WaitUntil(5*time.Second, func() bool { return p.Revision() == 2 && !s.Dirty() })
	p.Write("theme", "light")
	app.WaitUntil(5*time.Second, func() bool { return s.Revision() == 3 })
	p.RejectNextSave(rusttest.Failf("preferences invalid", nil))
	s.Set("theme", "bad")
	app.WaitUntil(5*time.Second, func() bool { return s.SaveErr() != "" })
	s.Set("theme", "dark")
	app.WaitUntil(5*time.Second, func() bool { return p.Revision() == 4 && !s.Dirty() })

	if len(heard) != 2 || heard[0] != 2 || heard[1] != 4 {
		t.Fatalf("OnSaved heard %v, want [2 4]", heard)
	}
}
