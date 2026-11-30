//go:build linux && !android

package desktopmonitor

import (
	"time"

	"github.com/fsnotify/fsnotify"

	"msime/core/base/pathtrust"
)

// WaitForFilesystemChange waits for a filesystem notification about the clipboard history at path, so a Linux monitor does not depend on a fixed polling interval: the IBus host has its own GIO monitor, but the settings process runs separately and must observe writes made by that host (or by the standalone capture service) too (wait_for_filesystem_change, desktop_monitor.rs:66-113).
//
// Watching the parent directory keeps atomic replacement and delete/recreate writes visible. Any event is sufficient: Monitor.Poll still compares the loaded revision and history contents before reporting a change. When the watch cannot be set up, the bounded timeout remains as the portable fallback. It returns whether an event arrived before the timeout; it also returns, false, as soon as stop is closed (a nil stop never is).
//
// The Rust function reads inotify itself for IN_ATTRIB, IN_CLOSE_WRITE, IN_CREATE, IN_DELETE, IN_MOVED_FROM and IN_MOVED_TO; fsnotify watches IN_MODIFY where Rust watches IN_CLOSE_WRITE, so a write that is still going on may end the wait a little earlier. Either way the next look compares contents, and the wait stays bounded by timeout.
func WaitForFilesystemChange(stop <-chan struct{}, path string, timeout time.Duration) bool {
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	sleep := func() bool {
		select {
		case <-timer.C:
		case <-stop:
		}
		return false
	}
	parent, ok := pathtrust.Parent(path)
	if !ok || parent == "" {
		return sleep()
	}
	watcher, err := fsnotify.NewWatcher()
	if err != nil {
		return sleep()
	}
	defer watcher.Close()
	if err := watcher.Add(parent); err != nil {
		return sleep()
	}
	select {
	case _, ok := <-watcher.Events:
		return ok
	case <-watcher.Errors:
		return false
	case <-timer.C:
		return false
	case <-stop:
		return false
	}
}
