//go:build darwin

// Command tmpdir-probe runs as the executable of a background-only .app launched through LaunchServices, the way the input method is started by the system rather than from a shell. It writes one JSON object to the path in its first argument: the $TMPDIR it was given, the core.sock path design section 3.5 derives from it, and whether Go can bind a Unix socket at that length and at the 103/104 byte boundary.
package main

import (
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
)

type bindResult struct {
	Path  string `json:"path"`
	Bytes int    `json:"bytes"`
	Error string `json:"error,omitempty"`
}

type report struct {
	PID               int          `json:"pid"`
	PPID              int          `json:"ppid"`
	UID               int          `json:"uid"`
	TMPDIR            string       `json:"tmpdir_env"`
	TempDir           string       `json:"os_tempdir"`
	CFBundleID        string       `json:"cf_bundle_identifier_env"`
	XPCServiceName    string       `json:"xpc_service_name_env"`
	Candidate         string       `json:"candidate"`
	CandidateBytes    int          `json:"candidate_bytes"`
	SunPathLimit      int          `json:"sun_path_limit"`
	BindAtLeastAsLong bindResult   `json:"bind_at_least_as_long"`
	Boundary          []bindResult `json:"boundary"`
}

func bind(path string) bindResult {
	r := bindResult{Path: path, Bytes: len(path)}
	l, err := net.Listen("unix", path)
	if err != nil {
		r.Error = err.Error()
		return r
	}
	l.Close()
	return r
}

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: tmpdir-probe OUTPUT.json")
		os.Exit(1)
	}
	tmp := os.Getenv("TMPDIR")
	r := report{
		PID:            os.Getpid(),
		PPID:           os.Getppid(),
		UID:            os.Getuid(),
		TMPDIR:         tmp,
		TempDir:        os.TempDir(),
		CFBundleID:     os.Getenv("__CFBundleIdentifier"),
		XPCServiceName: os.Getenv("XPC_SERVICE_NAME"),
		SunPathLimit:   103,
	}
	r.Candidate = filepath.Join(os.TempDir(), fmt.Sprintf("msime-%d", r.UID), "core.sock")
	r.CandidateBytes = len(r.Candidate)

	// msime-<random> is at least as long as msime-<uid>, so a successful bind here shows the real path fits; the real directory is not created.
	dir, err := os.MkdirTemp(os.TempDir(), "msime-")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	defer os.RemoveAll(dir)
	r.BindAtLeastAsLong = bind(filepath.Join(dir, "core.sock"))
	for _, total := range []int{103, 104} {
		name := total - len(dir) - 1
		if name < 1 {
			continue
		}
		r.Boundary = append(r.Boundary, bind(filepath.Join(dir, strings.Repeat("s", name))))
	}

	out, _ := json.MarshalIndent(r, "", "  ")
	if err := os.WriteFile(os.Args[1], append(out, '\n'), 0o600); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
