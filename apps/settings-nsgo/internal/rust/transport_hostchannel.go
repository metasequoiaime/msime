//go:build android

package rust

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/nsgo-dev/nsgo/core"

	"msime/settings-nsgo/internal/hostenv"
	"msime/settings-nsgo/internal/platform"
)

// Host channel deadlines. A call never waits without one: a Java side that fails to reply would otherwise hang the caller and hold one of the app's 1024 host call slots for good.
const (
	hostCallTimeout = 120 * time.Second
	pollMargin      = 15 * time.Second
)

// hostChannelTransport sends each call to the Android host as msime.call {method, params} over NSGo's host channel; Java runs it on a worker pool through JNI and replies with the envelope string. Calls are bound to the root scope, because a host call's done callback never runs once the scope that made it is disposed (core/host.go). That also means no reply arrives once the root is gone, so Close releases every call still waiting with ErrClosed instead of leaving it to its deadline.
type hostChannelTransport struct {
	root *core.Scope
	once sync.Once
	done chan struct{} // closed by Close
}

func (t *hostChannelTransport) isClosed() bool {
	select {
	case <-t.done:
		return true
	default:
		return false
	}
}

// msimeCallData is msime.call's data.
func msimeCallData(method string, params []byte) map[string]any {
	return map[string]any{"method": method, "params": string(params)}
}

// callTimeout is how long the host may take: an events.poll's own wait plus a margin, else hostCallTimeout.
func callTimeout(method string, params []byte) time.Duration {
	if method != "events.poll" || len(params) == 0 {
		return hostCallTimeout
	}
	var p struct {
		WaitMS int64 `json:"wait_ms"`
	}
	if json.Unmarshal(params, &p) != nil || p.WaitMS <= 0 {
		return pollMargin
	}
	return time.Duration(p.WaitMS)*time.Millisecond + pollMargin
}

func (t *hostChannelTransport) Call(ctx context.Context, method string, params []byte) ([]byte, error) {
	if t.isClosed() {
		return nil, ErrClosed
	}
	type reply struct {
		result any
		err    error
	}
	replies := make(chan reply, 1)
	timeout := callTimeout(method, params)
	data := msimeCallData(method, params)
	t.root.Post(func() {
		t.root.CallHostTimeout(platform.NativeMsimeCall, data, timeout, func(result any, err error) {
			replies <- reply{result, err}
		})
	})
	select {
	case r := <-replies:
		if r.err != nil {
			return nil, fmt.Errorf("rust: %s: %w", platform.NativeMsimeCall, r.err)
		}
		s, ok := r.result.(string)
		if !ok {
			return nil, errors.New("rust: msime.call replied with a non-string envelope")
		}
		return []byte(s), nil
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-t.done:
		return nil, ErrClosed
	}
}

// Send hands a call to the host without waiting for its answer, for Client.Close on the graph goroutine: the client's withdrawal must leave while the root scope can still send, which is during the root's own cleanups. Call it on the graph goroutine.
func (t *hostChannelTransport) Send(method string, params []byte) {
	if t.isClosed() {
		return
	}
	t.root.CallHostTimeout(platform.NativeMsimeCall, msimeCallData(method, params), hostCallTimeout, nil)
}

// Close makes later calls fail with ErrClosed and releases the calls still waiting with it.
func (t *hostChannelTransport) Close() error {
	t.once.Do(func() { close(t.done) })
	return nil
}

// platformTransport is the Android transport: NSGo's host channel to the app's main process.
func platformTransport(_ hostenv.Env, root *core.Scope) (Transport, error) {
	if root == nil {
		return nil, errors.New("rust: the host channel transport needs the root scope")
	}
	return &hostChannelTransport{root: root, done: make(chan struct{})}, nil
}
