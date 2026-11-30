//go:build unix

package pathtrusttest

import (
	"os"

	"golang.org/x/sys/unix"
)

// UntrustedSymlink makes a symbolic link that pathtrust never takes for a system link, for tests of refusals. On Linux a link owned by root in a directory only root can write is trusted (see pathtrust.IsRootOnlyLink), and a test running as root (a test container, a CI job in a container) makes exactly such links, so the link is then handed to nobody.
func UntrustedSymlink(original, link string) error {
	if err := os.Symlink(original, link); err != nil {
		return err
	}
	var status unix.Stat_t
	if err := unix.Lstat(link, &status); err != nil {
		return err
	}
	if status.Uid == 0 {
		return os.Lchown(link, 65534, 65534)
	}
	return nil
}

// OpenToOtherUsers lets other users write directory, for tests of refusals: a multi-link file in such a directory may have been placed by them and is not trusted (see pathtrust.MultiLinkIsTrusted).
func OpenToOtherUsers(directory string) error {
	return os.Chmod(directory, 0o777)
}

// CloseToOtherUsers lets only the owner write directory (0700), for tests of what is allowed. A temporary directory's mode depends on the umask: with umask 002 it is group-writable and a multi-link file in it is not trusted.
func CloseToOtherUsers(directory string) error {
	return os.Chmod(directory, 0o700)
}
