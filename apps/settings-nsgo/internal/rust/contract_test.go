//go:build bridge || hostlib

package rust_test

// Checks of wire contract v1 (design section 2.6) against a real Rust core, shared by the stdio bridge tests (tag bridge) and the purego smoke test of the desktop host library (tag hostlib). Each takes a client opened on that core and the serial graph it posts to.

import (
	"context"
	"encoding/json"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"

	"msime/settings-nsgo/internal/hostenv"
	"msime/settings-nsgo/internal/prefs"
	"msime/settings-nsgo/internal/rust"
)

// snapshot is a PreferencesSnapshot with its preferences kept raw, so a save sends back exactly what the load returned.
type snapshot struct {
	FormatVersion int                        `json:"format_version"`
	Revision      uint64                     `json:"revision"`
	Preferences   map[string]json.RawMessage `json:"preferences"`
}

// sameDirectory compares directories the way the core may report them: as given, or with symlinks resolved (macOS temporary directories live under /private).
func sameDirectory(a, b string) bool {
	if a == b {
		return true
	}
	ra, errA := filepath.EvalSymlinks(a)
	rb, errB := filepath.EvalSymlinks(b)
	return errA == nil && errB == nil && ra == rb
}

// checkPreferencesRoundTrip loads a fresh preferences directory with load_preferences, saves a change through settings.save_preferences under compare-and-swap, sees a stale save refused as the conflict prefs recognises, and sees events.watch report the new revision as preferences.changed.
func checkPreferencesRoundTrip(t *testing.T, c *rust.Client) {
	t.Helper()
	dir := t.TempDir()
	var first snapshot
	if err := c.Call(ctx(t), "load_preferences", dir, &first); err != nil {
		t.Fatalf("load_preferences: %v", err)
	}
	if first.FormatVersion != 1 || first.Preferences == nil {
		t.Fatalf("load_preferences = %+v, want a format 1 snapshot", first)
	}
	if _, ok := first.Preferences["handwriting_theme"]; !ok {
		t.Fatalf("the default document has no handwriting_theme: %v", first.Preferences)
	}

	changed := make(chan uint64, 16)
	stop := c.On(rust.EventPreferencesChanged, func(ev rust.Event) {
		var d struct {
			Directory string `json:"directory"`
			Revision  uint64 `json:"revision"`
		}
		if json.Unmarshal(ev.Data, &d) == nil && sameDirectory(d.Directory, dir) {
			changed <- d.Revision
		}
	})
	defer stop()
	watch, err := c.Watch(ctx(t), dir, "")
	if err != nil || watch == 0 {
		t.Fatalf("events.watch = %d, %v", watch, err)
	}
	defer func() {
		if err := c.Unwatch(context.Background(), watch); err != nil {
			t.Errorf("events.unwatch: %v", err)
		}
	}()

	edited := first
	edited.Preferences = map[string]json.RawMessage{}
	for k, v := range first.Preferences {
		edited.Preferences[k] = v
	}
	edited.Preferences["handwriting_theme"] = json.RawMessage(`"dark"`)
	var saved snapshot
	if err := c.Call(ctx(t), "settings.save_preferences", map[string]any{"directory": dir, "expected_revision": first.Revision, "snapshot": edited}, &saved); err != nil {
		t.Fatalf("settings.save_preferences: %v", err)
	}
	if saved.Revision != first.Revision+1 || string(saved.Preferences["handwriting_theme"]) != `"dark"` {
		t.Fatalf("saved revision %d theme %s, want revision %d and \"dark\"", saved.Revision, saved.Preferences["handwriting_theme"], first.Revision+1)
	}
	var reread snapshot
	if err := c.Call(ctx(t), "load_preferences", dir, &reread); err != nil {
		t.Fatalf("load_preferences after the save: %v", err)
	}
	if reread.Revision != saved.Revision || string(reread.Preferences["handwriting_theme"]) != `"dark"` {
		t.Errorf("reloaded revision %d theme %s", reread.Revision, reread.Preferences["handwriting_theme"])
	}

	err = c.Call(ctx(t), "settings.save_preferences", map[string]any{"directory": dir, "expected_revision": first.Revision, "snapshot": first}, nil)
	if !prefs.IsConflict(err) {
		t.Errorf("a save at the old revision = %v, want the conflict prefs recognises", err)
	}

	timeout := time.After(5 * time.Second)
	for {
		select {
		case rev := <-changed:
			if rev == saved.Revision {
				return
			}
		case <-timeout:
			t.Fatalf("no preferences.changed for revision %d", saved.Revision)
		}
	}
}

// checkJobProgress runs debug.progress as a job: its progress follows to the last step, its deltas arrive in order, its result is taken once, and a second job.result says the job is gone.
func checkJobProgress(t *testing.T, c *rust.Client, g *serial, root *core.Scope) {
	t.Helper()
	job, err := c.Start(ctx(t), "debug.progress", map[string]any{"steps": 5, "delay_ms": 20, "delta": true})
	if err != nil {
		t.Fatal(err)
	}
	if !job.Cancellable {
		t.Error("debug.progress is not reported cancellable")
	}
	var progress func() json.RawMessage
	var text func() string
	g.run(func() {
		progress = job.Progress(root)
		text = job.Text(root)
	})
	var out struct {
		Steps uint64 `json:"steps"`
	}
	if err := job.Wait(ctx(t), &out); err != nil {
		t.Fatalf("Wait: %v", err)
	}
	if out.Steps != 5 {
		t.Errorf("result steps %d, want 5", out.Steps)
	}
	eventually(t, "the last progress and every delta", func() bool {
		var p json.RawMessage
		var s string
		g.run(func() { p, s = progress(), text() })
		var step struct {
			Step  uint64 `json:"step"`
			Steps uint64 `json:"steps"`
		}
		return json.Unmarshal(p, &step) == nil && step.Step == 5 && step.Steps == 5 && s == "12345"
	})
	if err := c.Call(ctx(t), "job.result", map[string]uint64{"job": job.ID}, nil); !rust.IsCode(err, rust.CodeUnknownJob) {
		t.Errorf("a second job.result = %v, want dispatch_unknown_job", err)
	}
}

// checkCancel cancels a running debug.cancel_probe through its cancel call, which the job sees, and a detached probe, which only stops being tracked.
func checkCancel(t *testing.T, c *rust.Client, g *serial, root *core.Scope) {
	t.Helper()
	job, err := c.Start(ctx(t), "debug.cancel_probe", map[string]any{"timeout_ms": 10000})
	if err != nil {
		t.Fatal(err)
	}
	waitRunning(t, job, g, root)
	started := time.Now()
	r, err := job.Cancel(ctx(t))
	if err != nil {
		t.Fatalf("Cancel: %v", err)
	}
	if !r.Cancelled || r.Detached {
		t.Errorf("Cancel = %+v, want cancelled and not detached", r)
	}
	var out struct {
		Cancelled bool `json:"cancelled"`
	}
	if err := job.Wait(ctx(t), &out); err != nil {
		t.Fatalf("Wait after cancel: %v", err)
	}
	if !out.Cancelled {
		t.Error("the probe never saw its cancellation")
	}
	if took := time.Since(started); took > 3*time.Second {
		t.Errorf("the cancelled probe took %v to finish", took)
	}

	detached, err := c.Start(ctx(t), "debug.cancel_probe", map[string]any{"mode": "detached", "timeout_ms": 200})
	if err != nil {
		t.Fatal(err)
	}
	waitRunning(t, detached, g, root)
	r, err = detached.Cancel(ctx(t))
	if err != nil {
		t.Fatalf("Cancel detached: %v", err)
	}
	if !r.Detached || r.Cancelled {
		t.Errorf("Cancel of a probe without a cancel call = %+v, want detached", r)
	}
	if err := detached.Wait(ctx(t), nil); err != nil {
		t.Errorf("Wait after a detached cancel: %v", err)
	}
}

// checkPhoneFallbacks calls, on the real core, the exports a phone uses where desktop has settings.* methods (msime-settings-host is desktop only): host_capabilities takes the platform as a JSON string, and save_preferences takes the same params as settings.save_preferences.
func checkPhoneFallbacks(t *testing.T, c *rust.Client) {
	t.Helper()
	for _, platform := range []string{hostenv.PlatformIOS, hostenv.PlatformAndroid} {
		var host map[string]json.RawMessage
		if err := c.Call(ctx(t), "host_capabilities", platform, &host); err != nil {
			t.Errorf("host_capabilities %s: %v", platform, err)
		} else if len(host) == 0 {
			t.Errorf("host_capabilities %s answered no capabilities", platform)
		}
	}
	d := c.Describe()
	if err := rust.CheckMethods(d,
		rust.Spec{Name: "host_capabilities", Args: []rust.Arg{{Name: "platform", Enc: rust.EncText}}, Job: rust.JobNever},
		rust.Spec{Name: "save_preferences", Args: []rust.Arg{{Name: "directory", Enc: rust.EncText}, {Name: "expected_revision", Enc: rust.EncU64}, {Name: "snapshot", Enc: rust.EncJSON}}},
	); err != nil {
		t.Error(err)
	}
	save, _ := d.Lookup("save_preferences")
	settingsSave, ok := d.Lookup("settings.save_preferences")
	if !ok || !save.WritesPreferences || !settingsSave.WritesPreferences {
		t.Errorf("save_preferences %+v, settings.save_preferences %+v (described %v)", save, settingsSave, ok)
	}
}

// waitRunning waits until a debug.cancel_probe job reports that a worker runs it. A job cancelled while it still waits for a worker never runs and ends as dispatch_cancelled (TestBridgeCancelBeforeAWorkerIsFree covers that), so a test of cancelling a running job must not race the worker.
func waitRunning(t *testing.T, job *rust.Job, g *serial, root *core.Scope) {
	t.Helper()
	var progress func() json.RawMessage
	g.run(func() { progress = job.Progress(root) })
	eventually(t, "the probe to run", func() bool {
		var p json.RawMessage
		g.run(func() { p = progress() })
		return len(p) > 0
	})
}

// pollResult is events.poll's value.
type pollResult struct {
	Events  []rust.Event `json:"events"`
	Next    uint64       `json:"next"`
	Dropped bool         `json:"dropped"`
}

// checkPoll calls events.poll directly: an immediate poll answers events in order up to next, a poll at the head waits out wait_ms when nothing new comes, a poll past every issued sequence (a cursor from an earlier core) is told events were dropped and given the head, and max and wait_ms are bounded.
func checkPoll(t *testing.T, c *rust.Client) {
	t.Helper()
	var head pollResult
	if err := c.Call(ctx(t), "events.poll", map[string]any{"after": 0, "max": 256, "wait_ms": 0}, &head); err != nil {
		t.Fatalf("events.poll: %v", err)
	}
	for i := 1; i < len(head.Events); i++ {
		if head.Events[i].Seq <= head.Events[i-1].Seq {
			t.Errorf("events out of order: %d after %d", head.Events[i].Seq, head.Events[i-1].Seq)
		}
	}
	if n := len(head.Events); n > 0 && head.Events[n-1].Seq > head.Next {
		t.Errorf("next %d is behind the last event %d", head.Next, head.Events[n-1].Seq)
	}
	start := time.Now()
	var idle pollResult
	if err := c.Call(ctx(t), "events.poll", map[string]any{"after": head.Next, "max": 8, "wait_ms": 300}, &idle); err != nil {
		t.Fatalf("events.poll at the head: %v", err)
	}
	if len(idle.Events) == 0 {
		if took := time.Since(start); took < 250*time.Millisecond {
			t.Errorf("an idle poll returned after %v, want it to wait out wait_ms 300", took)
		}
		if idle.Next != head.Next || idle.Dropped {
			t.Errorf("an idle poll = %+v, want next %d and nothing dropped", idle, head.Next)
		}
	}
	for _, ev := range idle.Events {
		if ev.Seq <= head.Next {
			t.Errorf("a poll after %d returned event %d", head.Next, ev.Seq)
		}
	}
	var ahead pollResult
	if err := c.Call(ctx(t), "events.poll", map[string]any{"after": idle.Next + 1_000_000, "max": 8}, &ahead); err != nil {
		t.Fatalf("events.poll past the head: %v", err)
	}
	if !ahead.Dropped || ahead.Next >= idle.Next+1_000_000 || len(ahead.Events) != 0 {
		t.Errorf("a poll past every issued sequence = %+v, want dropped with the head as next", ahead)
	}
	if err := c.Call(ctx(t), "events.poll", map[string]any{"after": 0, "max": 257}, nil); !rust.IsCode(err, rust.CodeInvalidParams) {
		t.Errorf("max 257 = %v, want dispatch_invalid_params", err)
	}
	if err := c.Call(ctx(t), "events.poll", map[string]any{"after": 0, "wait_ms": 25001}, nil); !rust.IsCode(err, rust.CodeInvalidParams) {
		t.Errorf("wait_ms 25001 = %v, want dispatch_invalid_params", err)
	}
}

// checkHostCall serves open_url and has debug.host_call reach it through the pump; an op nobody serves answers host_unavailable at once.
func checkHostCall(t *testing.T, c *rust.Client) {
	t.Helper()
	var heard atomic.Int32
	var url atomic.Value
	c.ServeHost("open_url", func(_ context.Context, data json.RawMessage) (any, error) {
		heard.Add(1)
		var d struct {
			URL string `json:"url"`
		}
		_ = json.Unmarshal(data, &d)
		url.Store(d.URL)
		return map[string]bool{"opened": true}, nil
	})
	// host.serve goes out asynchronously; the first debug.host_call may race it.
	deadline := time.Now().Add(5 * time.Second)
	var reply struct {
		Opened bool `json:"opened"`
	}
	for {
		err := c.Call(ctx(t), "debug.host_call", map[string]any{"op": "open_url", "data": map[string]string{"url": "https://example.invalid/"}}, &reply)
		if err == nil {
			break
		}
		if !rust.IsCode(err, rust.CodeHostUnavailable) || time.Now().After(deadline) {
			t.Fatalf("debug.host_call open_url = %v", err)
		}
		time.Sleep(20 * time.Millisecond)
	}
	if heard.Load() != 1 || !reply.Opened || url.Load() != "https://example.invalid/" {
		t.Errorf("the op ran %d times with %v and replied %+v", heard.Load(), url.Load(), reply)
	}
	start := time.Now()
	if err := c.Call(ctx(t), "debug.host_call", map[string]string{"op": "nobody_serves_this"}, nil); !rust.IsCode(err, rust.CodeHostUnavailable) {
		t.Errorf("an unserved op = %v, want host_unavailable", err)
	}
	if took := time.Since(start); took > time.Second {
		t.Errorf("host_unavailable took %v, want it at once", took)
	}
}
