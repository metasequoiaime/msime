//go:build lockpeer

package quiesce

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// The lock tests run against the Rust lock peer, crates/client-base/examples/lock_peer.rs, whose `lock <mode> at <path>` opens the lock below its opened parent (file_lock::open_private_lock_file_at), as Lease::acquire opens .msime-dictionary-quiesce.lock (quiesce.rs:93-126), and takes the lock msime-client-base takes. Build it and point MSIME_LOCK_PEER at it:
//
//	rbuild --pull target/debug/examples/lock_peer -- env CARGO_PROFILE_DEV_STRIP=none cargo build -p msime-client-base --example lock_peer
//	MSIME_LOCK_PEER=$PWD/target/debug/examples/lock_peer go test -tags lockpeer -race -run '^TestQuiesceLockPeer' ./core/dictionary/quiesce/

const (
	quiesceLockPeerTimeout = 30 * time.Second
	// quiesceLockPeerHold is how long a Go step must stay blocked while the peer holds the lock.
	quiesceLockPeerHold = 300 * time.Millisecond
)

type quiesceLockPeer struct {
	t     *testing.T
	cmd   *exec.Cmd
	input io.WriteCloser
	lines chan string
}

func quiesceStartLockPeer(t *testing.T) *quiesceLockPeer {
	t.Helper()
	binary := os.Getenv("MSIME_LOCK_PEER")
	if binary == "" {
		t.Fatal("MSIME_LOCK_PEER names no Rust lock peer; build it with `rbuild --pull target/debug/examples/lock_peer -- cargo build -p msime-client-base --example lock_peer` and set MSIME_LOCK_PEER to its absolute path (see the comment at the top of lockpeer_test.go)")
	}
	cmd := exec.Command(binary)
	cmd.Stderr = os.Stderr
	input, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	output, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	peer := &quiesceLockPeer{t: t, cmd: cmd, input: input, lines: make(chan string, 16)}
	go func() {
		scanner := bufio.NewScanner(output)
		for scanner.Scan() {
			peer.lines <- scanner.Text()
		}
		close(peer.lines)
	}()
	t.Cleanup(peer.stop)
	if ready := peer.answer(t); !strings.HasPrefix(ready, "ready ") {
		t.Fatalf("the peer started with %q", ready)
	}
	return peer
}

func (p *quiesceLockPeer) stop() {
	fmt.Fprintln(p.input, "quit")
	p.input.Close()
	done := make(chan error, 1)
	go func() { done <- p.cmd.Wait() }()
	select {
	case err := <-done:
		if err != nil {
			p.t.Errorf("the peer exited with %v", err)
		}
	case <-time.After(quiesceLockPeerTimeout):
		p.cmd.Process.Kill()
		<-done
		p.t.Error("the peer did not exit on quit")
	}
}

func (p *quiesceLockPeer) answer(t *testing.T) string {
	t.Helper()
	select {
	case line, ok := <-p.lines:
		if !ok {
			t.Fatal("the peer closed its output")
		}
		return line
	case <-time.After(quiesceLockPeerTimeout):
		t.Fatal("the peer did not answer")
	}
	return ""
}

func (p *quiesceLockPeer) expect(t *testing.T, command, want string) {
	t.Helper()
	if _, err := fmt.Fprintln(p.input, command); err != nil {
		t.Fatal(err)
	}
	if got := p.answer(t); got != want {
		t.Fatalf("%s: the peer answered %q, want %q", command, got, want)
	}
}

// quiesceLockPeerDirectory is a fresh user directory whose lease lock path the peer can take as one word of its command line.
func quiesceLockPeerDirectory(t *testing.T) (string, string) {
	t.Helper()
	directory := t.TempDir()
	lock := filepath.Join(directory, LeaseLockName)
	if strings.ContainsAny(lock, " \t\n") {
		t.Fatalf("the lock path %q has a space the peer's command line cannot carry", lock)
	}
	return directory, lock
}

// quiesceWaitsForPeer runs step, checks that it is still blocked while the peer holds the lease lock, lets the peer go and checks that step then finishes.
func quiesceWaitsForPeer(t *testing.T, peer *quiesceLockPeer, lock, what string, step func() error, whileBlocked func()) {
	t.Helper()
	peer.expect(t, "lock exclusive at "+lock, "held")
	done := make(chan error, 1)
	go func() { done <- step() }()
	select {
	case err := <-done:
		t.Fatalf("%s finished (%v) while the Rust peer held the lease lock", what, err)
	case <-time.After(quiesceLockPeerHold):
	}
	whileBlocked()
	peer.expect(t, "release", "released")
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("%s: %v", what, err)
		}
	case <-time.After(quiesceLockPeerTimeout):
		t.Fatalf("%s did not finish once the Rust peer released the lease lock", what)
	}
}

// While Rust holds .msime-dictionary-quiesce.lock exclusively, a Go publish (the first one, in Acquire, and a renewal) and a Go release wait for it (quiesce.rs:178-186 and 277-282).
func TestQuiesceLockPeerHoldsOffGoPublishAndRelease(t *testing.T) {
	peer := quiesceStartLockPeer(t)
	directory, lock := quiesceLockPeerDirectory(t)
	leasePath := filepath.Join(directory, LeaseName)

	var lease *Lease
	quiesceWaitsForPeer(t, peer, lock, "Acquire", func() error {
		var err error
		lease, err = Acquire(directory)
		return err
	}, func() {
		if quiesceExists(leasePath) {
			t.Fatal("a lease was published under the Rust peer's lock")
		}
	})
	t.Cleanup(lease.Release)
	first := lease.written

	quiesceWaitsForPeer(t, peer, lock, "Publish", lease.Publish, func() {
		if data, err := os.ReadFile(leasePath); err != nil || string(data) != first {
			t.Fatalf("the lease changed under the Rust peer's lock: %q (%v)", data, err)
		}
	})

	quiesceWaitsForPeer(t, peer, lock, "Release", func() error {
		lease.Release()
		return nil
	}, func() {
		if !quiesceExists(leasePath) {
			t.Fatal("the lease was removed under the Rust peer's lock")
		}
	})
	if quiesceExists(leasePath) {
		t.Fatal("the release left the lease behind")
	}
}

// While Go holds the lease lock the way Publish and Release take it, the Rust peer's try-exclusive on the same file is busy, and it gets the lock once Go lets go.
func TestQuiesceLockPeerIsBusyWhileGoHoldsTheLeaseLock(t *testing.T) {
	peer := quiesceStartLockPeer(t)
	directory, lock := quiesceLockPeerDirectory(t)
	lease, err := Acquire(directory)
	if err != nil {
		t.Fatal(err)
	}
	defer lease.Release()

	unlock, err := lease.files.lockExclusive(lease.path)
	if err != nil {
		t.Fatal(err)
	}
	peer.expect(t, "lock try-exclusive at "+lock, "busy")
	peer.expect(t, "lock try-shared at "+lock, "busy")
	if err := unlock(); err != nil {
		t.Fatal(err)
	}
	peer.expect(t, "lock try-exclusive at "+lock, "held")
	peer.expect(t, "release", "released")
}
