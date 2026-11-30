//go:build linux && !android

package platform

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/ebitengine/purego"

	"msime/settings-nsgo/internal/hostenv"
)

// legacyBinary is the Tauri settings shell the Linux packages install beside this one, in the same bin directory as the msime-linux-settings launcher.
const legacyBinary = "msime-linux-desktop"

// minGTKMinor is the oldest GTK 4 minor version NSGo's Linux backend runs on (internal/platform/linux/linux.go:19 and gtk.go:75 of the pinned NSGo): its bind() panics on a GTK 4 without the 4.14 API, and GTK 4.14 itself requires the Pango and Cairo versions the backend binds.
const minGTKMinor = 14

// gtkLibraries are the libraries NSGo's Linux backend loads, with the same soname candidates as its internal/platform/linux/gtk.go, so a system that passes here does not panic in nsgo.Run.
var gtkLibraries = []struct {
	name       string
	candidates []string
}{
	{"GTK 4", []string{"libgtk-4.so.1", "libgtk-4.so.0", "libgtk-4.so"}},
	{"GLib", []string{"libglib-2.0.so.0", "libglib-2.0.so"}},
	{"GObject", []string{"libgobject-2.0.so.0", "libgobject-2.0.so"}},
	{"GIO", []string{"libgio-2.0.so.0", "libgio-2.0.so"}},
	{"Pango", []string{"libpango-1.0.so.0", "libpango-1.0.so"}},
	{"PangoCairo", []string{"libpangocairo-1.0.so.0", "libpangocairo-1.0.so"}},
	{"Cairo", []string{"libcairo.so.2", "libcairo.so"}},
}

// Preflight makes sure NSGo can start on this desktop: every GTK stack library loads and GTK is at least 4.14. NSGo panics in nsgo.Run otherwise (debian bookworm ships GTK 4.8, Ubuntu 22.04 GTK 4.6), so on failure the process replaces itself with the Tauri settings shell, with the same arguments and environment less this app's own variables. If that cannot start either, it exits with the reason.
func Preflight() {
	err := probeGTK(purego.Dlopen, purego.Dlsym)
	if err == nil {
		return
	}
	fmt.Fprintf(os.Stderr, "msime-settings-nsgo: %v; starting %s instead\n", err, legacyBinary)
	execErr := execLegacy()
	fmt.Fprintf(os.Stderr, "msime-settings-nsgo: cannot start %s: %v\n", legacyBinary, execErr)
	os.Exit(1)
}

// probeGTK loads every library of gtkLibraries with dlopen and checks GTK's version through dlsym. Both are parameters so the rule can be tested without the system's GTK.
func probeGTK(dlopen func(string, int) (uintptr, error), dlsym func(uintptr, string) (uintptr, error)) error {
	var gtk uintptr
	for _, lib := range gtkLibraries {
		var h uintptr
		var last error
		for _, c := range lib.candidates {
			var err error
			if h, err = dlopen(c, purego.RTLD_NOW|purego.RTLD_GLOBAL); err == nil && h != 0 {
				break
			}
			h, last = 0, err
		}
		if h == 0 {
			return fmt.Errorf("%s is missing: %w", lib.name, last)
		}
		if gtk == 0 {
			gtk = h
		}
	}
	major, err := versionPart(gtk, dlsym, "gtk_get_major_version")
	if err != nil {
		return err
	}
	minor, err := versionPart(gtk, dlsym, "gtk_get_minor_version")
	if err != nil {
		return err
	}
	return checkGTKVersion(major, minor)
}

// versionPart calls GTK's version function name, a guint (*)(void).
func versionPart(lib uintptr, dlsym func(uintptr, string) (uintptr, error), name string) (uint32, error) {
	sym, err := dlsym(lib, name)
	if err != nil || sym == 0 {
		return 0, fmt.Errorf("GTK 4 lacks %s: %v", name, err)
	}
	var fn func() uint32
	purego.RegisterFunc(&fn, sym)
	return fn(), nil
}

// checkGTKVersion accepts GTK 4.14 and every later GTK 4.
func checkGTKVersion(major, minor uint32) error {
	if major != 4 || minor < minGTKMinor {
		return fmt.Errorf("GTK %d.%d is older than 4.%d", major, minor, minGTKMinor)
	}
	return nil
}

// findLegacy returns msime-linux-desktop beside exe (this executable, symbolic links resolved), else the one lookPath finds on PATH, always as an absolute path.
func findLegacy(exe string, lookPath func(string) (string, error)) (string, error) {
	path := ""
	if exe != "" {
		candidate := filepath.Join(filepath.Dir(exe), legacyBinary)
		if info, err := os.Stat(candidate); err == nil && info.Mode().IsRegular() && info.Mode().Perm()&0o111 != 0 {
			path = candidate
		}
	}
	if path == "" {
		found, err := lookPath(legacyBinary)
		if err != nil {
			return "", err
		}
		path = found
	}
	if !filepath.IsAbs(path) {
		abs, err := filepath.Abs(path)
		if err != nil {
			return "", err
		}
		path = abs
	}
	return path, nil
}

// legacyPath is findLegacy for this process.
func legacyPath() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		exe = ""
	} else if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		exe = resolved
	}
	return findLegacy(exe, exec.LookPath)
}

// ownVariables are the environment variables that only mean something to this app: the launcher's host library and the development bridge. The Tauri shell gets every other variable as the launcher prepared it (MSIME_CLIENT_HOST_OPTIONS, MSIME_CLIENT_STATE_DIR, the WebKit switches).
var ownVariables = []string{hostenv.EnvHostLibrary, hostenv.EnvBridge}

// legacyEnviron returns environ without ownVariables.
func legacyEnviron(environ []string) []string {
	out := make([]string, 0, len(environ))
next:
	for _, kv := range environ {
		for _, name := range ownVariables {
			if strings.HasPrefix(kv, name+"=") {
				continue next
			}
		}
		out = append(out, kv)
	}
	return out
}

// execLegacy replaces the process with msime-linux-desktop and this process's arguments.
func execLegacy() error {
	path, err := legacyPath()
	if err != nil {
		return err
	}
	argv := append([]string{path}, os.Args[1:]...)
	err = syscall.Exec(path, argv, legacyEnviron(os.Environ()))
	if err == nil {
		return errors.New("exec returned")
	}
	return err
}
