//go:build bridge

package crosslang_test

// The cross-process scenarios: core/prefs in this process against msime-host-bridge (crates/host-bridge), which answers on a pool of threads, so its calls overlap each other and the Go writers'. From the repository root:
//
//	rbuild --pull target/debug/msime-host-bridge -- env CARGO_PROFILE_DEV_STRIP=none cargo build -p msime-host-bridge --features dispatch-test
//	MSIME_HOST_BRIDGE=$PWD/target/debug/msime-host-bridge GOTOOLCHAIN=go1.27.4 CGO_ENABLED=0 go test -tags bridge -race -run '^TestCrosslangBridge' ./core/prefs/crosslang/
//
// On Linux: rbuild sh scripts/go-core-linux-docker.sh --oracle host-bridge -- go test -tags bridge -race ./core/prefs/crosslang/
//
// With the tag and without MSIME_HOST_BRIDGE the tests fail rather than skip.

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"msime/core/base/sjson"
	"msime/core/internal/difftest"
)

// crosslangBridge is msime-host-bridge on stdio: one JSON line per call, {"id","method","params"}, and one per answer, {"id","envelope"}, in any order. Calls may be made from any goroutine.
type crosslangBridge struct {
	mu      sync.Mutex
	stdin   io.WriteCloser
	next    uint64
	pending map[uint64]chan crosslangEnvelope
	// gone is set when the bridge's output ended; later calls fail with it.
	gone error
}

func crosslangOpenBridge(t *testing.T) *crosslangBridge {
	t.Helper()
	path := os.Getenv("MSIME_HOST_BRIDGE")
	if path == "" || !filepath.IsAbs(path) {
		t.Fatal("MSIME_HOST_BRIDGE must be the absolute path of a msime-host-bridge built with --features dispatch-test")
	}
	sandbox := t.TempDir()
	for _, name := range []string{"home", "tmp"} {
		if err := os.Mkdir(filepath.Join(sandbox, name), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	cmd := exec.Command(path)
	cmd.Env = difftest.IsolatedEnv(os.Environ(), "HOME="+filepath.Join(sandbox, "home"), "TMPDIR="+filepath.Join(sandbox, "tmp"))
	cmd.Stderr = os.Stderr
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	bridge := &crosslangBridge{stdin: stdin, pending: map[uint64]chan crosslangEnvelope{}}
	read := make(chan struct{})
	go func() {
		defer close(read)
		bridge.read(stdout)
	}()
	t.Cleanup(func() {
		_ = stdin.Close()
		_ = cmd.Wait()
		<-read
	})
	return bridge
}

// read hands every answer to the call waiting for its id until the bridge's output ends.
func (b *crosslangBridge) read(stdout io.Reader) {
	scanner := bufio.NewScanner(stdout)
	scanner.Buffer(make([]byte, 64<<10), 64<<20)
	for scanner.Scan() {
		var answer struct {
			ID       uint64             `json:"id"`
			Envelope *crosslangEnvelope `json:"envelope"`
		}
		if sjson.Unmarshal(scanner.Bytes(), &answer) != nil || answer.Envelope == nil {
			continue
		}
		b.mu.Lock()
		waiting, ok := b.pending[answer.ID]
		delete(b.pending, answer.ID)
		b.mu.Unlock()
		if ok {
			waiting <- *answer.Envelope
		}
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	b.gone = fmt.Errorf("the bridge's output ended: %v", scanner.Err())
	for id, waiting := range b.pending {
		close(waiting)
		delete(b.pending, id)
	}
}

func (b *crosslangBridge) call(method string, params []byte) (crosslangEnvelope, error) {
	answer := make(chan crosslangEnvelope, 1)
	b.mu.Lock()
	if b.gone != nil {
		b.mu.Unlock()
		return crosslangEnvelope{}, b.gone
	}
	b.next++
	id := b.next
	b.pending[id] = answer
	_, err := fmt.Fprintf(b.stdin, `{"id":%d,"method":%q,"params":%s}`+"\n", id, method, params)
	if err != nil {
		delete(b.pending, id)
	}
	b.mu.Unlock()
	if err != nil {
		return crosslangEnvelope{}, err
	}
	select {
	case envelope, ok := <-answer:
		if !ok {
			return crosslangEnvelope{}, errors.New("the bridge exited before answering")
		}
		return envelope, nil
	case <-time.After(crosslangCallTimeout):
		b.mu.Lock()
		delete(b.pending, id)
		b.mu.Unlock()
		return crosslangEnvelope{}, fmt.Errorf("no answer within %v", crosslangCallTimeout)
	}
}

func TestCrosslangBridgeCompareAndSwap(t *testing.T) {
	crosslangCompareAndSwap(t, crosslangOpenBridge(t))
}

func TestCrosslangBridgeExclusion(t *testing.T) {
	crosslangExclusion(t, crosslangOpenBridge(t))
}

func TestCrosslangBridgeClipboardCaptures(t *testing.T) {
	crosslangClipboardCaptures(t, crosslangOpenBridge(t))
}

func TestCrosslangBridgeClipboardAgainstSaves(t *testing.T) {
	crosslangClipboardAgainstSaves(t, crosslangOpenBridge(t))
}
