package windows

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"msime/core/edition"
)

// The helpers the ported windows_shell.rs tests (core/svc/windows_shell_test.go) reach only through the methods, checked on their own: Rust's Path::parent bytes, the Server state directory order of msime_host_windows::server_state_directory, and the payload.

func TestShellRustParentKeepsThePathAsWritten(t *testing.T) {
	if runtime.GOOS == "windows" {
		for path, want := range map[string]string{`C:\a\b\runtime-options.json`: `C:\a\b`, `C:\x.json`: `C:\`, `C:/a//b/x`: `C:/a//b`, `\\server\share\x`: `\\server\share\`} {
			if got, ok := ShellRustParent(path); !ok || got != want {
				t.Errorf("parent of %q = %q %v, want %q", path, got, ok, want)
			}
		}
		return
	}
	for path, want := range map[string]string{
		"/a/b/runtime-options.json": "/a/b",
		"/a//b/x":                   "/a//b",
		"/a/b/./x":                  "/a/b",
		"/a/b/":                     "/a",
		"/a/b/.":                    "/a",
		"/a/../x":                   "/a/..",
		"/x":                        "/",
		"x":                         "",
		"./x":                       ".",
	} {
		if got, ok := ShellRustParent(path); !ok || got != want {
			t.Errorf("parent of %q = %q %v, want %q", path, got, ok, want)
		}
	}
	for _, path := range []string{"", "/", "//", "/."} {
		if got, ok := ShellRustParent(path); ok {
			t.Errorf("parent of %q = %q, want none", path, got)
		}
	}
}

func TestShellServerStateDirectoryOrder(t *testing.T) {
	root := t.TempDir()
	full := edition.Full().Windows()
	identity := func() (*edition.WindowsIdentity, error) { return full, nil }
	vars := map[string]string{}
	getenv := func(key string) string { return vars[key] }
	installed, installedOK := "", false
	var askedKey string
	registry := func(key string) (string, bool) {
		askedKey = key
		return installed, installedOK
	}
	resolve := func() (string, bool) { return ShellServerStateDirectoryWith(identity, getenv, registry) }
	// Nothing set: no state directory.
	if got, ok := resolve(); ok {
		t.Fatalf("resolved %q with nothing set", got)
	}
	// %LOCALAPPDATA%\<state_directory>.
	vars["LOCALAPPDATA"] = root
	if got, ok := resolve(); !ok || got != filepath.Join(root, full.StateDirectory) {
		t.Fatalf("got %q %v", got, ok)
	}
	if askedKey != full.RegistryKey {
		t.Fatalf("registry key %q, want %q", askedKey, full.RegistryKey)
	}
	// The installer's DataDir before it, when absolute.
	installed, installedOK = "relative", true
	if got, _ := resolve(); got != filepath.Join(root, full.StateDirectory) {
		t.Fatalf("a relative DataDir was taken: %q", got)
	}
	installed = filepath.Join(root, "installed")
	if got, _ := resolve(); got != installed {
		t.Fatalf("got %q, want the DataDir", got)
	}
	// The edition's data directory variable before both, when absolute.
	vars[full.DataDirEnvironmentVariable] = "relative"
	if got, _ := resolve(); got != installed {
		t.Fatalf("a relative data directory variable was taken: %q", got)
	}
	vars[full.DataDirEnvironmentVariable] = filepath.Join(root, "env")
	if got, _ := resolve(); got != filepath.Join(root, "env") {
		t.Fatalf("got %q, want the variable", got)
	}
	// A broken package declaration never falls back to full's directory.
	broken := func() (*edition.WindowsIdentity, error) { return nil, errors.New("broken") }
	if got, ok := ShellServerStateDirectoryWith(broken, getenv, registry); ok {
		t.Fatalf("resolved %q for a broken declaration", got)
	}
	// A relative LOCALAPPDATA is no directory.
	delete(vars, full.DataDirEnvironmentVariable)
	installedOK = false
	vars["LOCALAPPDATA"] = "relative"
	if got, ok := resolve(); ok {
		t.Fatalf("resolved %q for a relative LOCALAPPDATA", got)
	}
}

func TestShellCheckDirectoryAncestors(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	// Missing levels are fine; a file on the way is not.
	if err := ShellCheckDirectoryAncestors(filepath.Join(root, "missing", "below")); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(root, "file")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := ShellCheckDirectoryAncestors(filepath.Join(file, "below")); !errors.Is(err, errShellNotDirectory) {
		t.Fatalf("through a file: %v", err)
	}
	if runtime.GOOS == "windows" {
		return
	}
	link := filepath.Join(root, "link")
	if err := os.Symlink(root, link); err != nil {
		t.Fatal(err)
	}
	if err := ShellCheckDirectoryAncestors(filepath.Join(link, "below")); !errors.Is(err, errShellLinkAncestor) {
		t.Fatalf("through a link: %v", err)
	}
}

func TestShellRestartPayload(t *testing.T) {
	want := "R\x00e\x00s\x00t\x00a\x00r\x00t\x00S\x00e\x00r\x00v\x00e\x00r\x00"
	if got := string(ShellRestartPayload()); got != want {
		t.Fatalf("payload %q", got)
	}
}
