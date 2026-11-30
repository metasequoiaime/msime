package wire

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"
	"time"
)

// Job limits, the Rust pool's (crates/host-api/src/dispatch/jobs.rs:17-21): eight jobs run at once and at most 64 wait, and a finished job's envelope is kept until job.result takes it or it is evicted, oldest first, once more than 128 are kept, once they total more than 128 MiB, or once one is older than 15 minutes.
const (
	JobWorkers     = 8
	JobQueueLimit  = 64
	JobResultLimit = 128
	JobResultBytes = 128 << 20
	JobResultAge   = 15 * time.Minute
	// unconfirmedCancelWindow 与 Rust dispatcher 的确认窗口一致。
	unconfirmedCancelWindow = time.Second
	unconfirmedCancelPoll   = 20 * time.Millisecond
)

// Job is a running job's side of the core: its id, its context, progress, deltas and other events. A Job of a method called directly, without job.start, has id 0 and its events go nowhere.
type Job struct {
	ID   uint64
	core *Core
	ctx  context.Context
}

// Context is cancelled once job.cancel reached the job or the core closed.
func (j *Job) Context() context.Context { return j.ctx }

// Progress emits job.progress with data; an older progress no poll has returned yet is replaced.
func (j *Job) Progress(data any) {
	if j.ID != 0 {
		j.core.emit(EventJobProgress, j.ID, mustJSON(data))
	}
}

// Delta emits job.delta {text}.
func (j *Job) Delta(text string) { j.Emit(EventJobDelta, map[string]string{"text": text}) }

// Emit emits an event of eventType tagged with the job, as a Rust method's JobCtx::emit does (linux_setup.stage, linux_setup.output).
func (j *Job) Emit(eventType string, data any) {
	if j.ID != 0 {
		j.core.emit(eventType, j.ID, mustJSON(data))
	}
}

// jobContextKey keys the Job a plain method (Handle) runs as in the context its handler receives.
type jobContextKey struct{}

// JobOf 返回普通处理器在 job.start 下运行时对应的任务，供处理器发送带任务标记的事件或读取任务状态。直接调用时返回 nil。普通处理器默认按 detached 确认取消，带 CancelPolicy 的方法可以选择其他确认方式。
func JobOf(ctx context.Context) *Job {
	job, _ := ctx.Value(jobContextKey{}).(*Job)
	if job == nil || job.ID == 0 {
		return nil
	}
	return job
}

type jobPhase int

const (
	jobQueued jobPhase = iota
	jobRunning
	jobDone
)

type jobEntry struct {
	phase       jobPhase
	cancel      context.CancelFunc
	cancellable bool
	cancelMode  CancelBehavior
	envelope    []byte
	finishedAt  time.Time
}

type jobs struct {
	mu       sync.Mutex
	next     uint64
	queued   int
	slots    chan struct{}
	entries  map[uint64]*jobEntry
	finished []uint64 // finished, untaken jobs in the order they finished
	bytes    int
}

func (js *jobs) init() {
	js.next = 1
	js.slots = make(chan struct{}, JobWorkers)
	js.entries = map[uint64]*jobEntry{}
}

// evictLocked drops the oldest finished results until at most JobResultLimit remain, they total at most JobResultBytes, and none is older than JobResultAge.
func (js *jobs) evictLocked(now time.Time) {
	for len(js.finished) > 0 {
		oldest := js.finished[0]
		e := js.entries[oldest]
		expired := e == nil || e.phase != jobDone || now.Sub(e.finishedAt) > JobResultAge
		if !expired && len(js.finished) <= JobResultLimit && js.bytes <= JobResultBytes {
			return
		}
		js.finished = js.finished[1:]
		js.forgetLocked(oldest)
	}
}

// forgetLocked drops a finished job's entry and returns its envelope; a job still queued or running stays.
func (js *jobs) forgetLocked(id uint64) []byte {
	e := js.entries[id]
	if e == nil || e.phase != jobDone {
		return nil
	}
	delete(js.entries, id)
	js.bytes -= len(e.envelope)
	return e.envelope
}

// finishLocked records a job's envelope; it reports false when the job already finished (cancelled while queued).
func (js *jobs) finishLocked(id uint64, envelope []byte) bool {
	e := js.entries[id]
	if e == nil || e.phase == jobDone {
		return false
	}
	now := time.Now()
	e.phase, e.envelope, e.finishedAt = jobDone, envelope, now
	e.cancel()
	js.bytes += len(envelope)
	js.finished = append(js.finished, id)
	js.evictLocked(now)
	return true
}

func (js *jobs) closeAll() {
	js.mu.Lock()
	defer js.mu.Unlock()
	for _, e := range js.entries {
		e.cancel()
	}
}

// startJob answers job.start {method, params, request_id?} with {job, cancellable}.
func (c *Core) startJob(params json.RawMessage) (any, error) {
	const name = "job.start"
	var p struct {
		Method    *string         `json:"method"`
		Params    json.RawMessage `json:"params"`
		RequestID *string         `json:"request_id"`
	}
	if err := decodeParams(name, params, &p); err != nil {
		return nil, err
	}
	if p.Method == nil {
		return nil, InvalidParams(name, "missing field `method`")
	}
	if p.RequestID != nil && !validRequestID(*p.RequestID) {
		return nil, InvalidParams(name, "request_id must match [A-Za-z0-9_-]{1,64}")
	}
	c.mu.Lock()
	m, ok := c.methods[*p.Method]
	c.mu.Unlock()
	if !ok {
		return nil, Fail(CodeUnknownMethod, map[string]any{"method": *p.Method})
	}
	if m.desc.Job == JobNever {
		return nil, InvalidParams(m.desc.Name, "this method does not run as a job")
	}
	inner := p.Params
	if len(inner) == 0 {
		inner = json.RawMessage("null")
	}
	js := &c.jobs
	js.mu.Lock()
	if js.queued >= JobQueueLimit {
		js.mu.Unlock()
		return nil, Fail(CodeBusy, nil)
	}
	id := js.next | c.tag
	js.next++
	if m.desc.RequestID {
		filled, err := fillRequestID(inner, p.RequestID, id)
		if err != nil {
			js.mu.Unlock()
			return nil, InvalidParams(m.desc.Name, err.Error())
		}
		inner = filled
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancelMode := CancelDetached
	if m.job != nil {
		cancelMode = CancelCooperative
	}
	if m.cancelPolicy != nil {
		cancelMode = m.cancelPolicy(inner)
	}
	cancellable := m.job != nil || cancelMode != CancelDetached
	e := &jobEntry{phase: jobQueued, cancel: cancel, cancellable: cancellable, cancelMode: cancelMode}
	js.entries[id] = e
	js.queued++
	js.mu.Unlock()
	job := &Job{ID: id, core: c, ctx: ctx}
	go c.work(m, job, e, inner)
	return map[string]any{"job": id, "cancellable": e.cancellable}, nil
}

// work waits for one of the JobWorkers slots, runs the job and records its envelope; a job cancelled while it waited never runs. Whoever takes a job out of the queue, work starting it or job.cancel finishing it, counts it out.
func (c *Core) work(m method, job *Job, e *jobEntry, params json.RawMessage) {
	js := &c.jobs
	select {
	case js.slots <- struct{}{}:
	case <-job.ctx.Done():
		// job.cancel finished it already, or the core closed.
		js.mu.Lock()
		finished := false
		if e.phase == jobQueued {
			js.queued--
			finished = js.finishLocked(job.ID, EncodeErr(Fail(CodeCancelled, map[string]any{"job": job.ID})))
		}
		js.mu.Unlock()
		if finished {
			c.emit(EventJobDone, job.ID, mustJSON(map[string]bool{"ok": false}))
		}
		return
	}
	defer func() { <-js.slots }()
	js.mu.Lock()
	if e.phase != jobQueued {
		js.mu.Unlock()
		return
	}
	js.queued--
	e.phase = jobRunning
	js.mu.Unlock()
	value, err := c.runWithPost(job.ctx, m, job, params)
	envelope := resultEnvelope(value, err)
	js.mu.Lock()
	js.finishLocked(job.ID, envelope)
	js.mu.Unlock()
	result, _ := ParseEnvelope(envelope)
	c.emit(EventJobDone, job.ID, mustJSON(map[string]bool{"ok": result.OK}))
}

// jobResult answers job.result {job} with the method's envelope as an object in value, once; dispatch_job_pending before it ends.
func (c *Core) jobResult(params json.RawMessage) (any, error) {
	const name = "job.result"
	var p struct {
		Job u53 `json:"job"`
	}
	if err := decodeParams(name, params, &p); err != nil {
		return nil, err
	}
	if err := p.Job.require(name, "job"); err != nil {
		return nil, err
	}
	id := p.Job.v
	js := &c.jobs
	js.mu.Lock()
	defer js.mu.Unlock()
	js.evictLocked(time.Now())
	e := js.entries[id]
	switch {
	case e == nil:
		return nil, Fail(CodeUnknownJob, map[string]any{"job": id})
	case e.phase != jobDone:
		return nil, Fail(CodeJobPending, map[string]any{"job": id})
	}
	for i, done := range js.finished {
		if done == id {
			js.finished = append(js.finished[:i:i], js.finished[i+1:]...)
			break
		}
	}
	envelope := js.forgetLocked(id)
	return envelopeValue(fmt.Appendf(nil, `{"ok":true,"value":%s}`, envelope)), nil
}

// cancelJob answers job.cancel {job} with {cancelled, detached}: a job still waiting never runs and ends dispatch_cancelled; a running job's context is cancelled, which stops a cooperative job, while any other keeps running detached; a finished job is left as it is.
func (c *Core) cancelJob(params json.RawMessage) (any, error) {
	const name = "job.cancel"
	var p struct {
		Job u53 `json:"job"`
	}
	if err := decodeParams(name, params, &p); err != nil {
		return nil, err
	}
	if err := p.Job.require(name, "job"); err != nil {
		return nil, err
	}
	id := p.Job.v
	js := &c.jobs
	js.mu.Lock()
	e := js.entries[id]
	if e == nil {
		js.mu.Unlock()
		return nil, Fail(CodeUnknownJob, map[string]any{"job": id})
	}
	switch e.phase {
	case jobDone:
		js.mu.Unlock()
		return map[string]bool{"cancelled": false, "detached": false}, nil
	case jobQueued:
		js.queued--
		js.finishLocked(id, EncodeErr(Fail(CodeCancelled, map[string]any{"job": id})))
		js.mu.Unlock()
		c.emit(EventJobDone, id, mustJSON(map[string]bool{"ok": false}))
		return map[string]bool{"cancelled": true, "detached": false}, nil
	}
	e.cancel()
	cancelMode := e.cancelMode
	js.mu.Unlock()
	switch cancelMode {
	case CancelCooperative:
		return map[string]bool{"cancelled": true, "detached": false}, nil
	case CancelUnconfirmed:
		if c.waitJobDone(id, unconfirmedCancelWindow) {
			return map[string]bool{"cancelled": true, "detached": false}, nil
		}
		return map[string]bool{"cancelled": false, "detached": false}, nil
	default:
		return map[string]bool{"cancelled": false, "detached": true}, nil
	}
}

func (c *Core) waitJobDone(id uint64, timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	for {
		c.jobs.mu.Lock()
		e := c.jobs.entries[id]
		done := e == nil || e.phase == jobDone
		c.jobs.mu.Unlock()
		if done {
			return true
		}
		if !time.Now().Before(deadline) {
			return false
		}
		time.Sleep(unconfirmedCancelPoll)
	}
}

// validRequestID is [A-Za-z0-9_-]{1,64}, the request id every Rust export that takes one accepts.
func validRequestID(id string) bool {
	if len(id) < 1 || len(id) > 64 {
		return false
	}
	for i := 0; i < len(id); i++ {
		b := id[i]
		if !('a' <= b && b <= 'z' || 'A' <= b && b <= 'Z' || '0' <= b && b <= '9' || b == '-' || b == '_') {
			return false
		}
	}
	return true
}

// FillRequestID returns the params job.start runs job id of a method described with RequestID on: object params that lack request_id get the given one, or job-<id>; anything else is returned as it is. core/router uses it to give a post hook the params the job ran with.
func FillRequestID(params json.RawMessage, given *string, id uint64) (json.RawMessage, error) {
	return fillRequestID(params, given, id)
}

// fillRequestID adds request_id to object params that lack one: the given id, or job-<id>.
func fillRequestID(params json.RawMessage, given *string, id uint64) (json.RawMessage, error) {
	var members map[string]json.RawMessage
	if json.Unmarshal(params, &members) != nil || members == nil {
		return params, nil
	}
	if _, has := members["request_id"]; has {
		return params, nil
	}
	filled := fmt.Sprintf("job-%d", id)
	if given != nil {
		filled = *given
	}
	members["request_id"] = mustJSON(filled)
	return marshal(members)
}
