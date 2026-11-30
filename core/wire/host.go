package wire

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"time"
)

// DefaultHostCallTimeout is how long HostCall waits for host.reply unless told otherwise, the Rust default (crates/host-api/src/dispatch/host_rpc.rs:16).
const DefaultHostCallTimeout = 20 * time.Second

// maxOpBytes is the longest op name host.serve accepts.
const maxOpBytes = 128

type hostReply struct {
	result json.RawMessage
	code   string // the error code the caller replied with; "" for a result
}

type pendingCall struct {
	op    string
	reply chan hostReply // buffered; receives exactly one reply
}

// hostRPC is calls from Go to the caller of Call, a port of crates/host-api/src/dispatch/host_rpc.rs: HostCall enqueues a host.call event, the caller performs the op and answers with host.reply. Only an op the caller declared with host.serve is ever enqueued; any other answers host_unavailable at once.
type hostRPC struct {
	mu      sync.Mutex
	served  map[string]bool
	next    uint64
	pending map[uint64]*pendingCall
	closed  bool
}

func (h *hostRPC) init() {
	h.served = map[string]bool{}
	h.next = 1
	h.pending = map[uint64]*pendingCall{}
}

// Serves reports whether the caller has declared op with host.serve.
func (c *Core) Serves(op string) bool {
	c.host.mu.Lock()
	defer c.host.mu.Unlock()
	return c.host.served[op]
}

// HostCall asks the caller to perform op with data and waits up to timeout (DefaultHostCallTimeout when 0) or ctx's end for its reply. It fails with an *Error: host_unavailable when no caller serves op or the caller withdrew it, host_timeout when no reply came in time, or the code the caller replied with.
func (c *Core) HostCall(ctx context.Context, op string, data any, timeout time.Duration) (json.RawMessage, error) {
	if timeout <= 0 {
		timeout = DefaultHostCallTimeout
	}
	h := &c.host
	h.mu.Lock()
	if h.closed || !h.served[op] {
		h.mu.Unlock()
		return nil, Fail(CodeHostUnavailable, map[string]any{"op": op})
	}
	id := h.next | c.tag
	h.next++
	call := &pendingCall{op: op, reply: make(chan hostReply, 1)}
	h.pending[id] = call
	h.mu.Unlock()
	c.Emit(EventHostCall, map[string]any{"call": id, "op": op, "data": data})
	t := time.NewTimer(timeout)
	defer t.Stop()
	select {
	case r := <-call.reply:
		if r.code != "" {
			return nil, Fail(r.code, map[string]any{"op": op})
		}
		return r.result, nil
	case <-t.C:
	case <-ctx.Done():
	}
	h.mu.Lock()
	delete(h.pending, id)
	h.mu.Unlock()
	// A reply that raced the deadline still counts.
	select {
	case r := <-call.reply:
		if r.code != "" {
			return nil, Fail(r.code, map[string]any{"op": op})
		}
		return r.result, nil
	default:
	}
	if err := ctx.Err(); err != nil && !errors.Is(err, context.DeadlineExceeded) {
		return nil, err
	}
	return nil, Fail(CodeHostTimeout, map[string]any{"op": op})
}

// answerLocked hands r to call id once and forgets the call.
func (h *hostRPC) answerLocked(id uint64, r hostReply) {
	if call := h.pending[id]; call != nil {
		delete(h.pending, id)
		call.reply <- r
	}
}

func (h *hostRPC) closeAll() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.closed = true
	for id := range h.pending {
		h.answerLocked(id, hostReply{code: CodeHostUnavailable})
	}
}

type serveParams struct {
	Ops *[]string `json:"ops"`
}

func decodeOps(name string, params json.RawMessage) ([]string, error) {
	var p serveParams
	if err := decodeParams(name, params, &p); err != nil {
		return nil, err
	}
	if p.Ops == nil {
		return nil, InvalidParams(name, "missing field `ops`")
	}
	return *p.Ops, nil
}

// serve answers host.serve {ops} with null, adding to the ops already declared.
func (h *hostRPC) serve(params json.RawMessage) (any, error) {
	const name = "host.serve"
	ops, err := decodeOps(name, params)
	if err != nil {
		return nil, err
	}
	for _, op := range ops {
		if op == "" || len(op) > maxOpBytes {
			return nil, InvalidParams(name, "each op must be 1 to 128 bytes")
		}
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, op := range ops {
		h.served[op] = true
	}
	return nil, nil
}

// unserve answers host.unserve {ops} with null, withdrawing declared ops; host calls still waiting for a withdrawn op end as host_unavailable, since the caller that would have answered them is gone.
func (h *hostRPC) unserve(params json.RawMessage) (any, error) {
	ops, err := decodeOps("host.unserve", params)
	if err != nil {
		return nil, err
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	withdrawn := map[string]bool{}
	for _, op := range ops {
		delete(h.served, op)
		withdrawn[op] = true
	}
	for id, call := range h.pending {
		if withdrawn[call.op] {
			h.answerLocked(id, hostReply{code: CodeHostUnavailable})
		}
	}
	return nil, nil
}

// reply answers host.reply {call, result?, error?} with null. A reply to a call that already ended, or was never made, is dropped.
func (h *hostRPC) reply(params json.RawMessage) (any, error) {
	const name = "host.reply"
	var p struct {
		Call   u53             `json:"call"`
		Result json.RawMessage `json:"result"`
		Error  *string         `json:"error"`
	}
	if err := decodeParams(name, params, &p); err != nil {
		return nil, err
	}
	if err := p.Call.require(name, "call"); err != nil {
		return nil, err
	}
	r := hostReply{result: p.Result}
	if p.Error != nil {
		if *p.Error == "" {
			return nil, InvalidParams(name, "error must not be empty")
		}
		r = hostReply{code: *p.Error}
	}
	if len(r.result) == 0 {
		r.result = json.RawMessage("null")
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	h.answerLocked(p.Call.v, r)
	return nil, nil
}
