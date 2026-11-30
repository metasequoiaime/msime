//go:build (darwin && !ios) || (linux && !android) || windows

package instance

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// shortDir is a directory short enough for a Unix socket address, which t.TempDir on macOS is not always.
func shortDir(t *testing.T) string {
	dir, err := os.MkdirTemp("", "msi")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	return dir
}

func TestSecondLaunchForwardsItsRoute(t *testing.T) {
	dir := shortDir(t)
	first, primary, err := Acquire(dir, "settings")
	if err != nil || !primary {
		t.Fatalf("first Acquire = %v, %v", primary, err)
	}
	defer first.Close()
	got := make(chan Request, 2)
	first.OnRequest(func(r Request) { got <- r })

	if _, primary, err := Acquire(dir, "settings:handwriting"); err != nil || primary {
		t.Fatalf("second Acquire = %v, %v; want forwarded", primary, err)
	}
	select {
	case r := <-got:
		if r.Route != "settings:handwriting" || r.PID != os.Getpid() {
			t.Errorf("request = %+v", r)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("the first instance heard nothing")
	}
	if _, primary, _ := Acquire(dir, "Settings:Bad"); primary {
		t.Fatal("a third launch became primary")
	}
	if r := <-got; r.Route != "" {
		t.Errorf("a malformed route arrived as %q, want the default", r.Route)
	}
}

func TestRequestsBeforeTheShellListensAreKept(t *testing.T) {
	dir := shortDir(t)
	first, _, err := Acquire(dir, "")
	if err != nil {
		t.Fatal(err)
	}
	defer first.Close()
	if _, primary, err := Acquire(dir, "settings:voice"); err != nil || primary {
		t.Fatalf("second Acquire = %v, %v", primary, err)
	}
	deadline := time.Now().Add(3 * time.Second)
	for {
		first.mu.Lock()
		n := len(first.pending)
		first.mu.Unlock()
		if n == 1 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the request was not kept")
		}
		time.Sleep(5 * time.Millisecond)
	}
	got := make(chan Request, 1)
	first.OnRequest(func(r Request) { got <- r })
	if r := <-got; r.Route != "settings:voice" {
		t.Errorf("kept request = %+v", r)
	}
}

func TestStaleSocketIsReplaced(t *testing.T) {
	dir := shortDir(t)
	if err := os.WriteFile(SocketPath(dir), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	inst, primary, err := Acquire(dir, "")
	if err != nil || !primary {
		t.Fatalf("Acquire over a stale socket = %v, %v", primary, err)
	}
	if err := inst.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(SocketPath(dir)); !os.IsNotExist(err) {
		t.Errorf("socket left after Close: %v", err)
	}
}

func TestLongDirectoriesUseAHashedSocket(t *testing.T) {
	long := filepath.Join(string(filepath.Separator)+"x", strings.Repeat("d", 120))
	p := SocketPath(long)
	if len(p) > maxSocketPath || !strings.HasPrefix(filepath.Base(p), "msime-settings-") {
		t.Errorf("SocketPath = %q", p)
	}
	if SocketPath(long) != p || SocketPath(long+"2") == p {
		t.Error("the hashed name is not a function of the directory")
	}
}
