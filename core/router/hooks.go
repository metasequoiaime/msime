package router

import (
	"context"
	"encoding/json"
	"fmt"

	"msime/core/wire"
)

// hookedJob is a job of a hooked method, remembered from its job.start until job.result returns its envelope, so the hooks run on that envelope exactly once.
type hookedJob struct {
	method   string
	params   []byte
	goRouted bool   // the Go core started it, so GoRouted hooks apply as well
	seq      uint64 // start order, for capHookedJobsLocked
}

// maxHookedJobs bounds the hooked jobs remembered for each core, the Go core's (GoTag ids) and the fallback's. A core keeps at most JobQueueLimit + JobWorkers + JobResultLimit jobs alive (crates/host-api/src/dispatch/jobs.rs:17-21), so past this many the oldest entries belong to jobs whose results were evicted or taken past the router (a Sender), and are dropped.
const maxHookedJobs = 1024

// after runs what follows a routed call's answer: the post hooks of a method, or the bookkeeping that applies them to job results. t is where the call went.
func (r *Router) after(ctx context.Context, t target, method string, params, reply []byte) []byte {
	switch method {
	case "job.start":
		r.noteJobStart(t, params, reply)
		return reply
	case "job.result":
		return r.takeJobResult(ctx, params, reply)
	case "job.cancel":
		r.noteJobCancel(params, reply)
		return reply
	}
	if wire.IsAdapter(method) {
		return reply
	}
	return runHooks(ctx, r.hooksFor(method, t == toCore), method, params, reply)
}

// hooksFor returns method's hooks in registration order: all of them where the Go core answered, else only those of scope Always.
func (r *Router) hooksFor(method string, goAnswered bool) []Hook {
	all := r.hooks[method]
	if goAnswered {
		return all
	}
	var out []Hook
	for _, h := range all {
		if h.Scope == Always {
			out = append(out, h)
		}
	}
	return out
}

// runHooks runs hooks in order, each on the envelope the one before returned. Empty params are null, as msime_client_call reads a zero length.
func runHooks(ctx context.Context, hooks []Hook, method string, params, envelope []byte) []byte {
	if len(hooks) == 0 {
		return envelope
	}
	if len(params) == 0 {
		params = []byte("null")
	}
	for _, h := range hooks {
		envelope = runHook(ctx, h, method, params, envelope)
	}
	return envelope
}

// runHook runs one hook, answering a panic as the Rust dispatcher's catch around each hook does (crates/host-api/src/dispatch/mod.rs:374-378, 578-580).
func runHook(ctx context.Context, h Hook, method string, params, envelope []byte) (out []byte) {
	defer func() {
		if recover() != nil {
			out = wire.EncodeErr(wire.Fail(wire.CodeInternal, nil))
		}
	}()
	return h.Fn(ctx, method, params, envelope)
}

// noteJobStart remembers a started job of a hooked method under the id job.start answered, Go-tagged or Rust. Any other started job forgets what its id was remembered for, so an id a restarted Rust core issues again never carries a stale hook.
func (r *Router) noteJobStart(t target, params, reply []byte) {
	e, err := wire.ParseEnvelope(reply)
	if err != nil || !e.OK {
		return
	}
	var started struct {
		Job *uint64 `json:"job"`
	}
	if json.Unmarshal(e.Value, &started) != nil || started.Job == nil {
		return
	}
	id := *started.Job
	// The core that answered ok already checked these params.
	var p struct {
		Method    string          `json:"method"`
		Params    json.RawMessage `json:"params"`
		RequestID *string         `json:"request_id"`
	}
	_ = json.Unmarshal(params, &p)
	goRouted := t == toCore
	hooks := r.hooksFor(p.Method, goRouted)
	r.jobsMu.Lock()
	defer r.jobsMu.Unlock()
	if len(hooks) == 0 {
		delete(r.hookedJobs, id)
		return
	}
	inner := []byte(p.Params)
	if len(inner) == 0 {
		inner = []byte("null")
	}
	if m, ok := r.core.Lookup(p.Method); goRouted && ok && m.RequestID {
		// The params the Go handler ran with, as the Rust hook sees the params its job ran with.
		if filled, err := wire.FillRequestID(inner, p.RequestID, id); err == nil {
			inner = filled
		}
	}
	r.jobSeq++
	r.hookedJobs[id] = hookedJob{method: p.Method, params: inner, goRouted: goRouted, seq: r.jobSeq}
	r.capHookedJobsLocked(id&GoTag != 0)
}

// capHookedJobsLocked drops the oldest hooked jobs of one core past maxHookedJobs.
func (r *Router) capHookedJobsLocked(goSide bool) {
	for {
		n := 0
		var oldest uint64
		var oldestSeq uint64
		for id, j := range r.hookedJobs {
			if (id&GoTag != 0) != goSide {
				continue
			}
			n++
			if oldestSeq == 0 || j.seq < oldestSeq {
				oldest, oldestSeq = id, j.seq
			}
		}
		if n <= maxHookedJobs {
			return
		}
		delete(r.hookedJobs, oldest)
	}
}

// jobID reads the job member of job.result or job.cancel params.
func jobID(params []byte) (uint64, bool) {
	var p struct {
		Job *uint64 `json:"job"`
	}
	if json.Unmarshal(params, &p) != nil || p.Job == nil {
		return 0, false
	}
	return *p.Job, true
}

// takeJobResult applies a hooked job's hooks to the envelope job.result returns for it, once, and forgets the job; a job.result that answers dispatch_unknown_job (the result was evicted or already taken) forgets it without running them, and one that answers dispatch_job_pending keeps it.
func (r *Router) takeJobResult(ctx context.Context, params, reply []byte) []byte {
	id, ok := jobID(params)
	if !ok {
		return reply
	}
	e, err := wire.ParseEnvelope(reply)
	if err != nil {
		return reply
	}
	r.jobsMu.Lock()
	j, hooked := r.hookedJobs[id]
	if hooked && (e.OK || e.Err.Code == wire.CodeUnknownJob) {
		delete(r.hookedJobs, id)
	}
	r.jobsMu.Unlock()
	if !hooked || !e.OK {
		return reply
	}
	envelope := runHooks(ctx, r.hooksFor(j.method, j.goRouted), j.method, j.params, e.Value)
	return fmt.Appendf(nil, `{"ok":true,"value":%s}`, envelope)
}

// noteJobCancel forgets a hooked job job.cancel cancelled. A job that already finished ({cancelled: false, detached: false}) or keeps running detached still produces its result, which the Rust core would hook, so it stays remembered.
func (r *Router) noteJobCancel(params, reply []byte) {
	id, ok := jobID(params)
	if !ok {
		return
	}
	e, err := wire.ParseEnvelope(reply)
	if err != nil || !e.OK {
		return
	}
	var ack struct {
		Cancelled bool `json:"cancelled"`
	}
	if json.Unmarshal(e.Value, &ack) != nil || !ack.Cancelled {
		return
	}
	r.jobsMu.Lock()
	delete(r.hookedJobs, id)
	r.jobsMu.Unlock()
}

// needsFallbackEnvelope reports whether Send must wait for the fallback's envelope rather than hand the call to a Sender: a hook of scope Always follows the method, or the call starts, finishes or cancels a hooked job.
func (r *Router) needsFallbackEnvelope(method string, params []byte) bool {
	switch method {
	case "job.start":
		var p struct {
			Method string `json:"method"`
		}
		return json.Unmarshal(params, &p) == nil && len(r.hooksFor(p.Method, false)) > 0
	case "job.result", "job.cancel":
		id, ok := jobID(params)
		if !ok {
			return false
		}
		r.jobsMu.Lock()
		defer r.jobsMu.Unlock()
		_, hooked := r.hookedJobs[id]
		return hooked
	}
	return !wire.IsAdapter(method) && len(r.hooksFor(method, false)) > 0
}
