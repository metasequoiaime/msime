//go:build darwin && !ios

package platform

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"

	"github.com/nsgo-dev/nsgo/core"

	"msime/settings-nsgo/internal/hostenv"
)

// The legacy settings app on macOS is the Tauri shell. Packaged, this app sits inside it as <Tauri>.app/Contents/Helpers/<this>.app and opens exactly that bundle, its own edition's. Otherwise it is found by bundle identifier: app.msime.macos for the full edition; other editions install it under their own identifier (EditionIdentity.h, MSIMESettingsBundleIdentifier), which the input method's launcher (DesktopSettingsLauncher.h) passes in EnvLegacyBundleID.
const (
	defaultLegacyBundleID = "app.msime.macos"
	EnvLegacyBundleID     = "MSIME_LEGACY_SETTINGS_BUNDLE_ID"
)

// openTool is LaunchServices' command-line front end.
const openTool = "/usr/bin/open"

// methodOpenDirectory is settings-host's opener (macos_shell.rs): it creates the directory through real directories only and shows it in the Finder, as the Tauri skin folder command did (shared/skin_directory.rs), and fails with storage.
const methodOpenDirectory = "macos.open_directory"

type macShell struct {
	root *core.Scope
	env  hostenv.Env
	// legacy are open's arguments naming the Tauri app: -a <bundle path> or -b <bundle id>.
	legacy []string

	mu sync.Mutex
	// core is the connected core, nil before the connection.
	core Core
}

func (s *macShell) bindCore(c Core) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.core = c
}

func (s *macShell) boundCore() Core {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.core
}

func newShell(root *core.Scope, env hostenv.Env) Shell {
	exe, err := os.Executable()
	if err != nil {
		exe = ""
	} else if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		exe = resolved
	}
	return &macShell{root: root, env: env, legacy: legacyApplication(exe, os.Getenv)}
}

// legacyApplication returns open's arguments naming the Tauri app for this app's executable exe: the bundle it is packaged in, else the bundle identifier the launcher passed, else the full edition's.
func legacyApplication(exe string, getenv func(string) string) []string {
	if host := enclosingApplication(exe); host != "" {
		return []string{"-a", host}
	}
	if id := getenv(EnvLegacyBundleID); id != "" && validBundleID(id) {
		return []string{"-b", id}
	}
	return []string{"-b", defaultLegacyBundleID}
}

// enclosingApplication returns <Tauri>.app when exe is <Tauri>.app/Contents/Helpers/<App>.app/Contents/MacOS/<exe> and the outer bundle has an Info.plist, else "".
func enclosingApplication(exe string) string {
	if !filepath.IsAbs(exe) {
		return ""
	}
	macOS := filepath.Dir(exe)
	contents := filepath.Dir(macOS)
	app := filepath.Dir(contents)
	helpers := filepath.Dir(app)
	outerContents := filepath.Dir(helpers)
	host := filepath.Dir(outerContents)
	if filepath.Base(macOS) != "MacOS" || filepath.Base(contents) != "Contents" || filepath.Ext(app) != ".app" ||
		filepath.Base(helpers) != "Helpers" || filepath.Base(outerContents) != "Contents" || filepath.Ext(host) != ".app" {
		return ""
	}
	if info, err := os.Stat(filepath.Join(outerContents, "Info.plist")); err != nil || !info.Mode().IsRegular() {
		return ""
	}
	return host
}

// validBundleID reports whether id has the shape of a CFBundleIdentifier (letters, digits, '-' and '.'), so the launcher's value cannot smuggle another option into open's arguments.
func validBundleID(id string) bool {
	if len(id) > 255 || strings.HasPrefix(id, "-") || strings.HasPrefix(id, ".") {
		return false
	}
	for i := 0; i < len(id); i++ {
		b := id[i]
		if !(b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' || b >= '0' && b <= '9' || b == '-' || b == '.') {
			return false
		}
	}
	return true
}

func (s *macShell) Can(c Capability) bool {
	switch c {
	case CanOpenPanel, CanOpenLegacy, CanOpenURL, CanOpenDirectory:
		return true
	}
	return false
}

// launch starts a new instance of the Tauri app on route, as MSIMEOpenDesktopRouteWithContext does: always a new process (its single-instance socket hands a settings route to an open window), with the host options file and any state directory override in its environment, and in the background for the keyboard panel, which must leave the editor in front.
func (s *macShell) launch(ctx context.Context, route string) error {
	if _, err := hostenv.ParseRoute(route); err != nil {
		return err
	}
	args := append([]string{"-n"}, s.legacy...)
	if route == "keyboard" {
		args = append(args, "-g")
	}
	if s.env.HostOptions != "" {
		args = append(args, "--env", hostenv.EnvHostOptions+"="+s.env.HostOptions)
	}
	// A development or test launch on its own state directory keeps the Tauri app on it too: the Tauri shell reads the same variable.
	if s.env.StateDir != "" {
		args = append(args, "--env", hostenv.EnvStateDir+"="+s.env.StateDir)
	}
	args = append(args, "--args", "--route="+route)
	if out, err := exec.CommandContext(ctx, openTool, args...).CombinedOutput(); err != nil {
		return fmt.Errorf("platform: open %s on %s: %w: %s", s.legacy[1], route, err, out)
	}
	return nil
}

func (s *macShell) OpenPanel(ctx context.Context, surface string) error {
	return s.launch(ctx, surface)
}

func (s *macShell) OpenLegacy(ctx context.Context, route string) error { return s.launch(ctx, route) }

func (s *macShell) OpenURL(ctx context.Context, url string) error { return openURL(ctx, s.root, url) }

// OpenDirectory creates path when it is missing and shows it in the Finder through the core's macos.open_directory, which refuses a path through a symbolic link or a file, as the Tauri settings did. A core without the method (before the connection, or an older bridge) leaves it to open, which shows only a directory that exists.
func (s *macShell) OpenDirectory(ctx context.Context, path string) error {
	if !filepath.IsAbs(path) {
		return fmt.Errorf("platform: %q is not absolute", path)
	}
	if c := s.boundCore(); c != nil && c.Has(methodOpenDirectory) {
		if err := c.Call(ctx, methodOpenDirectory, map[string]string{"path": path}, nil); err != nil {
			return fmt.Errorf("platform: %s %s: %w", methodOpenDirectory, path, err)
		}
		return nil
	}
	if out, err := exec.CommandContext(ctx, openTool, path).CombinedOutput(); err != nil {
		return fmt.Errorf("platform: open %s: %w: %s", path, err, out)
	}
	return nil
}

func (s *macShell) CallNative(context.Context, string, any) (any, error) { return nil, ErrUnavailable }
