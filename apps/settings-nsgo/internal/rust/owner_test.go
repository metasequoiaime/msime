package rust_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/nsgo-dev/nsgo/core"

	"msime/settings-nsgo/internal/rust"
	"msime/settings-nsgo/internal/rust/rusttest"
)

// heldStart lets job.start reach the core, then holds its reply until release is closed, as a slow host channel does.
type heldStart struct {
	*rusttest.Core
	reached chan struct{}
	release chan struct{}
}

func (h *heldStart) Call(ctx context.Context, method string, params []byte) ([]byte, error) {
	reply, err := h.Core.Call(ctx, method, params)
	if method == "job.start" {
		close(h.reached)
		<-h.release
	}
	return reply, err
}

func (h *heldStart) Close() error { return nil }

// working answers "work" by waiting for its cancel, reporting it on cancelled.
func working(c *rusttest.Core, cancelled chan<- struct{}) {
	c.HandleJob(rust.Method{Name: "work"}, func(j *rusttest.Job, _ json.RawMessage) (any, error) {
		<-j.Cancelled()
		close(cancelled)
		return nil, rusttest.Failf("cancelled", nil)
	})
}

func ownedScope(t *testing.T, g *serial) (*core.Scope, *rust.Owner) {
	t.Helper()
	var root *core.Scope
	var o *rust.Owner
	g.run(func() {
		root = core.NewRoot(core.RootOptions{Post: g.Post})
		root.Run(func() { o = rust.NewOwner(root) })
	})
	return root, o
}

func TestAnOwnerCancelsAJobItsScopeLeftWhileStarting(t *testing.T) {
	c := rusttest.New(rusttest.Options{})
	cancelled := make(chan struct{})
	working(c, cancelled)
	tr := &heldStart{Core: c, reached: make(chan struct{}), release: make(chan struct{})}
	g := newSerial(t)
	client, err := rust.NewClient(context.Background(), tr, rust.Options{Graph: g})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.Close() })
	root, o := ownedScope(t, g)
	started := make(chan error, 1)
	go func() {
		_, err := o.Start(client, "work", nil)
		started <- err
	}()
	<-tr.reached
	g.run(root.Dispose)
	close(tr.release)
	if err := <-started; !errors.Is(err, rust.ErrOwnerGone) {
		t.Fatalf("Start = %v, want ErrOwnerGone", err)
	}
	select {
	case <-cancelled:
	case <-ctx(t).Done():
		t.Fatal("the job its scope left while starting was not cancelled")
	}
}

func TestAnOwnerCancelsARunningJobWhenItsScopeGoes(t *testing.T) {
	c := rusttest.New(rusttest.Options{})
	cancelled := make(chan struct{})
	working(c, cancelled)
	client, g := open(t, c, rust.Options{})
	root, o := ownedScope(t, g)
	if _, err := o.Start(client, "work", nil); err != nil {
		t.Fatal(err)
	}
	g.run(root.Dispose)
	select {
	case <-cancelled:
	case <-ctx(t).Done():
		t.Fatal("the running job was not cancelled")
	}
}

func TestAnOwnerLeavesFinishedJobsAlone(t *testing.T) {
	c := rusttest.New(rusttest.Options{})
	c.HandleJob(rust.Method{Name: "quick"}, func(*rusttest.Job, json.RawMessage) (any, error) { return 1, nil })
	client, g := open(t, c, rust.Options{})
	root, o := ownedScope(t, g)
	job, err := o.Start(client, "quick", nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := job.Wait(ctx(t), nil); err != nil {
		t.Fatal(err)
	}
	g.run(root.Dispose)
	if n := len(c.CallsTo("job.cancel")); n != 0 {
		t.Fatalf("job.cancel sent %d times for a finished job", n)
	}
}
