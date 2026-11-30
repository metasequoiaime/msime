package rust

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"sync"
	"time"
)

// stdioTransport drives crates/host-bridge (msime-host-bridge), which runs msime_client_call against the real Rust core: one JSON line per request on its stdin, {"id","method","params"}, and one per reply on its stdout, {"id","envelope"}. Replies arrive in any order, since the bridge runs requests on a thread pool. It exists for development and for CGO_ENABLED=0 go test against real Rust; it is selected only when MSIME_HOST_BRIDGE is set.
type stdioTransport struct {
	cmd   *exec.Cmd
	stdin io.WriteCloser

	writeMu sync.Mutex
	mu      sync.Mutex
	next    uint64
	waiting map[uint64]chan []byte
	err     error // set once the bridge's stdout ends
	done    chan struct{}

	closeOnce sync.Once
	closeErr  error
}

// bridgeExitGrace is how long Close waits for the bridge to exit at EOF before killing it; a long poll it is still serving may hold it for up to 25 s otherwise.
const bridgeExitGrace = 3 * time.Second

type bridgeRequest struct {
	ID     uint64          `json:"id"`
	Method string          `json:"method"`
	Params json.RawMessage `json:"params"`
}

type bridgeReply struct {
	ID       uint64          `json:"id"`
	Envelope json.RawMessage `json:"envelope"`
}

// maxBridgeLine bounds one reply line; an ai_skin_generate value is documented near 30 MiB.
const maxBridgeLine = 256 << 20

// OpenBridge starts the msime-host-bridge binary at path and returns a transport over its stdio, for development tools and the bridge-tagged integration tests; the app reaches the bridge through Open with MSIME_HOST_BRIDGE.
func OpenBridge(path string) (Transport, error) { return openStdio(path) }

// openStdio starts the bridge binary at path.
func openStdio(path string) (*stdioTransport, error) {
	cmd := exec.Command(path)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("rust: start %s: %w", path, err)
	}
	t := &stdioTransport{cmd: cmd, stdin: stdin, waiting: map[uint64]chan []byte{}, done: make(chan struct{})}
	go t.read(stdout)
	return t, nil
}

// read delivers replies to their callers until stdout ends, then fails every caller still waiting.
func (t *stdioTransport) read(stdout io.Reader) {
	sc := bufio.NewScanner(stdout)
	sc.Buffer(make([]byte, 64<<10), maxBridgeLine)
	for sc.Scan() {
		var r bridgeReply
		if err := json.Unmarshal(sc.Bytes(), &r); err != nil || len(r.Envelope) == 0 {
			continue
		}
		t.mu.Lock()
		ch := t.waiting[r.ID]
		delete(t.waiting, r.ID)
		t.mu.Unlock()
		if ch != nil {
			ch <- append([]byte(nil), r.Envelope...)
		}
	}
	err := sc.Err()
	if err == nil {
		err = io.EOF
	}
	t.mu.Lock()
	t.err = fmt.Errorf("rust: host bridge exited: %w", err)
	t.waiting = map[uint64]chan []byte{}
	t.mu.Unlock()
	close(t.done)
}

func (t *stdioTransport) Call(ctx context.Context, method string, params []byte) ([]byte, error) {
	if len(params) == 0 {
		params = []byte("null")
	}
	ch := make(chan []byte, 1)
	t.mu.Lock()
	if t.err != nil {
		err := t.err
		t.mu.Unlock()
		return nil, err
	}
	t.next++
	id := t.next
	t.waiting[id] = ch
	t.mu.Unlock()
	line, err := json.Marshal(bridgeRequest{ID: id, Method: method, Params: params})
	if err != nil {
		t.forget(id)
		return nil, err
	}
	t.writeMu.Lock()
	_, err = t.stdin.Write(append(line, '\n'))
	t.writeMu.Unlock()
	if err != nil {
		t.forget(id)
		return nil, fmt.Errorf("rust: write to host bridge: %w", err)
	}
	select {
	case env := <-ch:
		return env, nil
	case <-t.done:
		select {
		case env := <-ch:
			return env, nil
		default:
		}
		t.mu.Lock()
		defer t.mu.Unlock()
		return nil, t.err
	case <-ctx.Done():
		t.forget(id)
		return nil, ctx.Err()
	}
}

func (t *stdioTransport) forget(id uint64) {
	t.mu.Lock()
	delete(t.waiting, id)
	t.mu.Unlock()
}

// Close ends the bridge's stdin, which makes it exit at EOF, and reaps it, killing it after bridgeExitGrace.
func (t *stdioTransport) Close() error {
	t.closeOnce.Do(func() {
		t.closeErr = t.stdin.Close()
		select {
		case <-t.done:
		case <-time.After(bridgeExitGrace):
			_ = t.cmd.Process.Kill()
			<-t.done
		}
		if err := t.cmd.Wait(); err != nil {
			var exit *exec.ExitError
			if !errors.As(err, &exit) && t.closeErr == nil {
				t.closeErr = err
			}
		}
	})
	return t.closeErr
}
