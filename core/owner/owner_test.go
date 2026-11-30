package owner_test

import (
	"bufio"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"msime/core/owner"
)

// ownerHelperEnv names the state root a re-executed test binary contends for; ownerHelperRun selects only the helper test in it.
const (
	ownerHelperEnv = "MSIME_OWNER_HELPER_STATE_ROOT"
	ownerHelperRun = "^TestOwnerHelperProcess$"
)

// TestOwnerHelperProcess is the second process of the contention tests. Run directly it does nothing. Re-executed with ownerHelperEnv set, it tries to take the owner lock, prints "held" or "busy", keeps what it got until its standard input is closed and then releases it.
func TestOwnerHelperProcess(t *testing.T) {
	stateRoot := os.Getenv(ownerHelperEnv)
	if stateRoot == "" {
		return
	}
	held, ok, err := owner.Acquire(stateRoot)
	if err != nil {
		os.Stdout.WriteString("error " + err.Error() + "\n")
		os.Exit(2)
	}
	if ok {
		os.Stdout.WriteString("held\n")
	} else {
		os.Stdout.WriteString("busy\n")
	}
	io.Copy(io.Discard, os.Stdin)
	if ok {
		if err := held.Release(); err != nil {
			os.Exit(3)
		}
	}
	os.Exit(0)
}

// ownerHelper is a running helper process and the line it reported.
type ownerHelper struct {
	cmd    *exec.Cmd
	stdin  io.WriteCloser
	result string
}

// ownerStartHelper starts the helper on stateRoot and waits until it has reported whether it took the lock.
func ownerStartHelper(t *testing.T, stateRoot string) *ownerHelper {
	t.Helper()
	cmd := exec.Command(os.Args[0], "-test.run="+ownerHelperRun, "-test.count=1")
	cmd.Env = append(os.Environ(), ownerHelperEnv+"="+stateRoot)
	cmd.Stderr = os.Stderr
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	helper := &ownerHelper{cmd: cmd, stdin: stdin}
	t.Cleanup(func() { helper.stop(t) })
	line, err := bufio.NewReader(stdout).ReadString('\n')
	if err != nil {
		t.Fatalf("helper output: %q, %v", line, err)
	}
	helper.result = strings.TrimSpace(line)
	if helper.result != "held" && helper.result != "busy" {
		t.Fatalf("helper reported %q", helper.result)
	}
	return helper
}

// stop closes the helper's standard input, which makes it release what it holds and exit, and waits for it. It may be called more than once.
func (h *ownerHelper) stop(t *testing.T) {
	t.Helper()
	if h.cmd == nil {
		return
	}
	cmd := h.cmd
	h.cmd = nil
	h.stdin.Close()
	if err := cmd.Wait(); err != nil {
		t.Errorf("helper exited with %v", err)
	}
}

func ownerAcquire(t *testing.T, stateRoot string) (*owner.Owner, bool) {
	t.Helper()
	held, ok, err := owner.Acquire(stateRoot)
	if err != nil {
		t.Fatal(err)
	}
	if ok != (held != nil) {
		t.Fatalf("held = %v with owner %v", ok, held)
	}
	return held, ok
}

func ownerLockPath(stateRoot string) string {
	return filepath.Join(stateRoot, owner.RunDirectory, owner.LockName)
}

func ownerRequireLockFile(t *testing.T, stateRoot string) {
	t.Helper()
	info, err := os.Lstat(ownerLockPath(stateRoot))
	if err != nil {
		t.Fatalf("the lock file is gone: %v", err)
	}
	if !info.Mode().IsRegular() {
		t.Fatalf("the lock file is %v", info.Mode())
	}
}

func TestOwnerAcquireCreatesPrivateRunAndLockFile(t *testing.T) {
	stateRoot := t.TempDir()
	held, ok := ownerAcquire(t, stateRoot)
	if !ok {
		t.Fatal("the first Acquire did not take the lock")
	}
	defer held.Release()
	run, err := os.Lstat(filepath.Join(stateRoot, owner.RunDirectory))
	if err != nil {
		t.Fatal(err)
	}
	if !run.IsDir() {
		t.Fatalf("run is %v", run.Mode())
	}
	lock, err := os.Lstat(ownerLockPath(stateRoot))
	if err != nil {
		t.Fatal(err)
	}
	if !lock.Mode().IsRegular() {
		t.Fatalf("the lock file is %v", lock.Mode())
	}
	if runtime.GOOS != "windows" {
		if mode := run.Mode().Perm(); mode != 0o700 {
			t.Fatalf("run mode = %o, want 700", mode)
		}
		if mode := lock.Mode().Perm(); mode != 0o600 {
			t.Fatalf("lock file mode = %o, want 600", mode)
		}
	}
}

func TestOwnerAcquireUsesAnExistingRunDirectory(t *testing.T) {
	stateRoot := t.TempDir()
	if err := os.Mkdir(filepath.Join(stateRoot, owner.RunDirectory), 0o700); err != nil {
		t.Fatal(err)
	}
	held, ok := ownerAcquire(t, stateRoot)
	if !ok {
		t.Fatal("Acquire did not take the lock")
	}
	if err := held.Release(); err != nil {
		t.Fatal(err)
	}
}

func TestOwnerAcquireNeedsAnExistingStateRoot(t *testing.T) {
	stateRoot := filepath.Join(t.TempDir(), "missing")
	if _, ok, err := owner.Acquire(stateRoot); err == nil || ok {
		t.Fatalf("Acquire on a missing state root: held = %v, err = %v", ok, err)
	}
	if _, err := os.Lstat(stateRoot); !os.IsNotExist(err) {
		t.Fatalf("the state root was created: %v", err)
	}
}

func TestOwnerOneHolderInProcess(t *testing.T) {
	stateRoot := t.TempDir()
	first, ok := ownerAcquire(t, stateRoot)
	if !ok {
		t.Fatal("the first Acquire did not take the lock")
	}
	if _, ok := ownerAcquire(t, stateRoot); ok {
		t.Fatal("a second Acquire took the held lock")
	}
	if err := first.Release(); err != nil {
		t.Fatal(err)
	}
	if err := first.Release(); err != nil {
		t.Fatalf("a second Release: %v", err)
	}
	ownerRequireLockFile(t, stateRoot)
	second, ok := ownerAcquire(t, stateRoot)
	if !ok {
		t.Fatal("the released lock could not be taken")
	}
	if err := second.Release(); err != nil {
		t.Fatal(err)
	}
	ownerRequireLockFile(t, stateRoot)
}

func TestOwnerOneHolderAcrossProcesses(t *testing.T) {
	stateRoot := t.TempDir()

	first := ownerStartHelper(t, stateRoot)
	if first.result != "held" {
		t.Fatalf("the first process reported %q", first.result)
	}
	if _, ok := ownerAcquire(t, stateRoot); ok {
		t.Fatal("this process took the lock another process holds")
	}
	if contender := ownerStartHelper(t, stateRoot); contender.result != "busy" {
		t.Fatalf("a second process reported %q while the first holds the lock", contender.result)
	}

	first.stop(t)
	ownerRequireLockFile(t, stateRoot)
	held, ok := ownerAcquire(t, stateRoot)
	if !ok {
		t.Fatal("the lock was not free after the holding process released it")
	}
	if contender := ownerStartHelper(t, stateRoot); contender.result != "busy" {
		t.Fatalf("another process reported %q while this process holds the lock", contender.result)
	}
	if err := held.Release(); err != nil {
		t.Fatal(err)
	}
	ownerRequireLockFile(t, stateRoot)

	if last := ownerStartHelper(t, stateRoot); last.result != "held" {
		t.Fatalf("another process reported %q after this process released the lock", last.result)
	}
	ownerRequireLockFile(t, stateRoot)
}

func TestOwnerHolderExitReleasesTheLock(t *testing.T) {
	stateRoot := t.TempDir()
	holder := ownerStartHelper(t, stateRoot)
	if holder.result != "held" {
		t.Fatalf("the helper reported %q", holder.result)
	}
	// Killing the holder without Release still frees the lock: the system drops a lock with the last descriptor of the process.
	if err := holder.cmd.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	holder.cmd.Wait()
	holder.cmd = nil
	holder.stdin.Close()
	held, ok := ownerAcquire(t, stateRoot)
	if !ok {
		t.Fatal("the lock of a killed holder was not free")
	}
	if err := held.Release(); err != nil {
		t.Fatal(err)
	}
	ownerRequireLockFile(t, stateRoot)
}

// ownerSymlink makes link point to target. On Windows creating a symbolic link needs the symbolic-link privilege (Developer Mode), which a Windows run of these tests must have.
func ownerSymlink(t *testing.T, target, link string) {
	t.Helper()
	if err := os.Symlink(target, link); err != nil {
		t.Fatalf("symlink: %v", err)
	}
}

func ownerRequireRefused(t *testing.T, stateRoot string) {
	t.Helper()
	held, ok, err := owner.Acquire(stateRoot)
	if err == nil {
		if held != nil {
			held.Release()
		}
		t.Fatalf("Acquire through a symbolic link succeeded: held = %v", ok)
	}
	if ok || held != nil {
		t.Fatalf("Acquire failed with %v but reported held = %v", err, ok)
	}
}

func ownerRequireEmpty(t *testing.T, directory string) {
	t.Helper()
	entries, err := os.ReadDir(directory)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("%d entries were created through the symbolic link", len(entries))
	}
}

func TestOwnerRefusesSymlinkedStateRoot(t *testing.T) {
	base := t.TempDir()
	target := filepath.Join(base, "target")
	if err := os.Mkdir(target, 0o700); err != nil {
		t.Fatal(err)
	}
	stateRoot := filepath.Join(base, "state")
	ownerSymlink(t, target, stateRoot)
	ownerRequireRefused(t, stateRoot)
	ownerRequireEmpty(t, target)
}

func TestOwnerRefusesSymlinkedRunDirectory(t *testing.T) {
	stateRoot := t.TempDir()
	target := filepath.Join(t.TempDir(), "elsewhere")
	if err := os.Mkdir(target, 0o700); err != nil {
		t.Fatal(err)
	}
	ownerSymlink(t, target, filepath.Join(stateRoot, owner.RunDirectory))
	ownerRequireRefused(t, stateRoot)
	ownerRequireEmpty(t, target)
}

func TestOwnerRefusesSymlinkedLockFile(t *testing.T) {
	stateRoot := t.TempDir()
	if err := os.Mkdir(filepath.Join(stateRoot, owner.RunDirectory), 0o700); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(t.TempDir(), "target.lock")
	if err := os.WriteFile(target, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	ownerSymlink(t, target, ownerLockPath(stateRoot))
	ownerRequireRefused(t, stateRoot)

	// A dangling link must not make Acquire create its target either.
	dangling := filepath.Join(t.TempDir(), "never-created.lock")
	if err := os.Remove(ownerLockPath(stateRoot)); err != nil {
		t.Fatal(err)
	}
	ownerSymlink(t, dangling, ownerLockPath(stateRoot))
	ownerRequireRefused(t, stateRoot)
	if _, err := os.Lstat(dangling); !os.IsNotExist(err) {
		t.Fatalf("the link target was created: %v", err)
	}
}

func TestOwnerRefusesHardLinkedLockFile(t *testing.T) {
	stateRoot := t.TempDir()
	if err := os.Mkdir(filepath.Join(stateRoot, owner.RunDirectory), 0o700); err != nil {
		t.Fatal(err)
	}
	other := filepath.Join(t.TempDir(), "other.lock")
	if err := os.WriteFile(other, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(other, ownerLockPath(stateRoot)); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := owner.Acquire(stateRoot); err == nil || ok {
		t.Fatalf("Acquire on a hard-linked lock file: held = %v, err = %v", ok, err)
	}
}

func TestOwnerRefusesANonRegularLockFile(t *testing.T) {
	stateRoot := t.TempDir()
	if err := os.MkdirAll(ownerLockPath(stateRoot), 0o700); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := owner.Acquire(stateRoot); err == nil || ok {
		t.Fatalf("Acquire on a directory named like the lock file: held = %v, err = %v", ok, err)
	}
	info, err := os.Lstat(ownerLockPath(stateRoot))
	if err != nil || info.Mode().Type() != fs.ModeDir {
		t.Fatalf("the directory was changed: %v, %v", info, err)
	}
}
