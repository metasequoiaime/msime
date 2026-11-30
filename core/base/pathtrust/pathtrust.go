// Package pathtrust is the Go port of crates/path-trust (MPL-2.0, like the crate it follows). Storage paths are checked for symbolic links so that a link someone planted cannot redirect the client's writes elsewhere, but on the way to every app's storage some links belong to the operating system, and refusing them too would refuse all storage on that platform. This package is the one place that lists those system links; every package that walks a storage path component by component asks it.
//
// Paths are compared the way Rust's std::path compares them (component by component, without resolving ".."), so that this port answers exactly as the crate does for the same input.
package pathtrust

import (
	"errors"
	"io/fs"
	"os"
	"runtime"
)

// ErrSymlink is the error RejectSymlinkedComponents returns for a link it does not trust.
var ErrSymlink = errors.New("path contains a symbolic link")

type alias struct{ link, target string }

// systemAliases are the system links a storage path may pass through on this platform, each with its one trusted target.
//
//   - On macOS and iOS /tmp and /var are links into /private; the temporary directory and every user's directories are below them, and on a real iPhone the app containers and App Group containers are under /var/mobile (Foundation may hand out the path with or without the /private prefix).
//   - Android 11 isolates app data: in the app's own mount namespace /data/user/0 is a link to /data/data, and the primary user's Context.getFilesDir() goes through it. adb shell does not see this link.
func systemAliases() []alias {
	switch runtime.GOOS {
	case "darwin", "ios":
		return []alias{{"/tmp", "/private/tmp"}, {"/var", "/private/var"}}
	case "android":
		return []alias{{"/data/user/0", "/data/data"}}
	default:
		return nil
	}
}

// TrustedSystemAliasTarget reports whether path is one of this platform's system links and target, read from it (possibly relative), resolves to exactly the one target that link is trusted to point at. The name alone does not prove the system owns the link, so the target is checked too.
func TrustedSystemAliasTarget(path, target string) bool {
	for _, a := range systemAliases() {
		if !Same(path, a.link) {
			continue
		}
		parent, ok := Parent(path)
		if !ok {
			parent = "/"
		}
		return Same(normalizeLexical(Join(parent, target)), a.target)
	}
	return false
}

// IsTrustedSystemAlias reports whether path is a symbolic link the system itself placed on this platform, see TrustedSystemAliasTarget.
//
// Linux has no fixed list: ostree systems such as Fedora Silverblue link /home to var/home, and a /home moved to another disk is often linked back. There only a link that root alone can create or change is trusted, see IsRootOnlyLink.
func IsTrustedSystemAlias(path string) bool {
	if runtime.GOOS == "linux" {
		return IsRootOnlyLink(path)
	}
	if len(systemAliases()) == 0 {
		return false
	}
	target, err := os.Readlink(path)
	return err == nil && TrustedSystemAliasTarget(path, target)
}

// RejectSymlinkedComponents refuses a symbolic link at any level of path, the last one included. The one exception is at most one trusted system link above the last level, and only in an absolute path.
//
// Levels that do not exist are accepted, the caller is about to create them; other I/O errors are returned unchanged.
func RejectSymlinkedComponents(path string) error {
	current := ""
	sawSystemAlias := false
	parts := Components(path)
	for index, part := range parts {
		switch part.Kind {
		case CurDir:
			continue
		case Normal:
			current = pushComponent(current, part)
		default:
			current = pushComponent(current, part)
			continue
		}
		info, err := os.Lstat(current)
		switch {
		case err == nil && info.Mode()&fs.ModeSymlink != 0:
			last := index+1 == len(parts)
			if last || sawSystemAlias || !IsAbs(path) || !IsTrustedSystemAlias(current) {
				return &fs.PathError{Op: "reject symlink", Path: path, Err: ErrSymlink}
			}
			sawSystemAlias = true
		case err == nil:
		case errors.Is(err, fs.ErrNotExist):
		default:
			return err
		}
	}
	return nil
}

func normalizeLexical(path string) string {
	var kept []Component
	for _, part := range Components(path) {
		switch part.Kind {
		case CurDir:
		case ParentDir:
			// PathBuf::pop: a root or a prefix is never popped, and ".." with nothing to pop is dropped.
			if len(kept) > 0 && kept[len(kept)-1].Kind == Normal {
				kept = kept[:len(kept)-1]
			}
		default:
			kept = append(kept, part)
		}
	}
	return assemble(kept)
}
