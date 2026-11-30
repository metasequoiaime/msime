package rust

import (
	"testing"

	"github.com/nsgo-dev/nsgo/core"
)

// syncPoster runs posted functions at once: the test's goroutine is the graph's.
type syncPoster struct{}

func (syncPoster) Post(fn func()) { fn() }

// A view that follows a job's text and renders again on every delta must not leave a listener behind each time.
func TestListenersLeaveWithTheirScope(t *testing.T) {
	root := core.NewRoot(core.RootOptions{Post: func(fn func()) { fn() }})
	defer root.Dispose()
	j := newJob(&Client{graph: syncPoster{}}, 1, false)
	var text func() string
	for i := 0; i < 50; i++ {
		view := root.Child()
		view.Run(func() { text = j.Text(view) })
		j.apply(Event{Type: EventJobDelta, Job: 1, Data: []byte(`{"text":"x"}`)})
		view.Dispose()
	}
	j.mu.Lock()
	left := len(j.onUpdate)
	j.mu.Unlock()
	if left != 0 {
		t.Errorf("%d listeners left after their scopes were disposed", left)
	}
	view := root.Child()
	view.Run(func() { text = j.Text(view) })
	j.apply(Event{Type: EventJobDelta, Job: 1, Data: []byte(`{"text":"y"}`)})
	if got := text(); len(got) != 51 || got[50] != 'y' {
		t.Errorf("a live follower reads %q", got)
	}
}
