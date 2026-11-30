package rust_test

import (
	"context"
	"encoding/json"
	"errors"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"

	"msime/settings-nsgo/internal/rust"
	"msime/settings-nsgo/internal/rust/rusttest"
)

// serial runs posted functions one at a time on a goroutine of its own, standing in for the NSGo graph goroutine. Once the test ends it runs what is already posted and drops what comes after, as a graph gone does: a client closed on the graph does not wait for its pump, whose last call may still post.
type serial struct {
	ch   chan func()
	stop chan struct{}
	done chan struct{}
}

func newSerial(t *testing.T) *serial {
	s := &serial{ch: make(chan func(), 1024), stop: make(chan struct{}), done: make(chan struct{})}
	go func() {
		defer close(s.done)
		for {
			select {
			case fn := <-s.ch:
				fn()
			case <-s.stop:
				for {
					select {
					case fn := <-s.ch:
						fn()
					default:
						return
					}
				}
			}
		}
	}()
	t.Cleanup(func() {
		close(s.stop)
		<-s.done
	})
	return s
}

func (s *serial) Post(fn func()) {
	select {
	case <-s.stop:
	case s.ch <- fn:
	}
}

// run runs fn on the serial goroutine and waits for it.
func (s *serial) run(fn func()) {
	done := make(chan struct{})
	s.Post(func() {
		defer close(done)
		fn()
	})
	<-done
}

func open(t *testing.T, c *rusttest.Core, opts rust.Options) (*rust.Client, *serial) {
	t.Helper()
	g := newSerial(t)
	opts.Graph = g
	if opts.PollWait == 0 {
		opts.PollWait = 200 * time.Millisecond
	}
	client, err := rust.NewClient(context.Background(), c, opts)
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	t.Cleanup(func() { _ = client.Close() })
	g.run(func() {}) // the graph goroutine's id is recorded by now
	return client, g
}

func ctx(t *testing.T) context.Context {
	c, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	t.Cleanup(cancel)
	return c
}

// openCtx bounds opening a real core. The first launch of a freshly built bridge or library can take several seconds while macOS scans the new binary (about 140 MB unoptimized), which says nothing about the contract, so opening gets more time than a call.
func openCtx(t *testing.T) context.Context {
	c, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	t.Cleanup(cancel)
	return c
}

func eventually(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func TestNewClientRejectsAnotherContract(t *testing.T) {
	tr := transportFunc(func(method string, _ []byte) []byte {
		if method == "dispatch.describe" {
			return []byte(`{"ok":true,"value":{"abi":3,"dispatch":2,"platform":"test","methods":[]}}`)
		}
		return []byte(`{"ok":false,"error":"dispatch_unknown_method"}`)
	})
	_, err := rust.NewClient(context.Background(), tr, rust.Options{Graph: newSerial(t)})
	if err == nil || !strings.Contains(err.Error(), "dispatch 2") {
		t.Fatalf("NewClient = %v, want an incompatible-core error", err)
	}
}

type transportFunc func(method string, params []byte) []byte

func (f transportFunc) Call(_ context.Context, method string, params []byte) ([]byte, error) {
	return f(method, params), nil
}
func (transportFunc) Close() error { return nil }

func TestCallDecodesValuesAndKeepsErrorMembers(t *testing.T) {
	core := rusttest.New(rusttest.Options{})
	core.Handle(rust.Method{Name: "echo"}, func(p json.RawMessage) (any, error) { return p, nil })
	core.Handle(rust.Method{Name: "throttled"}, func(json.RawMessage) (any, error) {
		return nil, rusttest.Failf("rate_limited", map[string]any{"retry_after_seconds": 42, "detail": "slow down"})
	})
	c, _ := open(t, core, rust.Options{})

	var out map[string]int
	if err := c.Call(ctx(t), "echo", map[string]int{"n": 7}, &out); err != nil || out["n"] != 7 {
		t.Fatalf("echo = %v, %v", out, err)
	}
	var null json.RawMessage
	if err := c.Call(ctx(t), "echo", nil, &null); err != nil || string(null) != "null" {
		t.Fatalf("echo(nil) = %s, %v; want null", null, err)
	}
	err := c.Call(ctx(t), "throttled", nil, nil)
	var re *rust.Error
	if !errors.As(err, &re) || re.Code != "rate_limited" {
		t.Fatalf("throttled = %v", err)
	}
	if n, ok := re.Uint("retry_after_seconds"); !ok || n != 42 {
		t.Errorf("retry_after_seconds = %d, %v", n, ok)
	}
	if re.String("detail") != "slow down" {
		t.Errorf("detail = %q", re.String("detail"))
	}
	if err := c.Call(ctx(t), "nope", nil, nil); !rust.IsCode(err, rust.CodeUnknownMethod) {
		t.Errorf("unknown method = %v", err)
	}
}

func TestBlockingCallsFailOnTheGraphGoroutine(t *testing.T) {
	core := rusttest.New(rusttest.Options{})
	core.Handle(rust.Method{Name: "echo"}, func(p json.RawMessage) (any, error) { return p, nil })
	core.HandleJob(rust.Method{Name: "work"}, func(*rusttest.Job, json.RawMessage) (any, error) { return 1, nil })
	c, g := open(t, core, rust.Options{})
	var callErr, startErr error
	g.run(func() {
		callErr = c.Call(context.Background(), "echo", 1, nil)
		_, startErr = c.Start(context.Background(), "work", nil)
	})
	if !errors.Is(callErr, rust.ErrGraphGoroutine) || !errors.Is(startErr, rust.ErrGraphGoroutine) {
		t.Fatalf("on the graph goroutine: Call = %v, Start = %v; want ErrGraphGoroutine", callErr, startErr)
	}
	if err := c.Call(ctx(t), "echo", 1, nil); err != nil {
		t.Fatalf("off the graph goroutine: %v", err)
	}
	job, err := c.Start(ctx(t), "work", nil)
	if err != nil {
		t.Fatal(err)
	}
	var waitErr error
	g.run(func() { waitErr = job.Wait(context.Background(), nil) })
	if !errors.Is(waitErr, rust.ErrGraphGoroutine) {
		t.Fatalf("Wait on the graph goroutine = %v", waitErr)
	}
}

func TestSessionStoreIsInjectedIntoStoreMethods(t *testing.T) {
	core := rusttest.New(rusttest.Options{})
	core.Handle(rust.Method{Name: "account", Store: true}, func(json.RawMessage) (any, error) { return nil, nil })
	core.Handle(rust.Method{Name: "notices"}, func(json.RawMessage) (any, error) { return nil, nil })
	core.HandleJob(rust.Method{Name: "community", Store: true}, func(*rusttest.Job, json.RawMessage) (any, error) { return nil, nil })
	c, _ := open(t, core, rust.Options{SessionStore: 9007199254740991})

	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(c.Call(ctx(t), "account", map[string]any{"action": map[string]string{"operation": "sessions_list"}}, nil))
	must(c.Call(ctx(t), "account", map[string]any{"directory": "/tmp/acct", "action": map[string]string{"operation": "x"}}, nil))
	must(c.Call(ctx(t), "notices", map[string]any{"directory": "/d"}, nil))
	job, err := c.Start(ctx(t), "community", map[string]any{"action": map[string]string{"operation": "resource_list"}})
	must(err)
	must(job.Wait(ctx(t), nil))

	calls := core.CallsTo("account")
	if !strings.Contains(string(calls[0].Params), `"session_store":9007199254740991`) {
		t.Errorf("account without a directory: %s, want session_store", calls[0].Params)
	}
	if strings.Contains(string(calls[1].Params), "session_store") {
		t.Errorf("account with a directory: %s, want no session_store", calls[1].Params)
	}
	if strings.Contains(string(core.CallsTo("notices")[0].Params), "session_store") {
		t.Errorf("a method without store got one: %s", core.CallsTo("notices")[0].Params)
	}
	if start := core.CallsTo("job.start")[0].Params; !strings.Contains(string(start), `"session_store":9007199254740991`) {
		t.Errorf("job.start of a store method: %s, want session_store in its params", start)
	}
}

func TestJobStreamsProgressAndTextThenResult(t *testing.T) {
	core := rusttest.New(rusttest.Options{})
	release := make(chan struct{})
	core.HandleJob(rust.Method{Name: "work"}, func(j *rusttest.Job, _ json.RawMessage) (any, error) {
		for i := 1; i <= 5; i++ {
			j.Progress(map[string]int{"done": i, "total": 5})
		}
		j.Delta("he")
		j.Delta("llo")
		<-release
		return map[string]string{"answer": "hello"}, nil
	})
	c, g := open(t, core, rust.Options{})
	root := core2Root(t, g)

	job, err := c.Start(ctx(t), "work", map[string]int{"n": 5})
	if err != nil {
		t.Fatal(err)
	}
	var progress func() json.RawMessage
	var text func() string
	g.run(func() {
		progress = job.Progress(root)
		text = job.Text(root)
	})
	eventually(t, "the streamed text", func() bool {
		var got string
		g.run(func() { got = text() })
		return got == "hello"
	})
	var p json.RawMessage
	g.run(func() { p = progress() })
	if string(p) != `{"done":5,"total":5}` {
		t.Errorf("progress = %s, want the last one", p)
	}
	close(release)
	var out struct{ Answer string }
	if err := job.Wait(ctx(t), &out); err != nil || out.Answer != "hello" {
		t.Fatalf("Wait = %+v, %v", out, err)
	}
	// The result is kept: a second Wait does not ask Rust again.
	if err := job.Wait(ctx(t), &out); err != nil {
		t.Fatal(err)
	}
	if n := len(core.CallsTo("job.result")); n != 1 {
		t.Errorf("job.result called %d times, want 1", n)
	}
}

// core2Root makes an NSGo root scope whose graph goroutine is g, for job listeners and signals.
func core2Root(t *testing.T, g *serial) *core.Scope {
	var root *core.Scope
	g.run(func() { root = core.NewRoot(core.RootOptions{Post: g.Post}) })
	t.Cleanup(func() { g.run(root.Dispose) })
	return root
}

func TestFailedJobReturnsTheCalleeError(t *testing.T) {
	core := rusttest.New(rusttest.Options{})
	core.HandleJob(rust.Method{Name: "work"}, func(*rusttest.Job, json.RawMessage) (any, error) {
		return nil, rusttest.Failf("network_unavailable", map[string]any{"detail": "offline"})
	})
	c, _ := open(t, core, rust.Options{})
	job, err := c.Start(ctx(t), "work", nil)
	if err != nil {
		t.Fatal(err)
	}
	err = job.Wait(ctx(t), nil)
	var re *rust.Error
	if !errors.As(err, &re) || re.Code != "network_unavailable" || re.String("detail") != "offline" {
		t.Fatalf("Wait = %v", err)
	}
}

func TestCancelReachesTheJob(t *testing.T) {
	core := rusttest.New(rusttest.Options{})
	core.HandleJob(rust.Method{Name: "download"}, func(j *rusttest.Job, _ json.RawMessage) (any, error) {
		<-j.Cancelled()
		return nil, rusttest.Failf("cancelled", nil)
	})
	c, _ := open(t, core, rust.Options{})
	job, err := c.Start(ctx(t), "download", nil)
	if err != nil {
		t.Fatal(err)
	}
	if !job.Cancellable {
		t.Error("job not cancellable")
	}
	r, err := job.Cancel(ctx(t))
	if err != nil || !r.Cancelled || r.Detached {
		t.Fatalf("Cancel = %+v, %v", r, err)
	}
	if err := job.Wait(ctx(t), nil); !rust.IsCode(err, "cancelled") {
		t.Fatalf("Wait = %v, want cancelled", err)
	}
}

// gatedPoll holds every waiting events.poll (the pump's) until open is closed, so events pile up in the core. A poll with no wait, as NewClient makes to find the head, goes through.
type gatedPoll struct {
	*rusttest.Core
	open chan struct{}
}

func (g gatedPoll) Call(ctx context.Context, method string, params []byte) ([]byte, error) {
	var p struct {
		WaitMS int `json:"wait_ms"`
	}
	if method == "events.poll" && json.Unmarshal(params, &p) == nil && p.WaitMS > 0 {
		select {
		case <-g.open:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	return g.Core.Call(ctx, method, params)
}

func TestDroppedEventsRecoverJobsAndTellListeners(t *testing.T) {
	core := rusttest.New(rusttest.Options{RingCapacity: 4})
	core.HandleJob(rust.Method{Name: "work"}, func(*rusttest.Job, json.RawMessage) (any, error) { return "done", nil })
	gate := gatedPoll{Core: core, open: make(chan struct{})}
	g := newSerial(t)
	c, err := rust.NewClient(context.Background(), gate, rust.Options{Graph: g, PollWait: 100 * time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close() })
	var dropped atomic.Int32
	c.On(rust.EventDropped, func(rust.Event) { dropped.Add(1) })

	job, err := c.Start(ctx(t), "work", nil)
	if err != nil {
		t.Fatal(err)
	}
	eventually(t, "the job to finish in the core", func() bool { return core.Finished(job.ID) })
	for i := 0; i < 10; i++ {
		core.Emit("noise", i)
	}
	close(gate.open)
	var out string
	if err := job.Wait(ctx(t), &out); err != nil || out != "done" {
		t.Fatalf("Wait after a drop = %q, %v", out, err)
	}
	eventually(t, "the dropped notice", func() bool { return dropped.Load() > 0 })
}

// goidForTest is the current goroutine's id, parsed from runtime.Stack's header.
func goidForTest() uint64 {
	var buf [64]byte
	n := runtime.Stack(buf[:], false)
	fields := strings.Fields(string(buf[:n]))
	if len(fields) < 2 {
		return 0
	}
	id, _ := strconv.ParseUint(fields[1], 10, 64)
	return id
}

func TestHostCallsAreAnsweredOffThePump(t *testing.T) {
	core := rusttest.New(rusttest.Options{})
	c, _ := open(t, core, rust.Options{})
	var mu sync.Mutex
	var opened []string
	c.ServeHost("open_url", func(_ context.Context, data json.RawMessage) (any, error) {
		var d struct{ URL string }
		if err := json.Unmarshal(data, &d); err != nil {
			return nil, err
		}
		mu.Lock()
		opened = append(opened, d.URL)
		mu.Unlock()
		return map[string]bool{"opened": true}, nil
	})
	c.ServeHost("explode", func(context.Context, json.RawMessage) (any, error) { panic("boom") })
	eventually(t, "host.serve", func() bool { return core.Served("open_url") && core.Served("explode") })

	res, err := core.HostCall("open_url", map[string]string{"url": "https://example.com/"}, 2*time.Second)
	if err != nil || string(res) != `{"opened":true}` {
		t.Fatalf("HostCall = %s, %v", res, err)
	}
	mu.Lock()
	if len(opened) != 1 || opened[0] != "https://example.com/" {
		t.Errorf("opened = %v", opened)
	}
	mu.Unlock()
	if _, err := core.HostCall("explode", nil, 2*time.Second); err == nil || !strings.Contains(err.Error(), "panicked") {
		t.Errorf("a panicking op = %v, want an error reply", err)
	}
	if _, err := core.HostCall("unserved", nil, time.Second); !rust.IsCode(err, rust.CodeHostUnavailable) {
		t.Errorf("an unserved op = %v, want host_unavailable", err)
	}

	// A slow op does not hold the pump: while it runs, other events keep arriving.
	release := make(chan struct{})
	running := make(chan struct{})
	c.ServeHost("slow", func(context.Context, json.RawMessage) (any, error) {
		close(running)
		<-release
		return "finished", nil
	})
	eventually(t, "host.serve of slow", func() bool { return core.Served("slow") })
	var changed atomic.Int32
	c.On(rust.EventPreferencesChanged, func(rust.Event) { changed.Add(1) })
	answered := make(chan json.RawMessage, 1)
	go func() {
		res, err := core.HostCall("slow", nil, 5*time.Second)
		if err != nil {
			t.Errorf("slow op = %v", err)
		}
		answered <- res
	}()
	<-running
	core.Emit(rust.EventPreferencesChanged, map[string]any{"directory": "/p", "revision": 2})
	eventually(t, "an event delivered while the slow op runs", func() bool { return changed.Load() == 1 })
	select {
	case <-answered:
		t.Fatal("the slow op was answered before it finished")
	default:
	}
	close(release)
	if res := <-answered; string(res) != `"finished"` {
		t.Errorf("slow op answered %s", res)
	}
}

// Rust hands a job's result out once; Waits racing for it must all get it, and later ones too, not dispatch_unknown_job.
func TestConcurrentWaitsShareOneResult(t *testing.T) {
	core := rusttest.New(rusttest.Options{})
	c, _ := open(t, core, rust.Options{})
	for i := 0; i < 20; i++ {
		release := make(chan struct{})
		core.HandleJob(rust.Method{Name: "work" + strconv.Itoa(i)}, func(*rusttest.Job, json.RawMessage) (any, error) {
			<-release
			return map[string]int{"n": 7}, nil
		})
		job, err := c.Start(ctx(t), "work"+strconv.Itoa(i), nil)
		if err != nil {
			t.Fatal(err)
		}
		const waiters = 4
		errs := make(chan error, waiters)
		for w := 0; w < waiters; w++ {
			go func() {
				var out struct{ N int }
				err := job.Wait(ctx(t), &out)
				if err == nil && out.N != 7 {
					err = errors.New("wrong value")
				}
				errs <- err
			}()
		}
		close(release)
		for w := 0; w < waiters; w++ {
			if err := <-errs; err != nil {
				t.Fatalf("round %d: a concurrent Wait = %v", i, err)
			}
		}
		if err := job.Wait(ctx(t), nil); err != nil {
			t.Fatalf("round %d: a later Wait = %v", i, err)
		}
	}
	if n := len(core.CallsTo("job.result")); n != 20 {
		t.Errorf("job.result called %d times for 20 jobs, want once each", n)
	}
}

// closingStart closes the client while job.start is still in the core, as a window closing during a Start does.
type closingStart struct {
	*rusttest.Core
	client atomic.Pointer[rust.Client]
}

func (s *closingStart) Call(ctx context.Context, method string, params []byte) ([]byte, error) {
	reply, err := s.Core.Call(ctx, method, params)
	if method == "job.start" {
		if c := s.client.Load(); c != nil {
			_ = c.Close()
		}
	}
	return reply, err
}

func (s *closingStart) Close() error { return nil }

func TestAStartOvertakenByCloseFailsInsteadOfHanging(t *testing.T) {
	core := rusttest.New(rusttest.Options{})
	core.HandleJob(rust.Method{Name: "work"}, func(*rusttest.Job, json.RawMessage) (any, error) { return 1, nil })
	tr := &closingStart{Core: core}
	c, err := rust.NewClient(context.Background(), tr, rust.Options{Graph: newSerial(t), PollWait: 50 * time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	tr.client.Store(c)
	job, err := c.Start(ctx(t), "work", nil)
	if !errors.Is(err, rust.ErrClosed) || job != nil {
		t.Fatalf("Start = %v, %v; want ErrClosed and no job that nothing would ever finish", job, err)
	}
}

// graphAnswered answers calls only on the graph goroutine, as Android's host channel does, and can hand a call over without waiting (Send), which Close uses there.
type graphAnswered struct {
	*rusttest.Core
	g    *serial
	mu   sync.Mutex
	sent []string
}

func (a *graphAnswered) Call(ctx context.Context, method string, params []byte) ([]byte, error) {
	type reply struct {
		b   []byte
		err error
	}
	ch := make(chan reply, 1)
	a.g.Post(func() {
		b, err := a.Core.Call(ctx, method, params)
		ch <- reply{b, err}
	})
	select {
	case r := <-ch:
		return r.b, r.err
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func (a *graphAnswered) Send(method string, params []byte) {
	a.mu.Lock()
	a.sent = append(a.sent, method)
	a.mu.Unlock()
	_, _ = a.Core.Call(context.Background(), method, params)
}

// Connect closes the client in a root scope cleanup, after which nothing posted to the root runs: the withdrawal must go out from the graph goroutine itself, without waiting for an answer the graph would have to deliver.
func TestCloseOnTheGraphSendsTheWithdrawal(t *testing.T) {
	core := rusttest.New(rusttest.Options{})
	g := newSerial(t)
	tr := &graphAnswered{Core: core, g: g}
	c, err := rust.NewClient(context.Background(), tr, rust.Options{Graph: g, PollWait: 50 * time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	g.run(func() {})
	c.ServeHost("open_url", func(context.Context, json.RawMessage) (any, error) { return nil, nil })
	eventually(t, "host.serve", func() bool { return core.Served("open_url") })
	if _, err := c.Watch(ctx(t), "/prefs", ""); err != nil {
		t.Fatal(err)
	}
	g.run(func() {
		if err := c.Close(); err != nil {
			t.Errorf("Close on the graph: %v", err)
		}
		// Sent by the time Close returns, while the caller's scope could still send.
		if core.Served("open_url") || len(core.Watched()) != 0 {
			t.Errorf("after Close: served %v, watched %v", core.Served("open_url"), core.Watched())
		}
	})
	tr.mu.Lock()
	defer tr.mu.Unlock()
	if len(tr.sent) != 2 || tr.sent[0] != "host.unserve" || tr.sent[1] != "events.unwatch" {
		t.Errorf("sent %v, want host.unserve then events.unwatch", tr.sent)
	}
}

// The core outlives a client where it is linked into the process, so a closing client withdraws its host ops: a later host_call falls back at once instead of waiting for a reply nobody sends.
func TestCloseWithdrawsServedOps(t *testing.T) {
	for _, onGraph := range []bool{false, true} {
		core := rusttest.New(rusttest.Options{})
		c, g := open(t, core, rust.Options{})
		c.ServeHost("open_url", func(context.Context, json.RawMessage) (any, error) { return nil, nil })
		eventually(t, "host.serve", func() bool { return core.Served("open_url") })
		if onGraph {
			// Connect closes the client from a scope cleanup, on the graph goroutine; Close must not block there on a transport that may answer through the graph.
			g.run(func() {
				if err := c.Close(); err != nil {
					t.Errorf("Close on the graph: %v", err)
				}
			})
		} else if err := c.Close(); err != nil {
			t.Fatalf("Close: %v", err)
		}
		eventually(t, "host.unserve", func() bool { return !core.Served("open_url") })
		if n := len(core.CallsTo("host.unserve")); n != 1 {
			t.Errorf("onGraph %v: %d host.unserve calls, want 1", onGraph, n)
		}
		if _, err := core.HostCall("open_url", nil, time.Second); !rust.IsCode(err, rust.CodeHostUnavailable) {
			t.Errorf("onGraph %v: a host call after close = %v, want host_unavailable", onGraph, err)
		}
	}
}

// A client that never served an op has nothing to withdraw.
func TestCloseWithoutServedOpsSendsNoUnserve(t *testing.T) {
	core := rusttest.New(rusttest.Options{})
	c, _ := open(t, core, rust.Options{})
	if err := c.Close(); err != nil {
		t.Fatal(err)
	}
	if n := len(core.CallsTo("host.unserve")); n != 0 {
		t.Errorf("%d host.unserve calls", n)
	}
}

func TestOnDeliversOnTheGraphUntilStopped(t *testing.T) {
	core := rusttest.New(rusttest.Options{})
	c, g := open(t, core, rust.Options{})
	var graphID atomic.Uint64
	g.run(func() { graphID.Store(goidForTest()) })
	var got atomic.Int32
	var onGraph atomic.Bool
	onGraph.Store(true)
	stop := c.On(rust.EventPreferencesChanged, func(ev rust.Event) {
		if goidForTest() != graphID.Load() {
			onGraph.Store(false)
		}
		got.Add(1)
	})
	core.Emit(rust.EventPreferencesChanged, map[string]any{"directory": "/p", "revision": 2})
	eventually(t, "the event", func() bool { return got.Load() == 1 })
	stop()
	seen := make(chan struct{})
	var once sync.Once
	c.On("marker", func(rust.Event) { once.Do(func() { close(seen) }) })
	core.Emit(rust.EventPreferencesChanged, map[string]any{"directory": "/p", "revision": 3})
	core.Emit("marker", nil)
	<-seen
	if got.Load() != 1 {
		t.Errorf("a stopped handler heard %d events", got.Load())
	}
	if !onGraph.Load() {
		t.Error("a handler ran off the graph goroutine")
	}
}

func TestCheckMethods(t *testing.T) {
	d := rust.Describe{Methods: []rust.Method{
		{Name: "save_preferences", Args: []rust.Arg{{"directory", rust.EncText}, {"expected_revision", rust.EncU64}, {"snapshot", rust.EncJSON}}, Job: rust.JobNever},
		{Name: "settings_dictionary", Job: rust.JobAllowed},
	}}
	if err := rust.CheckMethods(d,
		rust.Spec{Name: "save_preferences", Args: []rust.Arg{{"directory", rust.EncText}, {"expected_revision", rust.EncU64}, {"snapshot", rust.EncJSON}}},
		rust.Spec{Name: "settings_dictionary", Job: rust.JobAllowed},
	); err != nil {
		t.Fatalf("matching specs: %v", err)
	}
	err := rust.CheckMethods(d,
		rust.Spec{Name: "save_preferences", Args: []rust.Arg{{"directory", rust.EncJSON}, {"expected_revision", rust.EncU64}, {"snapshot", rust.EncJSON}}},
		rust.Spec{Name: "settings_dictionary", Job: rust.JobRequired},
		rust.Spec{Name: "missing"},
	)
	for _, want := range []string{"directory:text, want directory:json", `job "allowed", want "required"`, "missing: not described"} {
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("CheckMethods error %v lacks %q", err, want)
		}
	}
}

func TestADroppedPollResyncsToTheCoreHead(t *testing.T) {
	// The first polls see the core at sequence 5; then the core answers as one that started over, its head at 2 and the client's after past it.
	var polls atomic.Int32
	var resynced atomic.Bool
	tr := transportFunc(func(method string, params []byte) []byte {
		switch method {
		case "dispatch.describe":
			return []byte(`{"ok":true,"value":{"abi":3,"dispatch":1,"platform":"test","methods":[]}}`)
		case "events.poll":
			time.Sleep(5 * time.Millisecond)
			var p struct {
				After uint64 `json:"after"`
			}
			_ = json.Unmarshal(params, &p)
			if polls.Add(1) <= 2 {
				return []byte(`{"ok":true,"value":{"events":[],"next":5,"dropped":false}}`)
			}
			if p.After == 2 {
				resynced.Store(true)
				return []byte(`{"ok":true,"value":{"events":[],"next":2,"dropped":false}}`)
			}
			return []byte(`{"ok":true,"value":{"events":[],"next":2,"dropped":true}}`)
		}
		return []byte(`{"ok":false,"error":"dispatch_unknown_method"}`)
	})
	c, err := rust.NewClient(context.Background(), tr, rust.Options{Graph: newSerial(t), PollWait: 10 * time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close() })
	eventually(t, "a poll from the head the dropped poll reported", resynced.Load)
}

func TestAClientDoesNotReplayEventsFromBeforeItOpened(t *testing.T) {
	// The core outlives clients in one process: a client opened later must not see an earlier one's events, more than one poll's worth of them included.
	core := rusttest.New(rusttest.Options{})
	for i := 0; i < 300; i++ {
		core.Emit("old", i)
	}
	c, _ := open(t, core, rust.Options{})
	var old, fresh atomic.Int32
	c.On("old", func(rust.Event) { old.Add(1) })
	c.On("fresh", func(rust.Event) { fresh.Add(1) })
	core.Emit("fresh", nil)
	eventually(t, "the event emitted after opening", func() bool { return fresh.Load() == 1 })
	time.Sleep(50 * time.Millisecond)
	if n := old.Load(); n != 0 {
		t.Errorf("%d events from before the client opened were replayed", n)
	}
	// Handlers are added after the pump starts, so also check what the pump asked for: every waiting poll starts past the old events.
	for _, call := range core.CallsTo("events.poll") {
		var p struct {
			After  uint64 `json:"after"`
			WaitMS int    `json:"wait_ms"`
		}
		if err := json.Unmarshal(call.Params, &p); err != nil {
			t.Fatal(err)
		}
		if p.WaitMS > 0 && p.After < 300 {
			t.Errorf("the pump polled after %d, before the 300 events that predate it", p.After)
		}
	}
}

// polledAfter records how far the pump has read: the after of the latest waiting events.poll. The pump routes a poll's events before it polls again, so once after reaches a sequence number every event up to it has been routed. A job.start can be held until its job's done event has been routed, the order a fast job and a slow start produce.
type polledAfter struct {
	*rusttest.Core
	after atomic.Uint64
	// holdStart, when set, keeps job.start's answer until the pump has routed event seq.
	holdStart atomic.Uint64
}

func (p *polledAfter) Call(ctx context.Context, method string, params []byte) ([]byte, error) {
	if method == "events.poll" {
		var q struct {
			After  uint64 `json:"after"`
			WaitMS int    `json:"wait_ms"`
		}
		if json.Unmarshal(params, &q) == nil && q.WaitMS > 0 {
			p.after.Store(q.After)
		}
	}
	reply, err := p.Core.Call(ctx, method, params)
	if method == "job.start" {
		if seq := p.holdStart.Load(); seq != 0 {
			for p.after.Load() < seq {
				select {
				case <-ctx.Done():
					return nil, ctx.Err()
				case <-time.After(2 * time.Millisecond):
				}
			}
		}
	}
	return reply, err
}

// Job events of jobs this client never started (another caller's, or the late done of a job recovered after a drop) must not fill the buffer that keeps a starting job's events, or a fast job whose done is routed before Start registers it never finishes.
func TestStrayJobEventsDoNotCrowdOutAStartingJob(t *testing.T) {
	core := rusttest.New(rusttest.Options{RingCapacity: 4096})
	core.HandleJob(rust.Method{Name: "work"}, func(*rusttest.Job, json.RawMessage) (any, error) { return "done", nil })
	tr := &polledAfter{Core: core}
	g := newSerial(t)
	c, err := rust.NewClient(context.Background(), tr, rust.Options{Graph: g, PollWait: 100 * time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close() })

	const strays = 300
	for i := 0; i < strays; i++ {
		if _, err := core.Call(ctx(t), "job.start", []byte(`{"method":"work","params":null}`)); err != nil {
			t.Fatal(err)
		}
	}
	eventually(t, "the pump to route every stray job's done", func() bool { return tr.after.Load() >= strays })

	tr.holdStart.Store(strays + 1)
	job, err := c.Start(ctx(t), "work", nil)
	if err != nil {
		t.Fatal(err)
	}
	var out string
	if err := job.Wait(ctx(t), &out); err != nil || out != "done" {
		t.Fatalf("Wait for a job whose done beat its registration = %q, %v", out, err)
	}
}

// A watch is a declaration the core keeps for as long as it lives, which outlasts the client where the core is linked into the process; the client remembers its watches and Close ends those still running, once each.
func TestCloseUnwatchesTheClientsWatches(t *testing.T) {
	core := rusttest.New(rusttest.Options{})
	c, _ := open(t, core, rust.Options{})
	kept, err := c.Watch(ctx(t), "/kept", "")
	if err != nil {
		t.Fatal(err)
	}
	ended, err := c.Watch(ctx(t), "/ended", "/clipboard")
	if err != nil || kept == ended {
		t.Fatalf("Watch = %d, %v (first %d)", ended, err, kept)
	}
	if got := core.Watched(); len(got) != 2 {
		t.Fatalf("watched %v", got)
	}
	if err := c.Unwatch(ctx(t), ended); err != nil {
		t.Fatal(err)
	}
	if got := core.Watched(); len(got) != 1 || got[0] != "/kept" {
		t.Fatalf("watched %v after unwatching /ended", got)
	}
	if err := c.Close(); err != nil {
		t.Fatal(err)
	}
	if got := core.Watched(); len(got) != 0 {
		t.Errorf("still watched after Close: %v", got)
	}
	if n := len(core.CallsTo("events.unwatch")); n != 2 {
		t.Errorf("%d events.unwatch calls, want one per watch", n)
	}
	if _, err := c.Watch(ctx(t), "/late", ""); !errors.Is(err, rust.ErrClosed) {
		t.Errorf("Watch after Close = %v, want ErrClosed", err)
	}
	if calls := core.CallsTo("events.watch"); len(calls) != 2 || !strings.Contains(string(calls[1].Params), `"clipboard_directory":"/clipboard"`) {
		t.Errorf("events.watch calls %v", calls)
	}
}
