//go:build unix

package pathtrust_test

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"golang.org/x/sys/unix"

	"msime/core/base/pathtrust"
	"msime/core/base/pathtrust/pathtrusttest"
)

func canonicalTempDir(t *testing.T) string {
	t.Helper()
	directory, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return directory
}

func TestRejectsLinksTheSystemDidNotMake(t *testing.T) {
	outside := t.TempDir()
	root := canonicalTempDir(t)
	linked := filepath.Join(root, "linked")
	if err := pathtrusttest.UntrustedSymlink(outside, linked); err != nil {
		t.Fatal(err)
	}
	if pathtrust.RejectSymlinkedComponents(filepath.Join(linked, "missing/below")) == nil {
		t.Error("a path below a planted link was accepted")
	}
	if pathtrust.RejectSymlinkedComponents(linked) == nil {
		t.Error("a planted link as the last level was accepted")
	}
	if err := pathtrust.RejectSymlinkedComponents(filepath.Join(root, "missing/below")); err != nil {
		t.Errorf("missing levels below a real directory: %v", err)
	}
}

func TestRootOnlyLinksNeedRootAndAClosedDirectory(t *testing.T) {
	directory := t.TempDir()
	link := filepath.Join(directory, "home")
	if err := os.Symlink(directory, link); err != nil {
		t.Fatal(err)
	}
	var status unix.Stat_t
	if err := unix.Lstat(link, &status); err != nil {
		t.Fatal(err)
	}
	// The temporary directory belongs to the user running the test and is closed to others (0700), so the link is trusted only when the test runs as root, as it does in a Linux container.
	asRoot := status.Uid == 0
	if got := pathtrust.IsRootOnlyLink(link); got != asRoot {
		t.Errorf("IsRootOnlyLink(link) = %v, want %v", got, asRoot)
	}
	if pathtrust.IsRootOnlyLink(directory) {
		t.Error("a directory is not a link")
	}
	// Once others may write the directory, they may have replaced the link.
	if err := os.Chmod(directory, 0o777); err != nil {
		t.Fatal(err)
	}
	if pathtrust.IsRootOnlyLink(link) {
		t.Error("a link in a directory others can write is trusted")
	}
}

func TestHardLinkedFilesAreTrustedOnlyInAClosedDirectory(t *testing.T) {
	// Owned by the user running the test (or root) and writable by the owner only, like a package manager's store or the user's own directory.
	directory := t.TempDir()
	if err := pathtrusttest.CloseToOtherUsers(directory); err != nil {
		t.Fatal(err)
	}
	original := filepath.Join(directory, "model")
	linked := filepath.Join(directory, "linked-model")
	if err := os.WriteFile(original, []byte("model"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(original, linked); err != nil {
		t.Fatal(err)
	}
	file, err := os.Open(linked)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	check := func(want bool, label string) {
		t.Helper()
		if got, err := pathtrust.MultiLinkIsTrusted(file, linked); err != nil || got != want {
			t.Errorf("%s: MultiLinkIsTrusted = %v, %v, want %v", label, got, err, want)
		}
		if got, err := pathtrust.MultiLinkPathIsTrusted(linked); err != nil || got != want {
			t.Errorf("%s: MultiLinkPathIsTrusted = %v, %v, want %v", label, got, err, want)
		}
		opened, err := os.Open(directory)
		if err != nil {
			t.Fatal(err)
		}
		defer opened.Close()
		if got, err := pathtrust.MultiLinkInDirectoryIsTrusted(opened); err != nil || got != want {
			t.Errorf("%s: MultiLinkInDirectoryIsTrusted = %v, %v, want %v", label, got, err, want)
		}
	}
	check(true, "0700")
	// When group or others can write the directory, the link may be theirs.
	for _, mode := range []os.FileMode{0o770, 0o707, 0o777} {
		if err := os.Chmod(directory, mode); err != nil {
			t.Fatal(err)
		}
		check(false, mode.String())
	}
	if err := os.Chmod(directory, 0o700); err != nil {
		t.Fatal(err)
	}
}

func TestMultiLinkTrustRefusesADirectoryOfAnotherOwner(t *testing.T) {
	directory := t.TempDir()
	if err := pathtrusttest.CloseToOtherUsers(directory); err != nil {
		t.Fatal(err)
	}
	original := filepath.Join(directory, "model")
	linked := filepath.Join(directory, "linked-model")
	if err := os.WriteFile(original, []byte("model"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(original, linked); err != nil {
		t.Fatal(err)
	}
	file, err := os.Open(linked)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	if unix.Geteuid() == 0 {
		// Root can hand the directory to another user; nobody's 0700 directory is not trusted even though no one else can write it.
		if err := os.Chown(directory, 65534, 65534); err != nil {
			t.Fatal(err)
		}
		if trusted, err := pathtrust.MultiLinkIsTrusted(file, linked); err != nil || trusted {
			t.Errorf("a directory owned by nobody: MultiLinkIsTrusted = %v, %v", trusted, err)
		}
		if trusted, err := pathtrust.MultiLinkPathIsTrusted(linked); err != nil || trusted {
			t.Errorf("a directory owned by nobody: MultiLinkPathIsTrusted = %v, %v", trusted, err)
		}
		return
	}
	// Without root the test cannot give a directory away, so the owner rule is checked on its own with a foreign owner.
	euid := uint32(unix.Geteuid())
	if !pathtrust.OwnerAndModeAreTrustedForTest(0, 0o755, euid) || !pathtrust.OwnerAndModeAreTrustedForTest(euid, 0o700, euid) {
		t.Error("root's or the user's closed directory must be trusted")
	}
	if pathtrust.OwnerAndModeAreTrustedForTest(euid+1, 0o700, euid) {
		t.Error("another user's directory is trusted")
	}
	if pathtrust.OwnerAndModeAreTrustedForTest(0, 0o775, euid) {
		t.Error("a group-writable directory is trusted")
	}
}

func TestMultiLinkTrustChecksTheDirectoryOfTheOpenedFile(t *testing.T) {
	directory := t.TempDir()
	opened := filepath.Join(directory, "opened")
	elsewhere := filepath.Join(directory, "elsewhere")
	if err := os.WriteFile(opened, []byte("opened"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(elsewhere, []byte("elsewhere"), 0o600); err != nil {
		t.Fatal(err)
	}
	file, err := os.Open(opened)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	// The path now names another inode: a file swapped in after the check cannot borrow the directory's trust.
	if trusted, err := pathtrust.MultiLinkIsTrusted(file, elsewhere); err != nil || trusted {
		t.Errorf("another inode: %v, %v", trusted, err)
	}
	if trusted, err := pathtrust.MultiLinkIsTrusted(file, filepath.Join(directory, "missing")); err != nil || trusted {
		t.Errorf("a missing entry: %v, %v", trusted, err)
	}
	// A symbolic link is not a regular file.
	link := filepath.Join(directory, "link")
	if err := os.Symlink(opened, link); err != nil {
		t.Fatal(err)
	}
	if trusted, err := pathtrust.MultiLinkIsTrusted(file, link); err != nil || trusted {
		t.Errorf("a link: %v, %v", trusted, err)
	}
	if trusted, err := pathtrust.MultiLinkPathIsTrusted(link); err != nil || trusted {
		t.Errorf("a link by path: %v, %v", trusted, err)
	}
}

func TestMacOSTrustsOnlyItsListedAliases(t *testing.T) {
	if runtime.GOOS != "darwin" {
		// The listed aliases and /etc being a root-only link are facts about macOS; elsewhere the alias list is checked by TestAliasesRequireTheExactSystemTarget.
		if pathtrust.IsTrustedSystemAlias("/var") || pathtrust.IsTrustedSystemAlias("/etc") {
			t.Error("/var or /etc is trusted outside Apple platforms")
		}
		return
	}
	// /etc, like /var, is root's link in root's own closed /, but macOS trusts only the listed aliases, and only with the exact target.
	if !pathtrust.IsRootOnlyLink("/etc") {
		t.Error("/etc is a root-only link on macOS")
	}
	if pathtrust.IsTrustedSystemAlias("/etc") {
		t.Error("/etc is not a listed alias")
	}
	if !pathtrust.IsTrustedSystemAlias("/var") {
		t.Error("/var is a listed alias")
	}
}

func TestPassesThroughAMacOSSystemAliasOnce(t *testing.T) {
	if runtime.GOOS != "darwin" {
		// Elsewhere /tmp is a real directory and nothing is passed through.
		if err := pathtrust.RejectSymlinkedComponents(filepath.Join(os.TempDir(), "missing")); err != nil {
			t.Errorf("a missing path in the temporary directory: %v", err)
		}
		return
	}
	directory, err := os.MkdirTemp("/tmp", "msime-pathtrust-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(directory)
	if info, err := os.Lstat("/tmp"); err != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("/tmp is not a link: %v", err)
	}
	if err := pathtrust.RejectSymlinkedComponents(filepath.Join(directory, "missing")); err != nil {
		t.Errorf("a path through /tmp: %v", err)
	}
	if pathtrust.RejectSymlinkedComponents("/tmp") == nil {
		t.Error("/tmp itself as the last level was accepted")
	}
}
