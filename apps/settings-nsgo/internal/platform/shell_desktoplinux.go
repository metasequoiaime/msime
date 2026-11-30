//go:build linux && !android

package platform

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/nsgo-dev/nsgo/core"

	"msime/settings-nsgo/internal/hostenv"
)

// The settings host's Linux openers (linux_shell.rs). linux.open_directory creates the directory through real directories only and opens it with xdg-open, as the Tauri skin folder command did (shared/skin_directory.rs), and fails with storage; linux.open_url hands an https URL to xdg-open, as the Tauri open_external_url did, and fails with invalid_url or unavailable.
const (
	methodLinuxOpenDirectory = "linux.open_directory"
	methodLinuxOpenURL       = "linux.open_url"
)

// opener is the desktop's opener, for a core without linux.open_directory.
const opener = "xdg-open"

// openerTimeout bounds the fallback opener, as the Tauri skin folder command bounded it.
const openerTimeout = 3 * time.Second

// legacyStartCheck is how long a started Tauri shell is watched for an early failing exit before it counts as started.
const legacyStartCheck = time.Second

// linuxShell is the desktop Linux shell. Panels and the legacy settings are the Tauri shell (msime-linux-desktop beside this executable) started on their route, as the msime-linux-settings launcher starts it; URLs and folders go through the settings host's openers.
type linuxShell struct {
	root *core.Scope
	// legacy is msime-linux-desktop's absolute path, "" when it is not installed.
	legacy string

	mu sync.Mutex
	// core is the connected core, nil before the connection.
	core Core
}

func newShell(root *core.Scope, _ hostenv.Env) Shell {
	legacy, err := legacyPath()
	if err != nil {
		legacy = ""
	}
	return &linuxShell{root: root, legacy: legacy}
}

func (s *linuxShell) bindCore(c Core) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.core = c
}

func (s *linuxShell) boundCore() Core {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.core
}

func (s *linuxShell) Can(c Capability) bool {
	switch c {
	case CanOpenPanel, CanOpenLegacy:
		return s.legacy != ""
	case CanOpenURL, CanOpenDirectory:
		return true
	}
	return false
}

// launch starts the Tauri shell on route in a new process, as the launcher does for every route that is not the NSGo settings: --route=<route> as its one argument, the environment the launcher prepared (host options, state directory override, WebKit switches) without this app's own variables, and a process group of its own so it outlives this window. An exit with a failure within legacyStartCheck is an error; a shell still running then, or one that handed the route to an open window and left, has opened it.
func (s *linuxShell) launch(ctx context.Context, route string) error {
	if _, err := hostenv.ParseRoute(route); err != nil {
		return err
	}
	if s.legacy == "" {
		return ErrUnavailable
	}
	cmd := exec.Command(s.legacy, "--route="+route)
	cmd.Env = legacyEnviron(os.Environ())
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("platform: start %s on %s: %w", s.legacy, route, err)
	}
	exited := make(chan error, 1)
	go func() { exited <- cmd.Wait() }()
	timer := time.NewTimer(legacyStartCheck)
	defer timer.Stop()
	select {
	case err := <-exited:
		if err != nil {
			return fmt.Errorf("platform: %s on %s: %w", s.legacy, route, err)
		}
		return nil
	case <-timer.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (s *linuxShell) OpenPanel(ctx context.Context, surface string) error {
	return s.launch(ctx, surface)
}

func (s *linuxShell) OpenLegacy(ctx context.Context, route string) error {
	return s.launch(ctx, route)
}

// OpenURL hands an https URL to the core's linux.open_url, the desktop opener the Tauri settings used; anything else, and every URL before the connection, goes to NSGo's own opener (GtkUriLauncher), which takes any scheme the desktop handles.
func (s *linuxShell) OpenURL(ctx context.Context, url string) error {
	if c := s.boundCore(); c != nil && c.Has(methodLinuxOpenURL) && strings.HasPrefix(url, "https://") {
		if err := c.Call(ctx, methodLinuxOpenURL, map[string]string{"url": url}, nil); err != nil {
			return fmt.Errorf("platform: %s %s: %w", methodLinuxOpenURL, url, err)
		}
		return nil
	}
	return openURL(ctx, s.root, url)
}

// OpenDirectory creates path when it is missing and opens it in the file manager through the core's linux.open_directory, which refuses a path through a symbolic link or a file, as the Tauri settings did. A core without the method (before the connection, or an older bridge) leaves it to xdg-open, which opens only a directory that exists.
func (s *linuxShell) OpenDirectory(ctx context.Context, path string) error {
	if !filepath.IsAbs(path) {
		return fmt.Errorf("platform: %q is not absolute", path)
	}
	if c := s.boundCore(); c != nil && c.Has(methodLinuxOpenDirectory) {
		if err := c.Call(ctx, methodLinuxOpenDirectory, map[string]string{"path": path}, nil); err != nil {
			return fmt.Errorf("platform: %s %s: %w", methodLinuxOpenDirectory, path, err)
		}
		return nil
	}
	if info, err := os.Stat(path); err != nil || !info.IsDir() {
		return fmt.Errorf("platform: %s is not a directory", path)
	}
	ctx, cancel := context.WithTimeout(ctx, openerTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, opener, path)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if out, err := cmd.CombinedOutput(); err != nil {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return fmt.Errorf("platform: %s %s did not finish", opener, path)
		}
		return fmt.Errorf("platform: %s %s: %w: %s", opener, path, err, out)
	}
	return nil
}

func (s *linuxShell) CallNative(context.Context, string, any) (any, error) {
	return nil, ErrUnavailable
}
