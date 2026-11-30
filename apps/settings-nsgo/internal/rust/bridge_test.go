//go:build bridge

package rust_test

// Integration tests against the real Rust core through crates/host-bridge, built with its dispatch-test feature so the debug.* methods exist:
//
//	rbuild --pull target/debug/msime-host-bridge -- cargo build -p msime-host-bridge --features dispatch-test
//	MSIME_HOST_BRIDGE=$PWD/../../target/debug/msime-host-bridge GOTOOLCHAIN=go1.27.4 CGO_ENABLED=0 go test -tags bridge ./...

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"sync/atomic"
	"testing"
	"time"

	"msime/settings-nsgo/internal/hostenv"
	"msime/settings-nsgo/internal/rust"
)

func bridgePath(t *testing.T) string {
	t.Helper()
	p := os.Getenv(hostenv.EnvBridge)
	if p == "" {
		t.Fatalf("%s is not set: build msime-host-bridge with --features dispatch-test and point it there", hostenv.EnvBridge)
	}
	if !filepath.IsAbs(p) {
		t.Fatalf("%s=%q is not absolute", hostenv.EnvBridge, p)
	}
	return p
}

// openBridge opens a client on the real core.
func openBridge(t *testing.T) (*rust.Client, *serial) {
	t.Helper()
	g := newSerial(t)
	root := core2Root(t, g)
	c, err := rust.Open(openCtx(t), root, hostenv.Env{Bridge: bridgePath(t), Platform: hostenv.CurrentPlatform()})
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { _ = c.Close() })
	g.run(func() {})
	return c, g
}

// rawBridge is the bridge without a client, so no pump takes the events a test wants to inspect.
func rawBridge(t *testing.T) rust.Transport {
	t.Helper()
	// The first TempDir of a test registers the removal of all of them. Made before the bridge, that removal runs after the bridge is closed, which keeps writing into them until it exits.
	t.TempDir()
	tr, err := rust.OpenBridge(bridgePath(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = tr.Close() })
	return tr
}

// call is one raw call: the value of an ok envelope, or the failed envelope as *rust.Error.
func call(t *testing.T, tr rust.Transport, method string, params any) (json.RawMessage, error) {
	t.Helper()
	var raw []byte
	if params != nil {
		b, err := json.Marshal(params)
		if err != nil {
			t.Fatal(err)
		}
		raw = b
	}
	reply, err := tr.Call(ctx(t), method, raw)
	if err != nil {
		t.Fatalf("%s: %v", method, err)
	}
	var env map[string]json.RawMessage
	if err := json.Unmarshal(reply, &env); err != nil {
		t.Fatalf("%s: malformed envelope %s", method, reply)
	}
	if string(env["ok"]) == "true" {
		return env["value"], nil
	}
	e := &rust.Error{Extra: map[string]json.RawMessage{}}
	_ = json.Unmarshal(env["error"], &e.Code)
	for k, v := range env {
		if k != "ok" && k != "error" {
			e.Extra[k] = v
		}
	}
	return nil, e
}

func TestBridgeDescribesContractV1(t *testing.T) {
	c, _ := openBridge(t)
	d := c.Describe()
	if d.ABI != rust.WantABI || d.Dispatch != rust.WantDispatch {
		t.Fatalf("abi %d dispatch %d", d.ABI, d.Dispatch)
	}
	for _, m := range []string{"events.poll", "events.watch", "job.start", "job.result", "job.cancel", "host.serve", "host.reply", "debug.echo", "debug.progress", "debug.host_call", "debug.cancel_probe"} {
		if !c.Has(m) {
			t.Errorf("%s is not described", m)
		}
	}
	if d.SettingsHost == nil || *d.SettingsHost != 1 || d.Platform != hostenv.CurrentPlatform() {
		t.Errorf("settings_host %v platform %q: the bridge initializes the settings host of %s", d.SettingsHost, d.Platform, hostenv.CurrentPlatform())
	}
	if err := rust.CheckMethods(d,
		rust.Spec{Name: "load_preferences", Args: []rust.Arg{{Name: "directory", Enc: rust.EncText}}},
		rust.Spec{Name: "save_preferences", Args: []rust.Arg{{Name: "directory", Enc: rust.EncText}, {Name: "expected_revision", Enc: rust.EncU64}, {Name: "snapshot", Enc: rust.EncJSON}}},
		rust.Spec{Name: "import_settings", Args: []rust.Arg{{Name: "directory", Enc: rust.EncText}, {Name: "expected_revision", Enc: rust.EncU64}, {Name: "document", Enc: rust.EncText}}},
	); err != nil {
		t.Error(err)
	}
}

func TestBridgeRejectsUnsafeIntegersAndEmptyCancelIDs(t *testing.T) {
	c, _ := openBridge(t)
	err := c.Call(ctx(t), "save_preferences", map[string]any{"directory": t.TempDir(), "expected_revision": uint64(1) << 53, "snapshot": map[string]any{}}, nil)
	if !rust.IsCode(err, rust.CodeInvalidParams) {
		t.Errorf("expected_revision 2^53 = %v, want dispatch_invalid_params", err)
	}
	for _, m := range []string{"resource_pack_cancel", "local_translation_cancel"} {
		if !c.Has(m) {
			continue
		}
		if err := c.Call(ctx(t), m, "", nil); !rust.IsCode(err, rust.CodeInvalidParams) {
			t.Errorf("%s with an empty id = %v, want dispatch_invalid_params", m, err)
		}
	}
	if err := c.Call(ctx(t), "string_free", nil, nil); !rust.IsCode(err, rust.CodeExcluded) {
		t.Errorf("an excluded export = %v, want dispatch_excluded", err)
	}
}

func TestBridgeJobResultIsPendingUntilDone(t *testing.T) {
	tr := rawBridge(t)
	v, err := call(t, tr, "job.start", map[string]any{"method": "debug.progress", "params": map[string]int{"steps": 3, "delay_ms": 300}})
	if err != nil {
		t.Fatal(err)
	}
	var started struct{ Job uint64 }
	_ = json.Unmarshal(v, &started)
	if _, err := call(t, tr, "job.result", map[string]uint64{"job": started.Job}); !rust.IsCode(err, rust.CodeJobPending) {
		t.Fatalf("job.result while running = %v, want dispatch_job_pending", err)
	}
	deadline := time.Now().Add(10 * time.Second)
	for {
		_, err := call(t, tr, "job.result", map[string]uint64{"job": started.Job})
		if err == nil {
			break
		}
		if !rust.IsCode(err, rust.CodeJobPending) || time.Now().After(deadline) {
			t.Fatalf("job.result = %v", err)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func TestBridgeProgressCoalesces(t *testing.T) {
	tr := rawBridge(t)
	v, err := call(t, tr, "job.start", map[string]any{"method": "debug.progress", "params": map[string]int{"steps": 50, "delay_ms": 0}})
	if err != nil {
		t.Fatal(err)
	}
	var started struct{ Job uint64 }
	_ = json.Unmarshal(v, &started)
	var events []rust.Event
	deadline := time.Now().Add(10 * time.Second)
	for done := false; !done; {
		if time.Now().After(deadline) {
			t.Fatal("no job.done")
		}
		raw, err := call(t, tr, "events.poll", map[string]any{"after": 0, "max": 256, "wait_ms": 200})
		if err != nil {
			t.Fatal(err)
		}
		var r struct{ Events []rust.Event }
		_ = json.Unmarshal(raw, &r)
		events = r.Events
		for _, ev := range events {
			done = done || ev.Type == rust.EventJobDone && ev.Job == started.Job
		}
	}
	progress := 0
	for _, ev := range events {
		if ev.Type == rust.EventJobProgress && ev.Job == started.Job {
			progress++
		}
	}
	if progress < 1 || progress >= 50 {
		t.Errorf("%d progress events for 50 steps polled once at the end, want them coalesced", progress)
	}
}

func TestBridgeDroppedEventsAreReportedAndResultsStillTaken(t *testing.T) {
	tr := rawBridge(t)
	var last uint64
	// Each finished job leaves a progress and a done event; enough jobs overflow the ring of 1024 while nobody polls.
	for i := 0; i < 600; i++ {
		v, err := call(t, tr, "job.start", map[string]any{"method": "debug.progress", "params": map[string]int{"steps": 1, "delay_ms": 0}})
		if rust.IsCode(err, rust.CodeBusy) {
			time.Sleep(20 * time.Millisecond)
			i--
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		var started struct{ Job uint64 }
		_ = json.Unmarshal(v, &started)
		last = started.Job
	}
	deadline := time.Now().Add(20 * time.Second)
	var result json.RawMessage
	for {
		v, err := call(t, tr, "job.result", map[string]uint64{"job": last})
		if err == nil {
			result = v
			break
		}
		if !rust.IsCode(err, rust.CodeJobPending) || time.Now().After(deadline) {
			t.Fatalf("job.result of the last job = %v", err)
		}
		time.Sleep(20 * time.Millisecond)
	}
	var env struct {
		OK bool `json:"ok"`
	}
	if json.Unmarshal(result, &env) != nil || !env.OK {
		t.Errorf("the recovered result is not a callee envelope object: %s", result)
	}
	raw, err := call(t, tr, "events.poll", map[string]any{"after": 0, "max": 8, "wait_ms": 0})
	if err != nil {
		t.Fatal(err)
	}
	var r struct {
		Dropped bool   `json:"dropped"`
		Next    uint64 `json:"next"`
	}
	_ = json.Unmarshal(raw, &r)
	if !r.Dropped || r.Next == 0 {
		t.Errorf("poll after an overflow = %s, want dropped", raw)
	}
}

func TestBridgeJobRoundTrip(t *testing.T) {
	c, g := openBridge(t)
	checkJobProgress(t, c, g, core2Root(t, g))
}

func TestBridgeCancel(t *testing.T) {
	c, g := openBridge(t)
	checkCancel(t, c, g, core2Root(t, g))
}

func TestBridgeHostCallReachesServeHost(t *testing.T) {
	c, _ := openBridge(t)
	checkHostCall(t, c)
}

func TestBridgePoll(t *testing.T) {
	c, _ := openBridge(t)
	checkPoll(t, c)
}

func TestBridgePhoneFallbacks(t *testing.T) {
	c, _ := openBridge(t)
	checkPhoneFallbacks(t, c)
}

func TestBridgePreferencesRoundTrip(t *testing.T) {
	c, _ := openBridge(t)
	checkPreferencesRoundTrip(t, c)
}

// The contract's acceptance line: a host.call enqueued while events.poll waits makes that poll return within 100 ms.
func TestBridgePollWakesForAHostCall(t *testing.T) {
	tr := rawBridge(t)
	if _, err := call(t, tr, "host.serve", map[string]any{"ops": []string{"open_url"}}); err != nil {
		t.Fatal(err)
	}
	raw, err := call(t, tr, "events.poll", map[string]any{"after": 0, "max": 256})
	if err != nil {
		t.Fatal(err)
	}
	var head pollResult
	_ = json.Unmarshal(raw, &head)

	type polled struct {
		at    time.Time
		reply []byte
		err   error
	}
	woke := make(chan polled, 1)
	go func() {
		params, _ := json.Marshal(map[string]any{"after": head.Next, "max": 8, "wait_ms": 25000})
		reply, err := tr.Call(context.Background(), "events.poll", params)
		woke <- polled{time.Now(), reply, err}
	}()
	time.Sleep(200 * time.Millisecond) // the poll is parked in Rust by now
	called := time.Now()
	hostDone := make(chan error, 1)
	go func() {
		params, _ := json.Marshal(map[string]any{"op": "open_url", "data": map[string]string{"url": "https://example.invalid/"}, "timeout_ms": 5000})
		_, err := tr.Call(context.Background(), "debug.host_call", params)
		hostDone <- err
	}()
	var p polled
	select {
	case p = <-woke:
	case <-time.After(5 * time.Second):
		t.Fatal("the waiting poll never returned for the host call")
	}
	if p.err != nil {
		t.Fatal(p.err)
	}
	if took := p.at.Sub(called); took > 100*time.Millisecond {
		t.Errorf("the waiting poll returned %v after the host call, want within 100 ms", took)
	}
	var env struct {
		OK    bool       `json:"ok"`
		Value pollResult `json:"value"`
	}
	if err := json.Unmarshal(p.reply, &env); err != nil || !env.OK || len(env.Value.Events) == 0 || env.Value.Events[0].Type != rust.EventHostCall {
		t.Fatalf("the woken poll = %s, want a host.call", p.reply)
	}
	var hc struct {
		Call uint64          `json:"call"`
		Op   string          `json:"op"`
		Data json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(env.Value.Events[0].Data, &hc); err != nil || hc.Op != "open_url" || hc.Call == 0 {
		t.Fatalf("host.call data = %s", env.Value.Events[0].Data)
	}
	if _, err := call(t, tr, "host.reply", map[string]any{"call": hc.Call, "result": map[string]bool{"opened": true}}); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-hostDone:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("debug.host_call never received the reply")
	}
}

// A job cancelled while it still waits for one of the dispatcher's 8 workers never runs; its result is dispatch_cancelled.
func TestBridgeCancelBeforeAWorkerIsFree(t *testing.T) {
	c, _ := openBridge(t)
	var busy []*rust.Job
	t.Cleanup(func() {
		for _, j := range busy {
			_, _ = j.Cancel(context.Background())
		}
	})
	for i := 0; i < 8; i++ {
		j, err := c.Start(ctx(t), "debug.cancel_probe", map[string]any{"timeout_ms": 10000})
		if err != nil {
			t.Fatal(err)
		}
		busy = append(busy, j)
	}
	queued, err := c.Start(ctx(t), "debug.progress", map[string]any{"steps": 1})
	if err != nil {
		t.Fatal(err)
	}
	r, err := queued.Cancel(ctx(t))
	if err != nil || !r.Cancelled || r.Detached {
		t.Fatalf("Cancel of a queued job = %+v, %v", r, err)
	}
	if err := queued.Wait(ctx(t), nil); !rust.IsCode(err, rust.CodeCancelled) {
		t.Errorf("the queued job's result = %v, want dispatch_cancelled", err)
	}
	for _, j := range busy {
		if r, err := j.Cancel(ctx(t)); err != nil || !r.Cancelled {
			t.Errorf("Cancel of a running probe = %+v, %v", r, err)
		}
	}
	busy = nil
}

// The desktop shell resolves its directories through settings.host_paths before anything loads; the real settings host answers it from the HostOptions document the launcher hands over.
func TestBridgeResolvesHostPathsFromTheHostOptionsDocument(t *testing.T) {
	dir := t.TempDir()
	state := filepath.Join(dir, "state")
	if err := os.Mkdir(state, 0o700); err != nil {
		t.Fatal(err)
	}
	options := filepath.Join(dir, "runtime-options.json")
	doc, _ := json.Marshal(map[string]string{"preferences_directory": state, "resources": filepath.Join(dir, "resources")})
	if err := os.WriteFile(options, doc, 0o600); err != nil {
		t.Fatal(err)
	}
	// The bridge initializes the settings host with the document named here.
	t.Setenv(hostenv.EnvHostOptions, options)
	t.Setenv(hostenv.EnvStateDir, "")
	// The macOS resolver (crates/settings-host/src/macos_shell.rs) keeps the account session and the shell's own state in the settings bundle's Application Support directory under HOME, as the Tauri shell does; a temporary HOME keeps the bridge away from the user's real one.
	home := filepath.Join(dir, "home")
	if err := os.Mkdir(home, 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	c, _ := openBridge(t)
	paths, err := hostenv.ResolvePaths(ctx(t), hostenv.Env{Platform: hostenv.CurrentPlatform()}, c)
	if err != nil {
		t.Fatalf("ResolvePaths: %v", err)
	}
	if paths.PreferencesDirectory != state || paths.Resources != filepath.Join(dir, "resources") {
		t.Errorf("paths %+v, want the document's", paths)
	}
	if runtime.GOOS == "darwin" {
		support := filepath.Join(home, "Library", "Application Support")
		if filepath.Dir(paths.StateDirectory) != support || paths.AccountDirectory != paths.StateDirectory {
			t.Errorf("paths %+v, want the account and state directory to be the settings bundle's directory in %s", paths, support)
		}
	} else if paths.StateDirectory != state {
		t.Errorf("state directory %q, want the document's preferences directory %q", paths.StateDirectory, state)
	}
	if !filepath.IsAbs(paths.AccountDirectory) {
		t.Errorf("account directory %q is not absolute", paths.AccountDirectory)
	}
	var snapshot struct{ Revision uint64 }
	if err := c.Call(ctx(t), "load_preferences", paths.PreferencesDirectory, &snapshot); err != nil {
		t.Errorf("load_preferences in the resolved directory: %v", err)
	}
}

// heldPolls holds every waiting events.poll (the pump's) until open is closed, so the real core's ring overflows while the client is not reading. A poll with no wait, as NewClient makes to find the head, goes through.
type heldPolls struct {
	rust.Transport
	open chan struct{}
}

func (h heldPolls) Call(ctx context.Context, method string, params []byte) ([]byte, error) {
	var p struct {
		WaitMS int `json:"wait_ms"`
	}
	if method == "events.poll" && json.Unmarshal(params, &p) == nil && p.WaitMS > 0 {
		select {
		case <-h.open:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	return h.Transport.Call(ctx, method, params)
}

// The client's recovery from a dropped poll against the real ring: a job whose done event was evicted still ends with its real value, and listeners hear that events were lost.
func TestBridgeClientRecoversAJobAfterDroppedEvents(t *testing.T) {
	tr := rawBridge(t)
	gate := heldPolls{Transport: tr, open: make(chan struct{})}
	c, err := rust.NewClient(openCtx(t), gate, rust.Options{Graph: newSerial(t), PollWait: 100 * time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close() })
	var dropped atomic.Int32
	c.On(rust.EventDropped, func(rust.Event) { dropped.Add(1) })

	job, err := c.Start(ctx(t), "debug.progress", map[string]int{"steps": 3})
	if err != nil {
		t.Fatal(err)
	}
	// Let the job finish, then bury its events: deltas are never coalesced, so one job of 1500 steps pushes them out of the ring of 1024.
	time.Sleep(200 * time.Millisecond)
	flood, err := call(t, tr, "job.start", map[string]any{"method": "debug.progress", "params": map[string]any{"steps": 1500, "delta": true}})
	if err != nil {
		t.Fatal(err)
	}
	var started struct{ Job uint64 }
	_ = json.Unmarshal(flood, &started)
	deadline := time.Now().Add(20 * time.Second)
	for {
		_, err := call(t, tr, "job.result", map[string]uint64{"job": started.Job})
		if err == nil {
			break
		}
		if !rust.IsCode(err, rust.CodeJobPending) || time.Now().After(deadline) {
			t.Fatalf("the flood job = %v", err)
		}
		time.Sleep(20 * time.Millisecond)
	}
	close(gate.open)
	var out struct{ Steps int }
	if err := job.Wait(ctx(t), &out); err != nil || out.Steps != 3 {
		t.Fatalf("Wait after the drop = %+v, %v; want {Steps:3}", out, err)
	}
	eventually(t, "the dropped notice", func() bool { return dropped.Load() > 0 })
}
