//go:build linux && !android

package linux

import (
	"errors"
	"io/fs"
	"os"
	"strings"
	"time"

	"msime/core/base/text"
	"msime/core/base/weburl"
)

// This file is the opener half of crates/settings-host/src/linux_shell.rs: linux.open_directory creates the directory through real directories only and opens it with xdg-open, as the Tauri skin folder command did (linux_shell.rs:5, :246-258, :326-352); linux.open_url hands an https URL without user information to xdg-open, as the Tauri open_external_url did (linux_shell.rs:6, :354-397). The opener receives its argument as one argument, never through a shell. core/svc's linux_shell area answers the methods.

const (
	// ShellOpener is the desktop opener every Linux desktop provides, found on PATH as the Tauri shell found it (linux_shell.rs:24-25).
	ShellOpener = "xdg-open"
	// shellDirectoryOpenTimeout is how long a directory opener may take: the Tauri skin folder command's deadline (linux_shell.rs:26-27).
	shellDirectoryOpenTimeout = 3 * time.Second
	// shellURLOpenCheck is how long a URL opener is watched for an early failure before it counts as started: generic-mode xdg-open waits on the browser (linux_shell.rs:28-29).
	shellURLOpenCheck = time.Second
	// ShellMaxPathBytes is the longest path accepted in a request, as the exports accept (linux_shell.rs:30-31).
	ShellMaxPathBytes = 16_384
	// ShellMaxURLBytes is the longest URL handed to the opener, as the Tauri shell accepted (linux_shell.rs:32-33).
	ShellMaxURLBytes = 4096
)

// ErrShellStorage is what ShellOpenDirectoryWith fails with: the directory cannot be created through real directories, or the opener does not open it. core/svc answers it as storage.
var ErrShellStorage = errors.New("storage")

// errShellNotRealDirectory is create_directory_and_check's failure for a path that is a symbolic link or not a directory once created (linux_shell.rs:250-256).
var errShellNotRealDirectory = errors.New("directory is not a real directory")

// ShellCreateDirectoryAndCheck creates path when it and its existing ancestors are real directories, then checks it is one, the Tauri atomic_file::create_directory_and_check (linux_shell.rs:246-258). New levels get the mode std::fs::create_dir_all gives them (0777 less the umask).
func ShellCreateDirectoryAndCheck(path string) error {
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
		return &fs.PathError{Op: "create directory", Path: path, Err: errShellNotRealDirectory}
	}
	return nil
}

// ShellOpenDirectoryWith creates the directory at path and opens it with opener in place of xdg-open (open_directory_with, linux_shell.rs:326-336): nil, or ErrShellStorage. The opener gets the path as the page named it, not canonicalized, so the file manager shows that path.
func ShellOpenDirectoryWith(path string, opener func(string) bool) error {
	if ShellCreateDirectoryAndCheck(path) != nil {
		return ErrShellStorage
	}
	if !opener(path) {
		return ErrShellStorage
	}
	return nil
}

// ShellOpenDirectory is the opener linux.open_directory uses: xdg-open with the path, which must exit successfully within the Tauri command's deadline (linux_shell.rs:349-351).
func ShellOpenDirectory(path string) bool {
	return shellRunStatus(ShellOpener, path, shellDirectoryOpenTimeout)
}

// ShellOpenURL is the opener linux.open_url uses: xdg-open with the URL, started as a launcher that may keep running with the browser (linux_shell.rs:396).
func ShellOpenURL(url string) bool {
	return setupLaunch(ShellOpener, []string{url}, shellURLOpenCheck)
}

// ShellExternalURLIsSafe is external_url_is_safe (linux_shell.rs:354-370), the Tauri rules: at most 4096 bytes of printable text without quotes, pipes, angle brackets or backslashes, https:// followed by an authority rather than a path, and a URL the WHATWG parser accepts with the https scheme, a non-empty host and no user information.
func ShellExternalURLIsSafe(url string) bool {
	if len(url) > ShellMaxURLBytes || !text.IsBoundedText(url, ShellMaxURLBytes) {
		return false
	}
	for i := 0; i < len(url); i++ {
		switch b := url[i]; {
		case b <= ' ', b == '"', b == '\'', b == '`', b == '|', b == '<', b == '>', b == '\\':
			return false
		}
	}
	rest, ok := strings.CutPrefix(url, "https://")
	if !ok || rest == "" || rest[0] == '/' {
		return false
	}
	parsed, err := weburl.Parse(url)
	if err != nil || parsed.Scheme() != "https" {
		return false
	}
	if host, ok := parsed.Host(); !ok || host == "" {
		return false
	}
	if parsed.Username() != "" {
		return false
	}
	if _, ok := parsed.Password(); ok {
		return false
	}
	return true
}

// shellRunStatus runs program with argument and nothing to read or print, in a process group of its own so a terminal's signals do not reach it, for at most timeout; true when it exited successfully in time (run_status, linux_shell.rs:260-285). One still running at the deadline is killed and reaped, so a hung opener cannot stay attached to the settings; as in the Rust, only the opener itself is killed, not what it started in its group.
func shellRunStatus(program, argument string, timeout time.Duration) bool {
	cmd := setupCommand(program, []string{argument})
	cmd.SysProcAttr = setupOwnGroup()
	if cmd.Start() != nil {
		return false
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case err := <-done:
		return err == nil
	case <-timer.C:
		_ = cmd.Process.Kill()
		<-done
		return false
	}
}
