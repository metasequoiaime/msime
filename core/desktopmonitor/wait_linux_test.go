//go:build linux && !android

package desktopmonitor

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// The inotify tests of desktop_monitor.rs:370-404.

func TestDesktopMonitorObservesAtomicHistoryReplacement(t *testing.T) {
	root := t.TempDir()
	hist := filepath.Join(root, ClipboardHistoryFile)
	written := make(chan error, 1)
	go func() {
		time.Sleep(25 * time.Millisecond)
		temporary := hist + ".next"
		if err := os.WriteFile(temporary, []byte("[]"), 0o600); err != nil {
			written <- err
			return
		}
		written <- os.Rename(temporary, hist)
	}()
	if !WaitForFilesystemChange(nil, hist, 500*time.Millisecond) {
		t.Fatal("the replacement was not observed")
	}
	if err := <-written; err != nil {
		t.Fatal(err)
	}
}

func TestDesktopMonitorKeepsTheBoundedTimeoutWithoutEvents(t *testing.T) {
	root := t.TempDir()
	started := time.Now()
	if WaitForFilesystemChange(nil, filepath.Join(root, ClipboardHistoryFile), 25*time.Millisecond) {
		t.Fatal("an event in an untouched directory")
	}
	if elapsed := time.Since(started); elapsed < 20*time.Millisecond {
		t.Fatalf("returned after %v", elapsed)
	}
}

// TestDesktopMonitorWaitEndsWhenStopped is the Go addition to the wait: closing stop ends it at once, so desktop.monitor_stop does not wait out a round.
func TestDesktopMonitorWaitEndsWhenStopped(t *testing.T) {
	root := t.TempDir()
	stop := make(chan struct{})
	close(stop)
	started := time.Now()
	if WaitForFilesystemChange(stop, filepath.Join(root, ClipboardHistoryFile), 10*time.Second) {
		t.Fatal("an event in an untouched directory")
	}
	if elapsed := time.Since(started); elapsed > 5*time.Second {
		t.Fatalf("returned after %v", elapsed)
	}
	// A directory that does not exist falls back to the bounded sleep, which stop ends too.
	if WaitForFilesystemChange(stop, filepath.Join(root, "missing", ClipboardHistoryFile), 10*time.Second) {
		t.Fatal("an event in a missing directory")
	}
}
