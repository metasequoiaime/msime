package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"sync"
	"time"
)

// child is the Rust core behind the bridge: a crates/host-bridge process (msime-host-bridge) spoken to over its stdio with the same line protocol the bridge itself serves. It is the router's fallback and, in recorder mode, the only backend. It inherits the bridge's environment, so HOME, MSIME_CLIENT_HOST_OPTIONS and the rest reach the Rust core as the caller set them, and its stderr is the bridge's.
type child struct {
	cmd   *exec.Cmd
	stdin io.WriteCloser

	writeMu sync.Mutex
	mu      sync.Mutex
	next    uint64
	waiting map[uint64]chan []byte
	err     error // set once the child's stdout ends
	done    chan struct{}

	closeOnce sync.Once
}

type childRequest struct {
	ID     uint64          `json:"id"`
	Method string          `json:"method"`
	Params json.RawMessage `json:"params"`
}

type childReply struct {
	ID       uint64          `json:"id"`
	Envelope json.RawMessage `json:"envelope"`
}

// maxLine bounds one line in either direction; an ai_skin_generate value is documented near 30 MiB.
const maxLine = 256 << 20

// childExitWait is how long Close waits for the child to exit after its input ends. The child itself gives the calls still running two seconds (crates/host-bridge/src/main.rs EXIT_GRACE), so this only kills a child that hangs past that.
const childExitWait = 3 * time.Second

func startChild(path string) (*child, error) {
	cmd := exec.Command(path)
	cmd.Stderr = os.Stderr
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("start %s: %w", path, err)
	}
	c := &child{cmd: cmd, stdin: stdin, waiting: map[uint64]chan []byte{}, done: make(chan struct{})}
	go c.read(stdout)
	return c, nil
}

// read delivers replies to their callers until stdout ends, then fails every caller still waiting.
func (c *child) read(stdout io.Reader) {
	sc := bufio.NewScanner(stdout)
	sc.Buffer(make([]byte, 64<<10), maxLine)
	for sc.Scan() {
		var r childReply
		if err := json.Unmarshal(sc.Bytes(), &r); err != nil || len(r.Envelope) == 0 {
			continue
		}
		c.mu.Lock()
		ch := c.waiting[r.ID]
		delete(c.waiting, r.ID)
		c.mu.Unlock()
		if ch != nil {
			ch <- append([]byte(nil), r.Envelope...)
		}
	}
	err := sc.Err()
	if err == nil {
		err = io.EOF
	}
	c.mu.Lock()
	c.err = fmt.Errorf("msime-core-bridge: the Rust host bridge exited: %w", err)
	c.waiting = map[uint64]chan []byte{}
	c.mu.Unlock()
	close(c.done)
}

// Call sends one call to the child and waits for its envelope.
func (c *child) Call(ctx context.Context, method string, params []byte) ([]byte, error) {
	p, err := c.send(method, params)
	if err != nil {
		return nil, err
	}
	return p.wait(ctx)
}

// pending is a call written to the child and not yet answered.
type pending struct {
	c  *child
	id uint64
	ch chan []byte
}

// send writes one call to the child's input. Once it returns, the call is the child's: ending its input afterwards still lets it answer.
func (c *child) send(method string, params []byte) (*pending, error) {
	if len(params) == 0 {
		params = []byte("null")
	}
	ch := make(chan []byte, 1)
	c.mu.Lock()
	if c.err != nil {
		err := c.err
		c.mu.Unlock()
		return nil, err
	}
	c.next++
	id := c.next
	c.waiting[id] = ch
	c.mu.Unlock()
	line, err := json.Marshal(childRequest{ID: id, Method: method, Params: params})
	if err != nil {
		c.forget(id)
		return nil, err
	}
	c.writeMu.Lock()
	_, err = c.stdin.Write(append(line, '\n'))
	c.writeMu.Unlock()
	if err != nil {
		c.forget(id)
		return nil, fmt.Errorf("msime-core-bridge: write to the Rust host bridge: %w", err)
	}
	return &pending{c, id, ch}, nil
}

// wait waits for the call's envelope.
func (p *pending) wait(ctx context.Context) ([]byte, error) {
	c := p.c
	select {
	case env := <-p.ch:
		return env, nil
	case <-c.done:
		select {
		case env := <-p.ch:
			return env, nil
		default:
		}
		c.mu.Lock()
		defer c.mu.Unlock()
		return nil, c.err
	case <-ctx.Done():
		c.forget(p.id)
		return nil, ctx.Err()
	}
}

func (c *child) forget(id uint64) {
	c.mu.Lock()
	delete(c.waiting, id)
	c.mu.Unlock()
}

// endInput closes the child's stdin: it answers the calls it already has, for up to its own grace period, and exits.
func (c *child) endInput() {
	c.writeMu.Lock()
	_ = c.stdin.Close()
	c.writeMu.Unlock()
}

// Close ends the child's input and reaps it, killing it if it outlives childExitWait.
func (c *child) Close() error {
	var err error
	c.closeOnce.Do(func() {
		c.endInput()
		select {
		case <-c.done:
		case <-time.After(childExitWait):
			_ = c.cmd.Process.Kill()
			<-c.done
		}
		if werr := c.cmd.Wait(); werr != nil {
			var exit *exec.ExitError
			if !errors.As(werr, &exit) {
				err = werr
			}
		}
	})
	return err
}
