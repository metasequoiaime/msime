package ipc

import (
	"context"
	"encoding/json"
	"net"
	"sync"
	"time"

	"msime/core/base/serde"
	"msime/core/wire"
)

const ioTimeout = 5 * time.Second
const maxPending = 64

type Event struct {
	Event string          `json:"event"`
	Data  json.RawMessage `json:"data"`
}
type answer struct {
	envelope []byte
	err      error
}
type outgoing struct {
	ctx   context.Context
	bytes []byte
}

// Client 在一条连接上复用调用。取消只放弃该应答，不代表事务回滚；迟到应答不能交给后续调用。
type Client struct {
	conn    net.Conn
	mu      sync.Mutex
	next    uint64
	pending map[uint64]chan answer
	err     error
	done    chan struct{}
	out     chan outgoing
	events  chan Event
	wg      sync.WaitGroup
}

func connect(ctx context.Context, conn net.Conn) (*Client, error) {
	client := &Client{conn: conn, pending: make(map[uint64]chan answer), done: make(chan struct{}), out: make(chan outgoing, maxPending), events: make(chan Event, 64)}
	client.wg.Add(2)
	go client.read()
	go client.write()
	handshake, cancel := context.WithTimeout(ctx, ioTimeout)
	defer cancel()
	raw, err := client.Call(handshake, "dispatch.describe", nil)
	if err == nil && !compatible(raw) {
		err = ErrProtocol
	}
	if err != nil {
		_ = client.Close()
		return nil, err
	}
	return client, nil
}

// Events 交付连接推送；接收方来不及消费时关闭连接，不能静默丢掉配置变化。
func (client *Client) Events() <-chan Event { return client.events }

func (client *Client) Call(ctx context.Context, method string, params []byte) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	client.mu.Lock()
	if client.err != nil {
		err := client.err
		client.mu.Unlock()
		return nil, err
	}
	if len(client.pending) >= maxPending {
		client.mu.Unlock()
		return nil, ErrBusy
	}
	if client.next == wire.MaxU53 {
		client.mu.Unlock()
		return nil, ErrProtocol
	}
	id := client.next + 1
	body, err := encodeRequest(id, method, params)
	if err != nil {
		client.mu.Unlock()
		return nil, err
	}
	wait := make(chan answer, 1)
	client.next = id
	client.pending[id] = wait
	// 分配 id 和入队在同一临界区内，保证线上 id 严格递增；队列满时不阻塞读应答的 goroutine。
	select {
	case client.out <- outgoing{ctx, body}:
	default:
		delete(client.pending, id)
		client.mu.Unlock()
		return nil, ErrBusy
	}
	client.mu.Unlock()
	select {
	case result := <-wait:
		return result.envelope, result.err
	case <-ctx.Done():
		client.mu.Lock()
		delete(client.pending, id)
		client.mu.Unlock()
		return nil, ctx.Err()
	}
}

func (client *Client) fail(err error) {
	client.mu.Lock()
	if client.err != nil {
		client.mu.Unlock()
		return
	}
	client.err = err
	pending := client.pending
	client.pending = make(map[uint64]chan answer)
	close(client.done)
	client.mu.Unlock()
	_ = client.conn.Close()
	for _, wait := range pending {
		wait <- answer{err: err}
	}
}

func (client *Client) Close() error { client.fail(ErrClosed); client.wg.Wait(); return nil }

func (client *Client) write() {
	defer client.wg.Done()
	for {
		select {
		case <-client.done:
			return
		case message := <-client.out:
			if message.ctx.Err() != nil {
				continue
			}
			deadline := time.Now().Add(ioTimeout)
			if until, ok := message.ctx.Deadline(); ok && until.Before(deadline) {
				deadline = until
			}
			_ = client.conn.SetWriteDeadline(deadline)
			if err := writeFrame(client.conn, message.bytes); err != nil {
				client.fail(err)
				return
			}
		}
	}
}

func (client *Client) read() {
	defer client.wg.Done()
	defer close(client.events)
	for {
		data, err := readFrame(client.conn)
		if err != nil {
			client.fail(err)
			return
		}
		if !object(data) {
			client.fail(ErrProtocol)
			return
		}
		var reply response
		if serde.Parse(data, &reply) == nil && reply.ID != 0 {
			if _, err := wire.ParseEnvelope(reply.Envelope); err != nil {
				client.fail(ErrProtocol)
				return
			}
			client.mu.Lock()
			if reply.ID > client.next {
				client.mu.Unlock()
				client.fail(ErrProtocol)
				return
			}
			wait := client.pending[reply.ID]
			delete(client.pending, reply.ID)
			client.mu.Unlock()
			if wait != nil {
				wait <- answer{envelope: reply.Envelope}
			}
			continue
		}
		var push struct {
			_     serde.Serde     `serde:"CoreEvent,deny_unknown_fields"`
			Event string          `serde:"event"`
			Data  json.RawMessage `serde:"data"`
		}
		if serde.Parse(data, &push) != nil || push.Event == "" {
			client.fail(ErrProtocol)
			return
		}
		select {
		case client.events <- Event{push.Event, push.Data}:
		default:
			client.fail(ErrProtocol)
			return
		}
	}
}
