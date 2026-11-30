//go:build !unix

package pathtrust

import "os"

// IsRootOnlyLink is always false where files have no owner and mode bits.
func IsRootOnlyLink(path string) bool {
	return false
}

// MultiLinkIsTrusted never trusts a multi-link file where directories have no owner and mode bits, Windows among them.
func MultiLinkIsTrusted(file *os.File, path string) (bool, error) {
	return false, nil
}

// MultiLinkInDirectoryIsTrusted never trusts a multi-link file where directories have no owner and mode bits.
func MultiLinkInDirectoryIsTrusted(directory *os.File) (bool, error) {
	return false, nil
}

// MultiLinkPathIsTrusted never trusts a multi-link file where directories have no owner and mode bits.
func MultiLinkPathIsTrusted(path string) (bool, error) {
	return false, nil
}
