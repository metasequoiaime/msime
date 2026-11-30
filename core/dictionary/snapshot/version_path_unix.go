//go:build !windows && (!darwin || ios)

package snapshot

import "path/filepath"

func canonicalVersionPath(path string) (string, error) {
	return filepath.EvalSymlinks(path)
}
