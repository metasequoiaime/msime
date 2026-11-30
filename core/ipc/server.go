package ipc

import (
	"context"
	"encoding/json"
	"net"
	"sync"
	"time"

	"msime/core/wire"
)

// Caller 是独立 Go Core 的调用边界；Serve 不关闭业务拥有者。
type Caller interface {
	Call(context.Context, string, []byte) ([]byte, error)
}

type delivery struct {
	bytes []byte
	done  chan error
}
type pushKey struct{}

// Push 向发起本调用的连接推送消息；订阅应随 ctx 结束，不能保留其他连接的路由。
func Push(ctx context.Context, event string, data any) error {
	write, ok := ctx.Value(pushKey{}).(func([]byte) error)
	if !ok || event == "" {
		return ErrProtocol
	}
	raw, err := json.Marshal(EventPayload{Event: event, Data: data})
	if err != nil {
		return err
	}
	if len(raw) > MaxFrame {
		return ErrFrameTooLarge
	}
	return write(raw)
}

type EventPayload struct {
	Event string `json:"event"`
	Data  any    `json:"data"`
}

// Serve 接管 listener，连接关闭会取消其直接调用。普通请求和长轮询各有限额，慢轮询不会耗尽普通方法的名额。
func Serve(ctx context.Context, listener *Listener, caller Caller) error {
	if listener == nil || caller == nil {
		return ErrProtocol
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	var mu sync.Mutex
	connections := map[net.Conn]struct{}{}
	var active sync.WaitGroup
	limit := make(chan struct{}, 32)
	normal := make(chan struct{}, 32)
	polls := make(chan struct{}, 32)
	stopped := make(chan struct{})
	go func() {
		select {
		case <-ctx.Done():
			listener.stop()
		case <-stopped:
		}
	}()
	defer func() {
		cancel()
		close(stopped)
		listener.stop()
		mu.Lock()
		for conn := range connections {
			_ = conn.Close()
		}
		mu.Unlock()
		active.Wait()
		_ = listener.Close()
	}()
	for {
		conn, err := listener.Accept()
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return err
		}
		select {
		case limit <- struct{}{}:
		default:
			_ = conn.Close()
			continue
		}
		mu.Lock()
		connections[conn] = struct{}{}
		mu.Unlock()
		active.Add(1)
		go func() {
			defer active.Done()
			defer func() { <-limit; mu.Lock(); delete(connections, conn); mu.Unlock() }()
			serveConnection(ctx, conn, caller, normal, polls)
		}()
	}
}

func call(ctx context.Context, caller Caller, method string, params []byte) (envelope []byte) {
	defer func() {
		if recover() != nil {
			envelope = wire.EncodeErr(wire.Fail(wire.CodeInternal, nil))
		}
	}()
	raw, err := caller.Call(ctx, method, params)
	if err != nil {
		return wire.EncodeErr(wire.Fail(wire.CodeInternal, nil))
	}
	return raw
}

func serveConnection(parent context.Context, conn net.Conn, caller Caller, normal, polls chan struct{}) {
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	defer conn.Close()
	_ = conn.SetReadDeadline(time.Now().Add(ioTimeout))
	data, err := readFrame(conn)
	if err != nil {
		return
	}
	first, err := parseRequest(data)
	if err != nil || first.Method != "dispatch.describe" {
		return
	}
	describe := call(ctx, caller, first.Method, first.Params)
	_ = conn.SetWriteDeadline(time.Now().Add(ioTimeout))
	if err = writeFrame(conn, encodeResponse(first.ID, describe)); err != nil || !compatible(describe) {
		return
	}
	_ = conn.SetReadDeadline(time.Time{})
	out := make(chan delivery, 16)
	write := func(bytes []byte) error {
		message := delivery{bytes: bytes, done: make(chan error, 1)}
		select {
		case <-ctx.Done():
			return ErrClosed
		case out <- message:
		default:
			cancel()
			_ = conn.Close()
			return ErrBusy
		}
		select {
		case <-ctx.Done():
			return ErrClosed
		case err := <-message.done:
			return err
		}
	}
	var workers sync.WaitGroup
	workers.Add(1)
	go func() {
		defer workers.Done()
		for {
			select {
			case <-ctx.Done():
				return
			case message := <-out:
				_ = conn.SetWriteDeadline(time.Now().Add(ioTimeout))
				err := writeFrame(conn, message.bytes)
				message.done <- err
				if err != nil {
					cancel()
					_ = conn.Close()
					return
				}
			}
		}
	}()
	defer func() { cancel(); _ = conn.Close(); workers.Wait() }()
	callContext := context.WithValue(ctx, pushKey{}, write)
	local := make(chan struct{}, 16)
	last := first.ID
	for {
		data, err := readFrame(conn)
		if err != nil {
			return
		}
		r, err := parseRequest(data)
		if err != nil || r.ID <= last {
			return
		}
		last = r.ID
		pool := normal
		if r.Method == "events.poll" {
			pool = polls
		}
		select {
		case local <- struct{}{}:
		default:
			if write(encodeResponse(r.ID, wire.EncodeErr(wire.Fail("core_busy", nil)))) != nil {
				return
			}
			continue
		}
		select {
		case pool <- struct{}{}:
		default:
			<-local
			if write(encodeResponse(r.ID, wire.EncodeErr(wire.Fail("core_busy", nil)))) != nil {
				return
			}
			continue
		}
		workers.Add(1)
		go func(r request, pool chan struct{}) {
			defer workers.Done()
			defer func() { <-pool; <-local }()
			_ = write(encodeResponse(r.ID, call(callContext, caller, r.Method, r.Params)))
		}(r, pool)
	}
}
