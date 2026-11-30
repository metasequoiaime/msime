package wire

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"
)

func call(t *testing.T, c *Core, method string, params any) Envelope {
	t.Helper()
	var raw []byte
	if params != nil {
		raw = mustJSON(params)
	}
	out, err := c.Call(context.Background(), method, raw)
	if err != nil {
		t.Fatalf("%s: %v", method, err)
	}
	e, err := ParseEnvelope(out)
	if err != nil {
		t.Fatalf("%s: %v (%s)", method, err, out)
	}
	return e
}

func value[T any](t *testing.T, c *Core, method string, params any) T {
	t.Helper()
	e := call(t, c, method, params)
	if !e.OK {
		t.Fatalf("%s(%v) failed: %v", method, params, e.Err)
	}
	var v T
	if err := json.Unmarshal(e.Value, &v); err != nil {
		t.Fatalf("%s: decode %s: %v", method, e.Value, err)
	}
	return v
}

func failure(t *testing.T, c *Core, method string, params any) *Error {
	t.Helper()
	e := call(t, c, method, params)
	if e.OK {
		t.Fatalf("%s(%v) = %s, want a failure", method, params, e.Value)
	}
	return e.Err
}

type started struct {
	Job         uint64 `json:"job"`
	Cancellable bool   `json:"cancellable"`
}

func poll(t *testing.T, c *Core, after uint64, limit, waitMS int) Poll {
	t.Helper()
	return value[Poll](t, c, "events.poll", map[string]any{"after": after, "max": limit, "wait_ms": waitMS})
}

func TestEnvelopesAreTheRustDispatchersBytes(t *testing.T) {
	cases := []struct {
		got  []byte
		want string
	}{
		{EncodeOK(nil), `{"ok":true,"value":null}`},
		{EncodeOK(map[string]any{"b": "<&>", "a": 1}), `{"ok":true,"value":{"a":1,"b":"<&>"}}`},
		{EncodeOK(json.RawMessage(`{"z":1,"a":2}`)), `{"ok":true,"value":{"z":1,"a":2}}`},
		{EncodeErr(errors.New("boom")), `{"error":"boom","ok":false}`},
		{EncodeErr(InvalidParams("m", "d")), `{"detail":"d","error":"dispatch_invalid_params","method":"m","ok":false}`},
		{EncodeErr(&Error{Code: "c", Extra: map[string]json.RawMessage{"ok": json.RawMessage("true"), "error": json.RawMessage(`"x"`)}}), `{"error":"c","ok":false}`},
		{EncodeErr(&Error{Code: "c", Extra: map[string]json.RawMessage{"bad": json.RawMessage("{")}}), `{"error":"c","ok":false}`},
	}
	for _, tc := range cases {
		if string(tc.got) != tc.want {
			t.Errorf("got %s, want %s", tc.got, tc.want)
		}
	}
}

func TestDescribeListsAdaptersAndHandlersSorted(t *testing.T) {
	c := New(Options{Platform: "macos"})
	c.Handle(Method{Name: "b_sync", Args: []Arg{{"text", EncText}}}, func(context.Context, json.RawMessage) (any, error) { return nil, nil })
	c.HandleJob(Method{Name: "a_job", Job: JobRequired}, func(*Job, json.RawMessage) (any, error) { return nil, nil })
	d := value[Describe](t, c, "dispatch.describe", nil)
	if d.ABI != ABI || d.Dispatch != Dispatch || d.Platform != "macos" || d.SettingsHost != nil {
		t.Fatalf("describe header = %+v", d)
	}
	var names []string
	for _, m := range d.Methods {
		names = append(names, m.Name)
	}
	want := "a_job b_sync dispatch.describe events.poll host.reply host.serve host.unserve job.cancel job.result job.start"
	if got := strings.Join(names, " "); got != want {
		t.Fatalf("methods = %s, want %s", got, want)
	}
	raw := call(t, c, "dispatch.describe", nil).Value
	var members struct {
		Methods []map[string]json.RawMessage `json:"methods"`
	}
	if err := json.Unmarshal(raw, &members); err != nil {
		t.Fatal(err)
	}
	// Every member is present on every method, as the Rust dispatcher reports them.
	for _, m := range members.Methods {
		for _, k := range []string{"name", "shape", "args", "ret", "job", "cancel", "store", "writes_preferences"} {
			if _, ok := m[k]; !ok {
				t.Errorf("%s has no %s", m["name"], k)
			}
		}
	}
	if got := string(members.Methods[0]["cancel"]); got != `"cooperative"` {
		t.Errorf("a_job cancel = %s", got)
	}
	if got := string(members.Methods[2]["args"]); got != "null" {
		t.Errorf("dispatch.describe args = %s", got)
	}
	if f := failure(t, c, "dispatch.describe", map[string]int{"x": 1}); f.Code != CodeInvalidParams {
		t.Errorf("describe with params = %v", f)
	}
}

func TestCallsReachHandlersAndFailures(t *testing.T) {
	c := New(Options{})
	c.Handle(Method{Name: "echo"}, func(_ context.Context, p json.RawMessage) (any, error) { return p, nil })
	c.Handle(Method{Name: "fails"}, func(context.Context, json.RawMessage) (any, error) {
		return nil, Fail("settings_conflict", map[string]any{"revision": 7})
	})
	c.Handle(Method{Name: "panics"}, func(context.Context, json.RawMessage) (any, error) { panic("x") })
	c.HandleJob(Method{Name: "needs_job", Job: JobRequired}, func(*Job, json.RawMessage) (any, error) { return 1, nil })
	c.HandleJob(Method{Name: "may_job"}, func(j *Job, _ json.RawMessage) (any, error) {
		j.Progress(1) // goes nowhere when called directly
		return j.ID, nil
	})
	if got := value[string](t, c, "echo", "hi"); got != "hi" {
		t.Fatalf("echo = %q", got)
	}
	if got := value[any](t, c, "echo", nil); got != nil {
		t.Fatalf("echo(nil) = %v", got)
	}
	if f := failure(t, c, "fails", nil); f.Code != "settings_conflict" || string(f.Extra["revision"]) != "7" {
		t.Fatalf("fails = %v", f)
	}
	if f := failure(t, c, "panics", nil); f.Code != CodeInternal {
		t.Fatalf("panics = %v", f)
	}
	if f := failure(t, c, "nope", nil); f.Code != CodeUnknownMethod || string(f.Extra["method"]) != `"nope"` {
		t.Fatalf("nope = %v", f)
	}
	if f := failure(t, c, "needs_job", nil); f.Code != CodeRequiresJob {
		t.Fatalf("needs_job = %v", f)
	}
	if got := value[uint64](t, c, "may_job", nil); got != 0 {
		t.Fatalf("may_job called directly ran as job %d", got)
	}
	if p := poll(t, c, 0, 64, 0); len(p.Events) != 0 {
		t.Fatalf("a direct call emitted %v", p.Events)
	}
	_ = c.Close()
	if _, err := c.Call(context.Background(), "echo", nil); !errors.Is(err, ErrClosed) {
		t.Fatalf("after Close: %v", err)
	}
}

func TestPollValidatesLikeTheRustDispatcher(t *testing.T) {
	c := New(Options{})
	for _, tc := range []struct {
		params any
		detail string
	}{
		{map[string]any{"after": 0, "max": 0}, "max must be from 1 to 256"},
		{map[string]any{"after": 0, "max": 257}, "max must be from 1 to 256"},
		{map[string]any{"after": 0, "wait_ms": 25001}, "wait_ms must be from 0 to 25000"},
		{map[string]any{}, "missing field `after`"},
		{nil, "missing field `after`"},
		{map[string]any{"after": uint64(MaxU53) + 1}, "integer exceeds 2^53-1"},
		{map[string]any{"after": 0, "extra": 1}, `unknown field "extra"`},
	} {
		f := failure(t, c, "events.poll", tc.params)
		var detail string
		_ = json.Unmarshal(f.Extra["detail"], &detail)
		if f.Code != CodeInvalidParams || !strings.Contains(detail, tc.detail) {
			t.Errorf("poll(%v) = %v, want detail %q", tc.params, f, tc.detail)
		}
	}
	if p := value[Poll](t, c, "events.poll", map[string]any{"after": 0}); p.Next != 0 || p.Dropped || p.Events == nil {
		t.Fatalf("empty poll = %+v", p)
	}
}

func TestPollWaitsForAnEventAndForItsContext(t *testing.T) {
	c := New(Options{})
	go func() {
		time.Sleep(30 * time.Millisecond)
		c.Emit("preferences.changed", map[string]int{"revision": 2})
	}()
	start := time.Now()
	p := poll(t, c, 0, 64, 10000)
	if len(p.Events) != 1 || p.Events[0].Seq != 1 || p.Next != 1 || time.Since(start) > 5*time.Second {
		t.Fatalf("poll = %+v after %v", p, time.Since(start))
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan Poll, 1)
	go func() {
		out, _ := c.Call(ctx, "events.poll", mustJSON(map[string]any{"after": 1, "wait_ms": 25000}))
		e, _ := ParseEnvelope(out)
		var p Poll
		_ = json.Unmarshal(e.Value, &p)
		done <- p
	}()
	time.Sleep(20 * time.Millisecond)
	cancel()
	select {
	case p := <-done:
		if len(p.Events) != 0 || p.Next != 1 {
			t.Fatalf("cancelled poll = %+v", p)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("a cancelled poll kept waiting")
	}
}

func TestRingEvictsAndReportsDropped(t *testing.T) {
	c := New(Options{RingCapacity: 4})
	for i := range 6 {
		c.Emit("e", i)
	}
	p := poll(t, c, 0, 64, 0)
	if !p.Dropped || len(p.Events) != 4 || p.Events[0].Seq != 3 || p.Next != 6 {
		t.Fatalf("poll after eviction = %+v", p)
	}
	if p := poll(t, c, 2, 64, 0); p.Dropped {
		t.Fatalf("a poll from the newest evicted event was told dropped: %+v", p)
	}
	if p := poll(t, c, 1, 64, 0); !p.Dropped {
		t.Fatalf("a poll from before the newest evicted event was not told dropped: %+v", p)
	}
	// A sequence number the ring never issued: dropped, and next is the head.
	if p := poll(t, c, 99, 64, 0); !p.Dropped || p.Next != 6 || len(p.Events) != 0 {
		t.Fatalf("poll after 99 = %+v", p)
	}
	if p := poll(t, c, 0, 2, 0); len(p.Events) != 2 || p.Next != 4 {
		t.Fatalf("poll with max 2 = %+v", p)
	}
}

func TestForwardRenumbersAndPropagatesALoss(t *testing.T) {
	c := New(Options{})
	c.Emit("go", 0)
	c.Forward([]Event{{Seq: 41, Type: "rust", Data: mustJSON(1)}, {Seq: 42, Type: EventJobDone, Job: 7, Data: mustJSON(map[string]bool{"ok": true})}}, false)
	p := poll(t, c, 0, 64, 0)
	if len(p.Events) != 3 || p.Events[1].Seq != 2 || p.Events[2].Seq != 3 || p.Events[2].Job != 7 || p.Dropped {
		t.Fatalf("forwarded = %+v", p)
	}
	c.Forward([]Event{{Seq: 99, Type: "after-loss", Data: mustJSON(2)}}, true)
	p = poll(t, c, 3, 64, 0)
	if !p.Dropped || len(p.Events) != 1 || p.Events[0].Type != "after-loss" || p.Events[0].Seq != 5 || p.Next != 5 {
		t.Fatalf("after a loss = %+v", p)
	}
	if p := poll(t, c, 4, 64, 0); p.Dropped || len(p.Events) != 1 {
		t.Fatalf("a poll from the loss marker = %+v", p)
	}
	// A loss with nothing after it yet: dropped at once, and next moves past the marker so the next poll is clean.
	c.Forward(nil, true)
	p = poll(t, c, 5, 64, 0)
	if !p.Dropped || len(p.Events) != 0 || p.Next != 6 {
		t.Fatalf("a bare loss = %+v", p)
	}
	if p := poll(t, c, 6, 64, 0); p.Dropped {
		t.Fatalf("the loss was reported twice: %+v", p)
	}
}

func TestLossMarkerSurvivesEvictionOfOlderEvents(t *testing.T) {
	c := New(Options{RingCapacity: 3})
	c.Emit("a", 1)
	c.Emit("b", 2)
	c.Forward(nil, true) // seq 3 is the marker
	c.Emit("c", 3)
	c.Emit("d", 4) // pushes out seq 1, older than the marker
	if p := poll(t, c, 2, 64, 0); !p.Dropped {
		t.Fatalf("the loss after seq 2 was forgotten: %+v", p)
	}
}

func TestProgressCoalescesUntilDelivered(t *testing.T) {
	c := New(Options{})
	release := make(chan struct{})
	emitted := make(chan struct{})
	c.HandleJob(Method{Name: "work"}, func(j *Job, _ json.RawMessage) (any, error) {
		j.Progress(1)
		j.Progress(2)
		close(emitted)
		<-release
		return "done", nil
	})
	start := value[map[string]any](t, c, "job.start", map[string]any{"method": "work"})
	id := uint64(start["job"].(float64))
	if start["cancellable"] != true {
		t.Fatalf("start = %v", start)
	}
	<-emitted
	p := poll(t, c, 0, 64, 0)
	if len(p.Events) != 1 || p.Events[0].Type != EventJobProgress || string(p.Events[0].Data) != "2" || p.Events[0].Job != id {
		t.Fatalf("coalesced progress = %+v", p)
	}
	close(release)
	p = poll(t, c, p.Next, 64, 5000)
	if len(p.Events) != 1 || p.Events[0].Type != EventJobDone || string(p.Events[0].Data) != `{"ok":true}` {
		t.Fatalf("done = %+v", p)
	}
	res := call(t, c, "job.result", map[string]uint64{"job": id})
	if !res.OK || string(res.Value) != `{"ok":true,"value":"done"}` {
		t.Fatalf("job.result = %+v %s", res, res.Value)
	}
	if f := failure(t, c, "job.result", map[string]uint64{"job": id}); f.Code != CodeUnknownJob {
		t.Fatalf("second job.result = %v", f)
	}
}

func TestJobStartValidatesAndFillsRequestID(t *testing.T) {
	c := New(Options{IDTag: 1 << 52})
	got := make(chan json.RawMessage, 2)
	c.Handle(Method{Name: "sync_only"}, func(context.Context, json.RawMessage) (any, error) { return nil, nil })
	c.HandleJob(Method{Name: "with_id", RequestID: true}, func(_ *Job, p json.RawMessage) (any, error) {
		got <- p
		return nil, nil
	})
	if f := failure(t, c, "job.start", map[string]any{"method": "sync_only"}); f.Code != CodeInvalidParams || string(f.Extra["detail"]) != `"this method does not run as a job"` {
		t.Fatalf("sync_only = %v", f)
	}
	if f := failure(t, c, "job.start", map[string]any{"method": "absent"}); f.Code != CodeUnknownMethod {
		t.Fatalf("absent = %v", f)
	}
	if f := failure(t, c, "job.start", map[string]any{"method": "with_id", "request_id": "no spaces"}); f.Code != CodeInvalidParams {
		t.Fatalf("bad request_id = %v", f)
	}
	if f := failure(t, c, "job.start", map[string]any{}); f.Code != CodeInvalidParams {
		t.Fatalf("no method = %v", f)
	}
	start := value[started](t, c, "job.start", map[string]any{"method": "with_id", "params": map[string]any{}})
	if start.Job != 1<<52|1 {
		t.Fatalf("tagged job id = %#x", start.Job)
	}
	if p := <-got; string(p) != fmt.Sprintf(`{"request_id":"job-%d"}`, start.Job) {
		t.Fatalf("filled params = %s", p)
	}
	value[started](t, c, "job.start", map[string]any{"method": "with_id", "params": map[string]any{"x": 1}, "request_id": "abc"})
	if p := <-got; string(p) != `{"request_id":"abc","x":1}` {
		t.Fatalf("given request_id = %s", p)
	}
}

func TestCancelRunningQueuedAndFinishedJobs(t *testing.T) {
	c := New(Options{})
	block := make(chan struct{})
	defer close(block)
	running := make(chan struct{}, JobWorkers+1)
	c.HandleJob(Method{Name: "coop"}, func(j *Job, _ json.RawMessage) (any, error) {
		running <- struct{}{}
		<-j.Context().Done()
		return nil, j.Context().Err()
	})
	c.Handle(Method{Name: "stubborn", Job: JobAllowed}, func(context.Context, json.RawMessage) (any, error) {
		running <- struct{}{}
		<-block
		return nil, nil
	})
	start := func(m string) uint64 {
		return value[started](t, c, "job.start", map[string]any{"method": m}).Job
	}
	coop := start("coop")
	stubborn := start("stubborn")
	<-running
	<-running
	if got := value[map[string]bool](t, c, "job.cancel", map[string]uint64{"job": coop}); !got["cancelled"] || got["detached"] {
		t.Fatalf("cancel coop = %v", got)
	}
	if got := value[map[string]bool](t, c, "job.cancel", map[string]uint64{"job": stubborn}); got["cancelled"] || !got["detached"] {
		t.Fatalf("cancel stubborn = %v", got)
	}
	// Fill the other workers so the next job waits in the queue.
	for range JobWorkers - 1 {
		start("stubborn")
	}
	for range JobWorkers - 1 {
		<-running
	}
	waiting := start("coop")
	if got := value[map[string]bool](t, c, "job.cancel", map[string]uint64{"job": waiting}); !got["cancelled"] || got["detached"] {
		t.Fatalf("cancel queued = %v", got)
	}
	res := call(t, c, "job.result", map[string]uint64{"job": waiting})
	if string(res.Value) != fmt.Sprintf(`{"error":"dispatch_cancelled","job":%d,"ok":false}`, waiting) {
		t.Fatalf("queued job result = %s", res.Value)
	}
	if f := failure(t, c, "job.cancel", map[string]uint64{"job": waiting}); f.Code != CodeUnknownJob {
		t.Fatalf("cancel of a taken job = %v", f)
	}
	// The cooperative job ended once cancelled; a finished job is left as it is.
	for {
		e := call(t, c, "job.cancel", map[string]uint64{"job": coop})
		if string(e.Value) == `{"cancelled":false,"detached":false}` {
			break
		}
		time.Sleep(time.Millisecond)
	}
	if f := failure(t, c, "job.cancel", map[string]uint64{"job": 999}); f.Code != CodeUnknownJob {
		t.Fatalf("cancel unknown = %v", f)
	}
}

func TestJobQueueRefusesBeyondItsLimit(t *testing.T) {
	c := New(Options{})
	block := make(chan struct{})
	defer close(block)
	c.HandleJob(Method{Name: "wait"}, func(j *Job, _ json.RawMessage) (any, error) {
		select {
		case <-block:
		case <-j.Context().Done():
		}
		return nil, nil
	})
	busy := 0
	for range JobWorkers + JobQueueLimit + 8 {
		e := call(t, c, "job.start", map[string]any{"method": "wait"})
		if !e.OK {
			if e.Err.Code != CodeBusy {
				t.Fatalf("start = %v", e.Err)
			}
			busy++
		}
		// Let each job reach its worker or the queue before the next start counts the queue.
		time.Sleep(time.Millisecond)
	}
	if busy == 0 {
		t.Fatal("no start was refused with dispatch_busy")
	}
	_ = c.Close()
}

func TestJobResultsAreEvictedOldestFirst(t *testing.T) {
	c := New(Options{})
	c.Handle(Method{Name: "quick", Job: JobAllowed}, func(context.Context, json.RawMessage) (any, error) { return 1, nil })
	var ids []uint64
	for range JobResultLimit + 2 {
		id := value[started](t, c, "job.start", map[string]any{"method": "quick"}).Job
		ids = append(ids, id)
		// Wait for it to finish so they finish in order.
		for {
			if e := call(t, c, "job.cancel", map[string]uint64{"job": id}); e.OK && !strings.Contains(string(e.Value), `"detached":true`) {
				break
			}
			time.Sleep(time.Millisecond)
		}
	}
	if f := failure(t, c, "job.result", map[string]uint64{"job": ids[0]}); f.Code != CodeUnknownJob {
		t.Fatalf("the oldest result was kept: %v", f)
	}
	if e := call(t, c, "job.result", map[string]uint64{"job": ids[len(ids)-1]}); !e.OK {
		t.Fatalf("the newest result was evicted: %v", e.Err)
	}
}

func TestHostCallRoundTrip(t *testing.T) {
	c := New(Options{IDTag: 1 << 52})
	ctx := context.Background()
	if _, err := c.HostCall(ctx, "open_url", nil, time.Second); !isCode(err, CodeHostUnavailable) {
		t.Fatalf("undeclared op: %v", err)
	}
	if f := failure(t, c, "host.serve", map[string]any{"ops": []string{""}}); f.Code != CodeInvalidParams {
		t.Fatalf("empty op = %v", f)
	}
	if f := failure(t, c, "host.serve", map[string]any{}); f.Code != CodeInvalidParams {
		t.Fatalf("no ops = %v", f)
	}
	value[any](t, c, "host.serve", map[string]any{"ops": []string{"open_url", "pick"}})
	if !c.Serves("open_url") {
		t.Fatal("open_url not served")
	}
	go func() {
		p := poll(t, c, 0, 64, 5000)
		var d struct {
			Call uint64 `json:"call"`
		}
		_ = json.Unmarshal(p.Events[0].Data, &d)
		if d.Call&(1<<52) == 0 {
			t.Errorf("host call id %d is not tagged", d.Call)
		}
		value[any](t, c, "host.reply", map[string]any{"call": d.Call, "result": map[string]int{"n": 1}})
	}()
	got, err := c.HostCall(ctx, "open_url", map[string]string{"url": "https://example.invalid"}, 5*time.Second)
	if err != nil || string(got) != `{"n":1}` {
		t.Fatalf("HostCall = %s, %v", got, err)
	}
	c2 := New(Options{})
	value[any](t, c2, "host.serve", map[string]any{"ops": []string{"pick"}})
	go func() {
		p := poll(t, c2, 0, 64, 5000)
		var d struct {
			Call uint64 `json:"call"`
		}
		_ = json.Unmarshal(p.Events[0].Data, &d)
		value[any](t, c2, "host.reply", map[string]any{"call": d.Call, "error": "user_cancelled"})
	}()
	if _, err := c2.HostCall(ctx, "pick", nil, 5*time.Second); !isCode(err, "user_cancelled") {
		t.Fatalf("replied error: %v", err)
	}
	if f := failure(t, c2, "host.reply", map[string]any{"call": 1, "error": ""}); f.Code != CodeInvalidParams {
		t.Fatalf("empty error = %v", f)
	}
	// A call still waiting when its op is withdrawn ends host_unavailable at once.
	errs := make(chan error, 1)
	go func() {
		_, err := c2.HostCall(ctx, "pick", nil, 20*time.Second)
		errs <- err
	}()
	for !strings.Contains(c2.String(), "events: 2") {
		time.Sleep(time.Millisecond)
	}
	value[any](t, c2, "host.unserve", map[string]any{"ops": []string{"pick"}})
	select {
	case err := <-errs:
		if !isCode(err, CodeHostUnavailable) {
			t.Fatalf("withdrawn: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("a withdrawn op's call kept waiting")
	}
	value[any](t, c2, "host.serve", map[string]any{"ops": []string{"slow"}})
	if _, err := c2.HostCall(ctx, "slow", nil, 20*time.Millisecond); !isCode(err, CodeHostTimeout) {
		t.Fatalf("timeout: %v", err)
	}
}

func isCode(err error, code string) bool {
	var e *Error
	return errors.As(err, &e) && e.Code == code
}

func TestConcurrentEmittersKeepTheirOwnOrder(t *testing.T) {
	c := New(Options{RingCapacity: 1 << 14})
	const per = 2000
	var wg sync.WaitGroup
	for src := range 4 {
		wg.Go(func() {
			for i := range per {
				c.Emit(fmt.Sprintf("src%d", src), i)
			}
		})
	}
	wg.Wait()
	next := map[string]int{}
	var after uint64
	total := 0
	for total < 4*per {
		p := poll(t, c, after, MaxPollEvents, 0)
		if p.Dropped {
			t.Fatalf("dropped at %d", after)
		}
		for _, ev := range p.Events {
			var i int
			_ = json.Unmarshal(ev.Data, &i)
			if i != next[ev.Type] {
				t.Fatalf("%s: got %d, want %d", ev.Type, i, next[ev.Type])
			}
			next[ev.Type]++
			total++
		}
		after = p.Next
	}
}
