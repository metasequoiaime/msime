// Package instance keeps one settings window per user on desktop. The macOS launcher starts a new process for every click (createsNewApplicationInstance), and the Windows and Linux hosts start one per request, so the first process listens on a socket and each later one hands it its route and exits. Phones embed one app in their own process and need none of this.
package instance

import (
	"sync"
)

// Request is what a later instance sends the first: the route it was started with and its process id.
type Request struct {
	Route string `json:"route"`
	PID   int    `json:"pid"`
}

// reply is what the first instance answers: its process id, so a Windows caller can let it take the foreground (AllowSetForegroundWindow) before exiting.
type reply struct {
	PID int `json:"pid"`
}

// Instance is the primary instance's end. Its zero value delivers nothing and closes cleanly, as on phones.
type Instance struct {
	mu      sync.Mutex
	handler func(Request)
	pending []Request
	closeFn func() error
}

// OnRequest has fn hear every later instance's request, on a goroutine of the listener's; requests that came before are delivered at once. The shell posts them to the graph goroutine.
func (i *Instance) OnRequest(fn func(Request)) {
	i.mu.Lock()
	i.handler = fn
	pending := i.pending
	i.pending = nil
	i.mu.Unlock()
	for _, r := range pending {
		fn(r)
	}
}

// maxPending bounds the requests kept before the shell listens.
const maxPending = 16

func (i *Instance) deliver(r Request) {
	i.mu.Lock()
	fn := i.handler
	if fn == nil {
		if len(i.pending) == maxPending {
			i.pending = i.pending[1:]
		}
		i.pending = append(i.pending, r)
	}
	i.mu.Unlock()
	if fn != nil {
		fn(r)
	}
}

// Close stops listening and removes the socket.
func (i *Instance) Close() error {
	if i == nil || i.closeFn == nil {
		return nil
	}
	return i.closeFn()
}
