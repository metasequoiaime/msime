package rust

import (
	"context"
	"encoding/json"
	"errors"
	"time"
)

// Event is one entry of events.poll: {seq, type, job?, data}.
type Event struct {
	Seq  uint64          `json:"seq"`
	Type string          `json:"type"`
	Job  uint64          `json:"job,omitempty"`
	Data json.RawMessage `json:"data"`
}

// Event types of wire contract v1, and EventDropped, which only the client sends.
const (
	EventJobProgress             = "job.progress"
	EventJobDelta                = "job.delta"
	EventJobDone                 = "job.done"
	EventHostCall                = "host.call"
	EventPreferencesChanged      = "preferences.changed"
	EventClipboardHistoryChanged = "clipboard_history.changed"
	EventLinuxSetupStage         = "linux_setup.stage"
	EventLinuxSetupOutput        = "linux_setup.output"
	// EventDropped tells listeners that events were lost (events.poll reported dropped), so whatever they mirror must be reloaded. It has no data.
	EventDropped = "events.dropped"
)

// pollBatch is events.poll's max: how many events one poll takes.
const pollBatch = 64

// maxPollBatch is the most events one events.poll may return.
const maxPollBatch = 256

// maxEarly bounds the job events kept, while a Start is in flight, for jobs not registered yet.
const maxEarly = 256

type pollResult struct {
	Events  []Event `json:"events"`
	Next    uint64  `json:"next"`
	Dropped bool    `json:"dropped"`
}

// pump long-polls events.poll after the given sequence on a goroutine of its own until the client closes, routing each event: job events to their jobs, host.call to a goroutine of its own, the rest to On's handlers on the graph goroutine. The pump itself blocks in the poll, but any event Rust enqueues wakes it.
func (c *Client) pump(after uint64) {
	defer close(c.pumped)
	backoff := retryMin
	for c.ctx.Err() == nil {
		var r pollResult
		err := c.call(c.ctx, "events.poll", map[string]any{"after": after, "max": pollBatch, "wait_ms": c.pollWait.Milliseconds()}, &r)
		if err != nil {
			if c.ctx.Err() != nil || errors.Is(err, ErrClosed) {
				return
			}
			if !sleep(c.ctx, backoff) {
				return
			}
			backoff = min(backoff*2, retryMax)
			continue
		}
		backoff = retryMin
		if r.Dropped {
			c.recoverJobs()
			c.dispatch(Event{Type: EventDropped})
		}
		for _, ev := range r.Events {
			c.route(ev)
		}
		// A dropped poll's next is the core's head even when it is behind after (a core that restarted under the same transport numbers its events from 1 again); keeping the larger after would report dropped forever.
		if r.Dropped || r.Next > after {
			after = r.Next
		}
	}
}

// The pump's backoff after a failed poll.
const (
	retryMin = 250 * time.Millisecond
	retryMax = 5 * time.Second
)

func sleep(ctx context.Context, d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
		return true
	case <-ctx.Done():
		return false
	}
}

func (c *Client) route(ev Event) {
	switch ev.Type {
	case EventHostCall:
		go c.answerHostCall(ev)
		return
	case EventJobProgress, EventJobDelta, EventJobDone:
		c.mu.Lock()
		j := c.jobs[ev.Job]
		if j == nil && c.starting > 0 && c.earlyN < maxEarly {
			c.early[ev.Job] = append(c.early[ev.Job], ev)
			c.earlyN++
		}
		c.mu.Unlock()
		if j != nil {
			j.apply(ev)
		}
	}
	c.dispatch(ev)
}

// recoverJobs asks job.result for every job still waiting, after a dropped poll may have lost their done events.
func (c *Client) recoverJobs() {
	c.mu.Lock()
	jobs := make([]*Job, 0, len(c.jobs))
	for _, j := range c.jobs {
		jobs = append(jobs, j)
	}
	c.mu.Unlock()
	for _, j := range jobs {
		j.recover(c.ctx)
	}
}
