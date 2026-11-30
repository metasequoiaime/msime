//go:build linux && !android

package linux

import (
	"io/fs"
	"os"
	"syscall"
)

// setupPrivate is the owner and mode half of installer_account_state (linux_setup.rs:294-296): owned by the effective user, nothing open to group or others.
func setupPrivate(info fs.FileInfo) bool {
	stat, ok := info.Sys().(*syscall.Stat_t)
	return ok && int(stat.Uid) == os.Geteuid() && info.Mode().Perm()&0o077 == 0
}

// setupKillGroup sends SIGKILL to the process group pid leads, as kill_process_group does (linux_setup.rs:481-485); a group that no longer exists is not an error worth reporting.
func setupKillGroup(pid int) {
	if pid > 0 {
		_ = syscall.Kill(-pid, syscall.SIGKILL)
	}
}

// setupOwnGroup puts a child in a new process group of its own, Rust's CommandExt::process_group(0).
func setupOwnGroup() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{Setpgid: true}
}
