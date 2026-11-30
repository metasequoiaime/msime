package rust

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/nsgo-dev/nsgo/core"
)

// ErrOwnerGone is what Owner.Start returns for a job that started after its scope went: the job has been cancelled, since no one is left to read it.
var ErrOwnerGone = errors.New("rust: the scope that started the job is gone")

// ownerStartTimeout bounds a job.start made for an Owner, which does not run on its scope's context.
const ownerStartTimeout = 30 * time.Second

// ownerCancelTimeout bounds the job.cancel an Owner sends.
const ownerCancelTimeout = 5 * time.Second

// Owner cancels the jobs a scope started once the scope goes. A page hears of a job's handle on the graph through rust.Do's done callback or Scope.Post, and both drop the call once the scope is disposed; job.start run on the scope's context can also fail with the context's error after Rust already queued the job. Either way a scope that goes while job.start is in flight never learns its job, so its cleanup cannot cancel it and the job runs on unread (an AI generation keeps spending the account's quota). Owner learns the job on the goroutine that started it instead, and cancels it there or from the scope's cleanup, whichever comes second.
type Owner struct {
	mu   sync.Mutex
	gone bool
	jobs []*Job
}

// NewOwner returns the owner of the jobs cx starts. Call it on the graph goroutine while cx's owner renders: the cleanup it registers runs when that owner is disposed or runs again.
func NewOwner(cx *core.Scope) *Owner {
	o := &Owner{}
	cx.Cleanup(o.dispose)
	return o
}

// Start is Client.Start for the owner's scope, called off the graph goroutine as Client.Start is. job.start runs on a context of its own, bounded by ownerStartTimeout, so a scope that goes meanwhile still gets the job back. A job that started after the scope went is cancelled at once and Start returns ErrOwnerGone; one still running when the scope goes is cancelled then.
func (o *Owner) Start(c *Client, method string, params any) (*Job, error) {
	ctx, stop := context.WithTimeout(context.Background(), ownerStartTimeout)
	defer stop()
	j, err := c.Start(ctx, method, params)
	if err != nil {
		return nil, err
	}
	o.mu.Lock()
	if o.gone {
		o.mu.Unlock()
		go cancelOwned(j)
		return nil, ErrOwnerGone
	}
	live := o.jobs[:0]
	for _, k := range o.jobs {
		if !finished(k) {
			live = append(live, k)
		}
	}
	o.jobs = append(live, j)
	o.mu.Unlock()
	return j, nil
}

// dispose cancels the jobs that are still running and makes later starts cancel theirs.
func (o *Owner) dispose() {
	o.mu.Lock()
	o.gone = true
	jobs := o.jobs
	o.jobs = nil
	o.mu.Unlock()
	for _, j := range jobs {
		if !finished(j) {
			go cancelOwned(j)
		}
	}
}

// finished reports whether j's done event arrived or its result was recovered.
func finished(j *Job) bool {
	select {
	case <-j.Done():
		return true
	default:
		return false
	}
}

func cancelOwned(j *Job) {
	ctx, stop := context.WithTimeout(context.Background(), ownerCancelTimeout)
	defer stop()
	_, _ = j.Cancel(ctx)
}
