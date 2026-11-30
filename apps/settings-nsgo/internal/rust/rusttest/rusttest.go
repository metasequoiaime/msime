// Package rusttest is an in-memory Rust core for tests, as net/http/httptest is a server: it implements rust.Transport and speaks wire contract v1's adapter methods (dispatch.describe, events.poll with long polling, events.watch, job.start/result/cancel, host.serve/unserve/reply) over handlers a test registers, and records every call so tests can assert request shapes. Only _test.go files import it; it never reaches the app binary.
package rusttest

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"sync"
	"time"

	"msime/settings-nsgo/internal/rust"
)

// Handler answers one method. A returned *rust.Error becomes a failed envelope with its code and extra members; any other error becomes {"ok":false,"error":err.Error()}.
type Handler func(params json.RawMessage) (any, error)

// JobHandler runs a method started with job.start, on a goroutine of its own.
type JobHandler func(job *Job, params json.RawMessage) (any, error)

// Call is one recorded call.
type Call struct {
	Method string
	Params json.RawMessage
}

// Job is a running job's side of the core: progress, deltas and cancellation.
type Job struct {
	ID        uint64
	core      *Core
	cancelled chan struct{}
	once      sync.Once
}

// Progress emits job.progress with data.
func (j *Job) Progress(data any) { j.core.emit(rust.EventJobProgress, j.ID, data) }

// Delta emits job.delta {text}.
func (j *Job) Delta(text string) {
	j.core.emit(rust.EventJobDelta, j.ID, map[string]string{"text": text})
}

// Emit emits an event of eventType tagged with the job, as a method's JobCtx::emit does (linux_setup.stage, linux_setup.output).
func (j *Job) Emit(eventType string, data any) { j.core.emit(eventType, j.ID, data) }

// Cancelled is closed once job.cancel ran for the job.
func (j *Job) Cancelled() <-chan struct{} { return j.cancelled }

type method struct {
	desc rust.Method
	fn   Handler
	job  JobHandler
}

type jobState struct {
	job      *Job
	done     bool
	envelope json.RawMessage
}

// Core is the in-memory core. Its zero value is not usable; call New.
type Core struct {
	mu      sync.Mutex
	cond    *sync.Cond
	methods map[string]method
	calls   []Call

	events  []entry
	seq     uint64
	oldest  uint64 // the seq of the oldest event still kept
	ringCap int

	nextJob uint64
	jobs    map[uint64]*jobState

	served    map[string]bool
	nextCall  uint64
	hostCalls map[uint64]chan hostReply

	nextWatch uint64
	watches   map[uint64]string

	closed bool
}

// entry is a kept event; delivered marks a progress event a poll has handed out, which a later progress no longer replaces.
type entry struct {
	ev        rust.Event
	delivered bool
}

type hostReply struct {
	result json.RawMessage
	err    string
}

// Options configure New.
type Options struct {
	// Platform is what dispatch.describe reports; "test" when empty.
	Platform string
	// RingCapacity is how many events the core keeps; 1024, as the real ring, when 0.
	RingCapacity int
}

// adapters are the adapter methods the core serves itself, described as the real dispatcher describes them.
var adapters = []string{"events.poll", "events.watch", "events.unwatch", "job.start", "job.result", "job.cancel", "host.serve", "host.unserve", "host.reply"}

// New returns a core offering only the adapter methods; add the rest with Handle and HandleJob.
func New(opts Options) *Core {
	c := &Core{
		methods:   map[string]method{},
		jobs:      map[uint64]*jobState{},
		served:    map[string]bool{},
		hostCalls: map[uint64]chan hostReply{},
		watches:   map[uint64]string{},
		ringCap:   opts.RingCapacity,
		oldest:    1,
	}
	if c.ringCap <= 0 {
		c.ringCap = 1024
	}
	c.cond = sync.NewCond(&c.mu)
	platform := opts.Platform
	if platform == "" {
		platform = "test"
	}
	c.Handle(rust.Method{Name: "dispatch.describe"}, func(json.RawMessage) (any, error) {
		c.mu.Lock()
		defer c.mu.Unlock()
		var ms []rust.Method
		for _, m := range c.methods {
			ms = append(ms, m.desc)
		}
		for _, name := range adapters {
			ms = append(ms, rust.Method{Name: name, Ret: "envelope", Job: rust.JobNever})
		}
		sort.Slice(ms, func(i, j int) bool { return ms[i].Name < ms[j].Name })
		return rust.Describe{ABI: rust.WantABI, Dispatch: rust.WantDispatch, Platform: platform, Methods: ms}, nil
	})
	return c
}

// Handle registers a synchronous method described by m.
func (c *Core) Handle(m rust.Method, fn Handler) {
	if m.Job == "" {
		m.Job = rust.JobNever
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.methods[m.Name] = method{desc: m, fn: fn}
}

// HandleJob registers a method that runs as a job (job "allowed" unless m says "required").
func (c *Core) HandleJob(m rust.Method, fn JobHandler) {
	if m.Job == "" {
		m.Job = rust.JobAllowed
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.methods[m.Name] = method{desc: m, job: fn}
}

// Calls returns every call so far, oldest first.
func (c *Core) Calls() []Call {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]Call(nil), c.calls...)
}

// CallsTo returns the recorded calls of method.
func (c *Core) CallsTo(method string) []Call {
	var out []Call
	for _, call := range c.Calls() {
		if call.Method == method {
			out = append(out, call)
		}
	}
	return out
}

// Served reports whether op was declared with host.serve.
func (c *Core) Served(op string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.served[op]
}

// Watched returns the preference directories events.watch is following.
func (c *Core) Watched() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	var out []string
	for _, d := range c.watches {
		out = append(out, d)
	}
	sort.Strings(out)
	return out
}

// Emit enqueues an event, as dispatch::emit_event does, waking any long poll.
func (c *Core) Emit(eventType string, data any) { c.emit(eventType, 0, data) }

func (c *Core) emit(eventType string, job uint64, data any) {
	raw, err := json.Marshal(data)
	if err != nil {
		panic(err)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if eventType == rust.EventJobProgress {
		// An undelivered progress of the same job is replaced, as the real ring coalesces it.
		for i := range c.events {
			e := &c.events[i]
			if e.ev.Type == rust.EventJobProgress && e.ev.Job == job && !e.delivered {
				e.ev.Data = raw
				c.cond.Broadcast()
				return
			}
		}
	}
	c.seq++
	c.events = append(c.events, entry{ev: rust.Event{Seq: c.seq, Type: eventType, Job: job, Data: raw}})
	if len(c.events) > c.ringCap {
		c.events = c.events[len(c.events)-c.ringCap:]
		c.oldest = c.events[0].ev.Seq
	}
	c.cond.Broadcast()
}

// HostCall calls the Go side's op as host_call does: it fails with host_unavailable unless op was served, emits host.call and waits for host.reply up to timeout (host_timeout).
func (c *Core) HostCall(op string, data any, timeout time.Duration) (json.RawMessage, error) {
	c.mu.Lock()
	if !c.served[op] {
		c.mu.Unlock()
		return nil, &rust.Error{Code: rust.CodeHostUnavailable}
	}
	c.nextCall++
	id := c.nextCall
	ch := make(chan hostReply, 1)
	c.hostCalls[id] = ch
	c.mu.Unlock()
	c.Emit(rust.EventHostCall, map[string]any{"call": id, "op": op, "data": data})
	select {
	case r := <-ch:
		if r.err != "" {
			return nil, errors.New(r.err)
		}
		return r.result, nil
	case <-time.After(timeout):
		c.mu.Lock()
		delete(c.hostCalls, id)
		c.mu.Unlock()
		return nil, &rust.Error{Code: rust.CodeHostTimeout}
	}
}

// Finished reports whether job id has returned and emitted job.done, its result not yet taken.
func (c *Core) Finished(id uint64) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	st, ok := c.jobs[id]
	return ok && st.done
}

// Close wakes every long poll and makes later calls fail.
func (c *Core) Close() error {
	c.mu.Lock()
	c.closed = true
	c.cond.Broadcast()
	c.mu.Unlock()
	return nil
}

// Call implements rust.Transport.
func (c *Core) Call(ctx context.Context, name string, params []byte) ([]byte, error) {
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return nil, rust.ErrClosed
	}
	if len(params) == 0 {
		params = []byte("null")
	}
	c.calls = append(c.calls, Call{Method: name, Params: append(json.RawMessage(nil), params...)})
	c.mu.Unlock()
	value, err := c.dispatch(ctx, name, params)
	return envelope(value, err), nil
}

func envelope(value any, err error) []byte {
	if err == nil {
		b, merr := json.Marshal(map[string]any{"ok": true, "value": value})
		if merr != nil {
			panic(merr)
		}
		return b
	}
	out := map[string]any{"ok": false}
	var re *rust.Error
	if errors.As(err, &re) {
		for k, v := range re.Extra {
			out[k] = v
		}
		out["error"] = re.Code
	} else {
		out["error"] = err.Error()
	}
	b, merr := json.Marshal(out)
	if merr != nil {
		panic(merr)
	}
	return b
}

func invalid(method, detail string) error {
	return &rust.Error{Code: rust.CodeInvalidParams, Extra: map[string]json.RawMessage{
		"method": mustJSON(method), "detail": mustJSON(detail)}}
}

func mustJSON(v any) json.RawMessage {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return b
}

func (c *Core) dispatch(ctx context.Context, name string, params json.RawMessage) (any, error) {
	switch name {
	case "events.poll":
		return c.poll(ctx, params)
	case "events.watch":
		var p struct {
			Dir string `json:"preferences_directory"`
		}
		if json.Unmarshal(params, &p) != nil || p.Dir == "" {
			return nil, invalid(name, "preferences_directory")
		}
		c.mu.Lock()
		c.nextWatch++
		id := c.nextWatch
		c.watches[id] = p.Dir
		c.mu.Unlock()
		return map[string]uint64{"watch": id}, nil
	case "events.unwatch":
		var p struct {
			Watch uint64 `json:"watch"`
		}
		if json.Unmarshal(params, &p) != nil {
			return nil, invalid(name, "watch")
		}
		c.mu.Lock()
		delete(c.watches, p.Watch)
		c.mu.Unlock()
		return nil, nil
	case "host.serve":
		var p struct {
			Ops []string `json:"ops"`
		}
		if json.Unmarshal(params, &p) != nil {
			return nil, invalid(name, "ops")
		}
		c.mu.Lock()
		for _, op := range p.Ops {
			c.served[op] = true
		}
		c.mu.Unlock()
		return nil, nil
	case "host.unserve":
		var p struct {
			Ops []string `json:"ops"`
		}
		if json.Unmarshal(params, &p) != nil {
			return nil, invalid(name, "ops")
		}
		c.mu.Lock()
		for _, op := range p.Ops {
			delete(c.served, op)
		}
		c.mu.Unlock()
		return nil, nil
	case "host.reply":
		var p struct {
			Call   uint64          `json:"call"`
			Result json.RawMessage `json:"result"`
			Error  string          `json:"error"`
		}
		if json.Unmarshal(params, &p) != nil {
			return nil, invalid(name, "call")
		}
		c.mu.Lock()
		ch := c.hostCalls[p.Call]
		delete(c.hostCalls, p.Call)
		c.mu.Unlock()
		if ch != nil {
			ch <- hostReply{result: p.Result, err: p.Error}
		}
		return nil, nil
	case "job.start":
		return c.startJob(params)
	case "job.result":
		return c.jobResult(params)
	case "job.cancel":
		return c.cancelJob(params)
	}
	c.mu.Lock()
	m, ok := c.methods[name]
	c.mu.Unlock()
	if !ok {
		return nil, &rust.Error{Code: rust.CodeUnknownMethod, Extra: map[string]json.RawMessage{"method": mustJSON(name)}}
	}
	if m.fn == nil {
		if m.desc.Job == rust.JobRequired {
			return nil, &rust.Error{Code: rust.CodeRequiresJob, Extra: map[string]json.RawMessage{"method": mustJSON(name)}}
		}
		job := &Job{core: c, cancelled: make(chan struct{})}
		return m.job(job, params)
	}
	return m.fn(params)
}

func (c *Core) poll(ctx context.Context, params json.RawMessage) (any, error) {
	var p struct {
		After  uint64 `json:"after"`
		Max    int    `json:"max"`
		WaitMS int    `json:"wait_ms"`
	}
	if json.Unmarshal(params, &p) != nil || p.Max < 0 || p.Max > 256 || p.WaitMS < 0 || p.WaitMS > 25000 {
		return nil, invalid("events.poll", "after, max or wait_ms")
	}
	if p.Max == 0 {
		p.Max = 64
	}
	deadline := time.Now().Add(time.Duration(p.WaitMS) * time.Millisecond)
	stop := context.AfterFunc(ctx, func() {
		c.mu.Lock()
		c.cond.Broadcast()
		c.mu.Unlock()
	})
	defer stop()
	timer := time.AfterFunc(time.Until(deadline), func() {
		c.mu.Lock()
		c.cond.Broadcast()
		c.mu.Unlock()
	})
	defer timer.Stop()
	c.mu.Lock()
	defer c.mu.Unlock()
	for {
		dropped := p.After+1 < c.oldest && c.seq >= c.oldest
		out := []rust.Event{}
		for i := range c.events {
			e := &c.events[i]
			if e.ev.Seq > p.After && len(out) < p.Max {
				e.delivered = true
				out = append(out, e.ev)
			}
		}
		if len(out) > 0 || dropped || c.closed || ctx.Err() != nil || !time.Now().Before(deadline) {
			next := p.After
			if len(out) > 0 {
				next = out[len(out)-1].Seq
			} else if dropped {
				next = c.seq
			}
			return map[string]any{"events": out, "next": next, "dropped": dropped}, nil
		}
		c.cond.Wait()
	}
}

func (c *Core) startJob(params json.RawMessage) (any, error) {
	var p struct {
		Method string          `json:"method"`
		Params json.RawMessage `json:"params"`
	}
	if json.Unmarshal(params, &p) != nil || p.Method == "" {
		return nil, invalid("job.start", "method")
	}
	c.mu.Lock()
	m, ok := c.methods[p.Method]
	if !ok {
		c.mu.Unlock()
		return nil, &rust.Error{Code: rust.CodeUnknownMethod, Extra: map[string]json.RawMessage{"method": mustJSON(p.Method)}}
	}
	c.nextJob++
	job := &Job{ID: c.nextJob, core: c, cancelled: make(chan struct{})}
	state := &jobState{job: job}
	c.jobs[job.ID] = state
	c.mu.Unlock()
	go func() {
		var value any
		var err error
		if m.job != nil {
			value, err = m.job(job, p.Params)
		} else {
			value, err = m.fn(p.Params)
		}
		env := envelope(value, err)
		c.mu.Lock()
		state.done, state.envelope = true, env
		c.mu.Unlock()
		c.emit(rust.EventJobDone, job.ID, map[string]bool{"ok": err == nil})
	}()
	return map[string]any{"job": job.ID, "cancellable": m.job != nil}, nil
}

func (c *Core) jobResult(params json.RawMessage) (any, error) {
	var p struct {
		Job uint64 `json:"job"`
	}
	if json.Unmarshal(params, &p) != nil {
		return nil, invalid("job.result", "job")
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	st, ok := c.jobs[p.Job]
	if !ok {
		return nil, &rust.Error{Code: rust.CodeUnknownJob, Extra: map[string]json.RawMessage{"job": mustJSON(p.Job)}}
	}
	if !st.done {
		return nil, &rust.Error{Code: rust.CodeJobPending, Extra: map[string]json.RawMessage{"job": mustJSON(p.Job)}}
	}
	delete(c.jobs, p.Job)
	return json.RawMessage(st.envelope), nil
}

func (c *Core) cancelJob(params json.RawMessage) (any, error) {
	var p struct {
		Job uint64 `json:"job"`
	}
	if json.Unmarshal(params, &p) != nil {
		return nil, invalid("job.cancel", "job")
	}
	c.mu.Lock()
	st, ok := c.jobs[p.Job]
	c.mu.Unlock()
	if !ok {
		return nil, &rust.Error{Code: rust.CodeUnknownJob, Extra: map[string]json.RawMessage{"job": mustJSON(p.Job)}}
	}
	st.job.once.Do(func() { close(st.job.cancelled) })
	return map[string]bool{"cancelled": true, "detached": false}, nil
}

// Failf returns a failed envelope's error with code and extra members, for handlers.
func Failf(code string, extra map[string]any) error {
	e := &rust.Error{Code: code}
	if len(extra) > 0 {
		e.Extra = map[string]json.RawMessage{}
		for k, v := range extra {
			e.Extra[k] = mustJSON(v)
		}
	}
	return e
}

// String returns a description of the core's state for test failures.
func (c *Core) String() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return fmt.Sprintf("rusttest.Core{seq: %d, events: %d, jobs: %d}", c.seq, len(c.events), len(c.jobs))
}
