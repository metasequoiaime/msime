package rust

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"sync"

	"github.com/nsgo-dev/nsgo/core"
)

// Job is a long-running call started with job.start. Its progress and streamed text arrive as events; Wait takes its result once it is done.
type Job struct {
	ID          uint64
	Cancellable bool

	c *Client

	mu       sync.Mutex
	done     chan struct{} // closed once job.done arrived or the result was recovered
	closed   bool
	taken    bool          // the result was fetched with job.result
	result   []byte        // the callee's envelope, as job.result returned it
	err      error         // why the result could not be had
	fetching chan struct{} // while one take asks job.result, closed when it has its answer; nil otherwise
	progress json.RawMessage
	text     strings.Builder
	onUpdate []*listener // graph-side listeners, run after progress or text change
}

// listener is one Progress or Text follower; it is removed when its scope goes.
type listener struct {
	fn func()
}

func newJob(c *Client, id uint64, cancellable bool) *Job {
	return &Job{ID: id, Cancellable: cancellable, c: c, done: make(chan struct{})}
}

// Start starts method as a job with params, encoded as Call encodes them. Methods the contract marks JOB_REQUIRED fail with dispatch_requires_job when called synchronously, and must be started this way. It returns ErrGraphGoroutine on the graph goroutine.
func (c *Client) Start(ctx context.Context, method string, params any) (*Job, error) {
	if c.onGraph() {
		return nil, ErrGraphGoroutine
	}
	if c.closed.Load() {
		return nil, ErrClosed
	}
	inner, err := c.encode(method, params)
	if err != nil {
		return nil, err
	}
	if inner == nil {
		inner = []byte("null")
	}
	req, err := json.Marshal(struct {
		Method string          `json:"method"`
		Params json.RawMessage `json:"params"`
	}{method, inner})
	if err != nil {
		return nil, err
	}
	var res struct {
		Job         uint64 `json:"job"`
		Cancellable bool   `json:"cancellable"`
	}
	c.mu.Lock()
	c.starting++
	c.mu.Unlock()
	if err := c.callRaw(ctx, "job.start", req, &res); err != nil {
		c.mu.Lock()
		c.started()
		c.mu.Unlock()
		return nil, err
	}
	j := newJob(c, res.Job, res.Cancellable)
	c.mu.Lock()
	if c.closed.Load() {
		// Close ran while job.start was in the library: it has already failed the jobs it knew and stopped the pump, so this one would never hear its done event. Close sets closed before it takes c.mu to swap the jobs, so a Start that registers under c.mu without seeing closed is in the map Close fails.
		delete(c.early, j.ID)
		c.started()
		c.mu.Unlock()
		return nil, ErrClosed
	}
	c.jobs[j.ID] = j
	early := c.early[j.ID]
	delete(c.early, j.ID)
	c.earlyN -= len(early)
	c.started()
	c.mu.Unlock()
	for _, ev := range early {
		j.apply(ev)
	}
	return j, nil
}

// started ends a Start's window for early events, with c.mu held. Events of a job are only early while some Start may still register it; once none is in flight, whatever is left belongs to jobs no Start of this client will register (another caller's, or the late done of a job recovered after a drop) and is let go, so it never crowds out the next Start's events.
func (c *Client) started() {
	c.starting--
	if c.starting == 0 && c.earlyN > 0 {
		clear(c.early)
		c.earlyN = 0
	}
}

// apply records a job event from the pump.
func (j *Job) apply(ev Event) {
	j.mu.Lock()
	switch ev.Type {
	case EventJobProgress:
		j.progress = append(json.RawMessage(nil), ev.Data...)
	case EventJobDelta:
		var d struct {
			Text string `json:"text"`
		}
		if json.Unmarshal(ev.Data, &d) == nil {
			j.text.WriteString(d.Text)
		}
	case EventJobDone:
		j.finishLocked()
	}
	listeners := append([]*listener(nil), j.onUpdate...)
	j.mu.Unlock()
	if len(listeners) > 0 && ev.Type != EventJobDone {
		j.c.graph.Post(func() {
			for _, l := range listeners {
				j.mu.Lock()
				live := slices.Contains(j.onUpdate, l)
				j.mu.Unlock()
				if live {
					l.fn()
				}
			}
		})
	}
}

func (j *Job) finishLocked() {
	if !j.closed {
		j.closed = true
		close(j.done)
	}
}

// fail ends the job with err for every waiter.
func (j *Job) fail(err error) {
	j.mu.Lock()
	defer j.mu.Unlock()
	if !j.taken && j.err == nil {
		j.err = err
	}
	j.finishLocked()
}

// Progress returns the job's latest progress JSON (job.progress's data; resource_pack_install's is {phase, done, total}), following it on cx. Call it on the graph goroutine; the getter belongs to cx.
func (j *Job) Progress(cx *core.Scope) func() json.RawMessage {
	s := core.NewSignalFunc[json.RawMessage](cx, nil, func(a, b json.RawMessage) bool { return bytes.Equal(a, b) })
	read := func() {
		j.mu.Lock()
		p := j.progress
		j.mu.Unlock()
		s.Set(p)
	}
	// Listen before the first read: a report the pump applies in between then still posts a read, where reading first would miss it for good.
	j.listen(cx, read)
	read()
	return s.Get
}

// Text returns everything the job streamed so far with job.delta, following it on cx. Call it on the graph goroutine.
func (j *Job) Text(cx *core.Scope) func() string {
	s := core.NewSignal(cx, "")
	read := func() {
		j.mu.Lock()
		t := j.text.String()
		j.mu.Unlock()
		s.Set(t)
	}
	// Listen before the first read, as Progress does.
	j.listen(cx, read)
	read()
	return s.Get
}

// listen adds fn to the job's listeners until the owner running now is disposed, and then removes it, so a view that renders again on every update leaves no listeners behind.
func (j *Job) listen(cx *core.Scope, fn func()) {
	l := &listener{fn: fn}
	j.mu.Lock()
	j.onUpdate = append(j.onUpdate, l)
	j.mu.Unlock()
	cx.Cleanup(func() {
		j.mu.Lock()
		defer j.mu.Unlock()
		if i := slices.Index(j.onUpdate, l); i >= 0 {
			j.onUpdate = slices.Delete(j.onUpdate, i, i+1)
		}
	})
}

// Done is closed once the job has finished, its result ready for Wait.
func (j *Job) Done() <-chan struct{} {
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.done
}

// Wait blocks until the job is done and decodes the callee's value into out unless out is nil; a failed callee envelope is returned as *Error. The result is fetched from Rust once and kept, so Wait may be called again. It returns ErrGraphGoroutine on the graph goroutine.
func (j *Job) Wait(ctx context.Context, out any) error {
	if j.c.onGraph() {
		return ErrGraphGoroutine
	}
	for {
		select {
		case <-j.Done():
		case <-ctx.Done():
			return ctx.Err()
		}
		env, err := j.take(ctx)
		if IsCode(err, CodeJobPending) {
			// The job is not finished after all (a recovery raced it): wait for its real done event. Only the first waiter to notice re-arms the channel; the others pick up the new one.
			j.mu.Lock()
			if j.closed {
				j.closed = false
				j.done = make(chan struct{})
			}
			j.mu.Unlock()
			continue
		}
		if err != nil {
			return err
		}
		if !env.OK {
			return env.Err
		}
		if out == nil {
			return nil
		}
		return json.Unmarshal(env.Value, out)
	}
}

// take returns the job's result, fetching it with job.result the first time. job.result's value is the callee's envelope as a JSON object. Rust hands a result out once, so only one take asks at a time: the others wait for its answer and read what it kept, rather than asking again and being told the job is unknown.
func (j *Job) take(ctx context.Context) (envelope, error) {
	for {
		j.mu.Lock()
		if j.taken {
			raw := j.result
			j.mu.Unlock()
			return parseEnvelope(raw)
		}
		if j.err != nil {
			err := j.err
			j.mu.Unlock()
			return envelope{}, err
		}
		if f := j.fetching; f != nil {
			j.mu.Unlock()
			select {
			case <-f:
				continue
			case <-ctx.Done():
				return envelope{}, ctx.Err()
			}
		}
		f := make(chan struct{})
		j.fetching = f
		j.mu.Unlock()
		e, err := j.fetch(ctx)
		j.mu.Lock()
		j.fetching = nil
		j.mu.Unlock()
		close(f)
		return e, err
	}
}

// fetch asks job.result once and keeps what it answers, unless the answer is only that the job is still running or the wait ended.
func (j *Job) fetch(ctx context.Context) (envelope, error) {
	var raw json.RawMessage
	err := j.c.call(ctx, "job.result", map[string]uint64{"job": j.ID}, &raw)
	if err != nil {
		if IsCode(err, CodeJobPending) || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return envelope{}, err
		}
		j.mu.Lock()
		if !j.taken {
			j.err = err
		}
		j.mu.Unlock()
		j.c.forget(j.ID)
		return envelope{}, err
	}
	j.mu.Lock()
	j.taken, j.result, j.err = true, raw, nil
	j.mu.Unlock()
	j.c.forget(j.ID)
	return parseEnvelope(raw)
}

// recover fetches the result of a job whose done event may have been dropped: a finished job's result is kept and its waiters released; a running one keeps waiting for its done event.
func (j *Job) recover(ctx context.Context) {
	j.mu.Lock()
	if j.closed {
		j.mu.Unlock()
		return
	}
	j.mu.Unlock()
	if _, err := j.take(ctx); IsCode(err, CodeJobPending) || errors.Is(err, context.Canceled) {
		return
	}
	j.mu.Lock()
	j.finishLocked()
	j.mu.Unlock()
}

// CancelResult is job.cancel's value. Cancelled: the job will stop (it was still queued, its method watches for the cancel, or its cancel call was accepted; a target that cannot confirm counts only once Rust saw the job end). Detached: the method has no way to be cancelled and keeps running. Neither: the cancel was sent but the job had not ended when Rust stopped watching; its done event tells how it ended.
type CancelResult struct {
	Cancelled bool `json:"cancelled"`
	Detached  bool `json:"detached"`
}

// Cancel asks Rust to cancel the job through the method's cancel mapping. It may be called on any goroutine except the graph's.
func (j *Job) Cancel(ctx context.Context) (CancelResult, error) {
	if j.c.onGraph() {
		return CancelResult{}, ErrGraphGoroutine
	}
	var r CancelResult
	err := j.c.call(ctx, "job.cancel", map[string]uint64{"job": j.ID}, &r)
	return r, err
}

// forget stops routing events to job id once its result is taken.
func (c *Client) forget(id uint64) {
	c.mu.Lock()
	delete(c.jobs, id)
	c.mu.Unlock()
}
