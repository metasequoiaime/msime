//go:build darwin

package macos

import (
	"bytes"
	"errors"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"sync/atomic"
	"time"

	"msime/core/base/pathtrust"
)

// OpenTool is LaunchServices' command-line front end, by absolute path so PATH cannot redirect it (macos_shell.rs:21-22).
const OpenTool = "/usr/bin/open"

// KeyboardSettingsURL is System Settings' 键盘 pane, whose 输入法 section lists and adds input sources (macos_shell.rs:23-25).
const KeyboardSettingsURL = "x-apple.systempreferences:com.apple.Keyboard-Settings.extension"

// Command is one child process a method runs: Path with Args, standard input from Stdin (/dev/null when nil), standard error to /dev/null, and standard output read when Output is set (to /dev/null otherwise).
type Command struct {
	Path string
	Args []string
	// Stdin is written to the child's standard input, which is then closed; nil is /dev/null.
	Stdin []byte
	// Output reads the child's standard output; without it standard output is /dev/null.
	Output bool
	// Max bounds the output read: a child that prints more is killed and counts as failed. 0 reads all of it, as Command::output does.
	Max int
	// Timeout kills a child that has not exited by then, which then counts as failed; 0 waits as long as it takes.
	Timeout time.Duration
}

// RunResult is how a Command ended.
type RunResult int

const (
	// RunNotStarted: the child could not be spawned (spawn returned Err in Rust).
	RunNotStarted RunResult = iota
	// RunFailed: it ran but exited unsuccessfully, printed more than Max, could not be read or waited for, or timed out.
	RunFailed
	// RunOK: it exited successfully; the output is what it printed when Output was set.
	RunOK
)

// Runner runs a Command and returns its output and how it ended. Run is the real one; tests pass their own and assert the argv.
type Runner func(Command) ([]byte, RunResult)

// Run runs c as settings-host runs its children (macos_input.rs:73-103,147-175, macos_shell.rs:220-229): stdin /dev/null or the given bytes, stderr /dev/null, the output read up to Max + 1 bytes and the child killed when it prints more or the timeout passes.
func Run(c Command) ([]byte, RunResult) {
	cmd := exec.Command(c.Path, c.Args...)
	if c.Stdin != nil {
		cmd.Stdin = bytes.NewReader(c.Stdin)
	}
	var stdout io.ReadCloser
	if c.Output {
		pipe, err := cmd.StdoutPipe()
		if err != nil {
			return nil, RunNotStarted
		}
		stdout = pipe
	}
	if err := cmd.Start(); err != nil {
		return nil, RunNotStarted
	}
	var timedOut atomic.Bool
	if c.Timeout > 0 {
		timer := time.AfterFunc(c.Timeout, func() {
			timedOut.Store(true)
			_ = cmd.Process.Kill()
		})
		defer timer.Stop()
	}
	var out []byte
	failed := false
	if stdout != nil {
		var err error
		if c.Max > 0 {
			out, err = io.ReadAll(io.LimitReader(stdout, int64(c.Max)+1))
			failed = len(out) > c.Max
		} else {
			out, err = io.ReadAll(stdout)
		}
		if err != nil || failed {
			failed = true
			_ = cmd.Process.Kill()
		}
	}
	if err := cmd.Wait(); err != nil || failed || timedOut.Load() {
		return nil, RunFailed
	}
	return out, RunOK
}

// Open runs tool on target with nothing to read or print and reports whether it succeeded (macos_shell.rs:219-229, macos_translation.rs:88-100).
func Open(run Runner, tool, target string) bool {
	_, result := run(Command{Path: tool, Args: []string{target}})
	return result == RunOK
}

var (
	errSymlinkAncestor = errors.New("directory has a symbolic-link ancestor")
	errNotDirectory    = errors.New("directory parent is not a directory")
	errNotRealDir      = errors.New("directory is not a real directory")
)

// CheckDirectoryAncestors checks that path and all its existing ancestors are real directories, so nothing is read or created through a redirected directory (macos_shell.rs:176-205, the Tauri atomic_file::check_directory_ancestors). A symbolic link only root can make (pathtrust.IsRootOnlyLink: /var, /tmp, /etc into /private) is allowed; missing levels are fine, as the caller is about to create them.
func CheckDirectoryAncestors(path string) error {
	current := ""
	for _, component := range pathtrust.Components(path) {
		switch {
		case component.Kind == pathtrust.RootDir:
			current = "/"
		default:
			current = pathtrust.Join(current, component.Name)
		}
		if component.Kind != pathtrust.Normal {
			continue
		}
		info, err := os.Lstat(current)
		switch {
		case err == nil && info.Mode()&fs.ModeSymlink != 0:
			if !pathtrust.IsRootOnlyLink(current) {
				return errSymlinkAncestor
			}
		case err == nil && !info.IsDir():
			return errNotDirectory
		case err == nil:
		case errors.Is(err, fs.ErrNotExist):
			return nil
		default:
			return err
		}
	}
	return nil
}

// CreateDirectoryAndCheck creates path when it and its existing ancestors are real directories, then checks it is one (macos_shell.rs:207-218, the Tauri atomic_file::create_directory_and_check). Missing levels are created with mode 0777 less the umask, as create_dir_all creates them.
func CreateDirectoryAndCheck(path string) error {
	if err := CheckDirectoryAncestors(path); err != nil {
		return err
	}
	if err := os.MkdirAll(path, 0o777); err != nil {
		return err
	}
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if info.Mode()&fs.ModeSymlink != 0 || !info.IsDir() {
		return errNotRealDir
	}
	return nil
}
