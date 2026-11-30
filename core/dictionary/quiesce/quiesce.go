// Package quiesce is the Go port of the dictionary maintenance lease of crates/client-services/src/dictionary/quiesce.rs, without the part that needs the engine's DictionaryAccess (QuiescedHosts, quiesce.rs:304-389, which runs its attempts under the engine's maintenance lock and is ported with the engine lease).
//
// Importing, editing or clearing learned data needs the engine's exclusive dictionary lock, and every open input session holds it shared. The Linux hosts (IBus, Fcitx5), the macOS input method and the Windows TIP are other processes, so a writer puts a lease beside the lock: the hosts check it on their preference timers, finish the composition, close their sessions and open no new ones while it is live. The lease holds its own expiry (Unix milliseconds on the first line, at most 30 seconds ahead), so a writer that dies mid-import cannot leave input off for longer than that. The file name, the expiry line and the 30 second bound are shared with platforms/common/DictionaryQuiesceLeaseFormat.h.
//
// More than one process writes the lease: the settings window, the msime-mcp server, the macOS input method for its own dictionary window and the Linux setup script. Each Rust, C++ and Go writer puts a second line naming itself (`<pid> <serial>`) and removes the lease only while the file still holds exactly what it wrote, so one writer finishing does not take down a lease another one is still working under. Publishing and removing both run under the exclusive lock on the persistent file .msime-dictionary-quiesce.lock (flock on Unix, LockFileEx on Windows, the lock Rust's file_lock takes), which makes the owner check and the removal one step for every cooperating writer. A new lease is written to `<lease>.<pid>-<serial>` and renamed into place, so a host never reads half of one. The hosts read only the first line.
package quiesce

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"msime/core/base/pathtrust"
	"msime/core/base/storage"
)

const (
	// LeaseName is the lease file below the user data directory (quiesce.rs:17).
	LeaseName = ".msime-dictionary-quiesce"
	// LeaseLockName is the persistent advisory lock that serializes lease publishers and removers (quiesce.rs:21). The lease path itself is replaced atomically, but checking its owner and removing it are otherwise a check-then-remove race across writers.
	LeaseLockName = ".msime-dictionary-quiesce.lock"
	// RetryBudget is how long a busy dictionary is retried under the lease: long enough for the IBus host's one-second timer to come round twice (quiesce.rs:26).
	RetryBudget = 2500 * time.Millisecond
	// RetryInterval is the pause between two attempts under the lease (quiesce.rs:27).
	RetryInterval = 50 * time.Millisecond
	// Busy is the host API's reason when an input session holds the dictionaries (quiesce.rs:29).
	Busy = "dictionary maintenance busy"
	// LeaseMaxMs is how far ahead of now an expiry may lie for the hosts to honour the lease (kDictionaryQuiesceLeaseMaxMs, DictionaryQuiesceLeaseFormat.h:18). It is also the lease duration every writer uses.
	LeaseMaxMs = 30_000

	leaseDuration = LeaseMaxMs * time.Millisecond
	// maxLeaseBytes bounds what a writer reads back of the lease (quiesce.rs:33). The native reader consumes at most 31 bytes; the bound is generous for the owner line while keeping a corrupt lease from causing an unbounded allocation.
	maxLeaseBytes = 4096
	// liveReadBytes is what the Linux and macOS hosts read of the lease: a 32-byte buffer read once, leaving room for the terminator (DictionaryQuiesceLease.h:62-66).
	liveReadBytes = 31
	// windowsLiveReadBytes is the bound of the Windows TIP's read (kDictionaryQuiesceLeaseMaxBytes, DictionaryQuiesceLeaseFormat.h:19, used at platforms/windows/common/DictionaryQuiesceLease.h:20).
	windowsLiveReadBytes = 256
	// staleLockOpenRetries bounds the retries of a lock-file open that APFS answered with ENOENT while another thread was creating the file (quiesce.rs:95-117).
	staleLockOpenRetries = 10
)

var (
	// nextSerial numbers this process's leases, as NEXT does in Lease::acquire (quiesce.rs:156), so two leases in one process are told apart and never stage over each other.
	nextSerial atomic.Uint64

	errReleased        = errors.New("dictionary quiesce lease already released")
	errClockBeforeUnix = errors.New("clock before the epoch")
)

// Lease is the lease as one writer holds it: where it is and what this writer last put there (quiesce.rs:140-152). It is safe for concurrent use; Publish and Release serialize on it.
type Lease struct {
	mu sync.Mutex

	userData string
	path     string
	files    leaseFiles
	// owner is the process and a number no other lease in it has, so two leases in one process are told apart too.
	owner string
	// serial is the number in owner, which also names this lease's staged file.
	serial   uint64
	written  string
	released bool
}

// Acquire opens the lease below userData and publishes it (Lease::acquire, quiesce.rs:155-174). On Unix the user data directory is opened once and every later publish and the release stay bound to that directory even if its path is replaced. A lease that could not be published is released again, as dropping it does in Rust.
func Acquire(userData string) (*Lease, error) {
	serial := nextSerial.Add(1) - 1
	files, err := openLeaseFiles(userData)
	if err != nil {
		return nil, err
	}
	lease := &Lease{
		userData: userData,
		path:     pathtrust.Join(userData, LeaseName),
		files:    files,
		owner:    fmt.Sprintf("%d %d", os.Getpid(), serial),
		serial:   serial,
	}
	if err := lease.Publish(); err != nil {
		lease.Release()
		return nil, err
	}
	return lease, nil
}

// Publish writes the lease with an expiry LeaseMaxMs from now, replacing any earlier one in a single rename so a host never reads a partial file (Lease::publish, quiesce.rs:176-193). It waits for the lease lock.
func (l *Lease) Publish() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.released {
		return errReleased
	}
	unlock, err := l.files.lockExclusive(l.path)
	if err != nil {
		return err
	}
	err = l.publishLocked()
	unlockErr := unlock()
	if err != nil {
		return err
	}
	return unlockErr
}

// stagedLeaseName is the name a lease is staged under before its rename: `<lease>.<pid>-<serial>`, as the Rust and C++ writers name theirs (quiesce.rs:201, DictionaryQuiesceLease.h:126-127), which IsLeaseFile recognizes.
func stagedLeaseName(pid int, serial uint64) string {
	return fmt.Sprintf("%s.%d-%d", LeaseName, pid, serial)
}

// publishLocked is Lease::publish_locked (quiesce.rs:195-257): the expiry line and the owner line, staged in a new 0600 file that must not exist yet, synced, then renamed over the lease.
func (l *Lease) publishLocked() error {
	expiry := time.Now().Add(leaseDuration).UnixMilli()
	if expiry < 0 {
		return errClockBeforeUnix
	}
	stagedName := stagedLeaseName(os.Getpid(), l.serial)
	staged := pathtrust.Join(l.userData, stagedName)
	if err := storage.RejectSymlink(l.path); err != nil {
		return err
	}
	if err := storage.RejectSymlink(staged); err != nil {
		return err
	}
	// The owner line tells this lease from one another writer put up; the expiry alone could coincide.
	contents := fmt.Sprintf("%d\n%s\n", expiry, l.owner)
	output, err := l.files.createStaged(staged, stagedName)
	if err != nil {
		return err
	}
	_, err = output.WriteString(contents)
	if err == nil {
		err = output.Sync()
	}
	// Closing before the rename changes nothing on Unix and lets Windows rename a file nobody holds open.
	output.Close()
	if err != nil {
		l.files.removeStaged(staged, stagedName)
		return err
	}
	if err := l.files.renameStaged(staged, stagedName, l.path); err != nil {
		l.files.removeStaged(staged, stagedName)
		return err
	}
	l.written = contents
	return nil
}

// removeIfCurrentLocked removes the lease only while it still holds exactly what this writer last wrote (quiesce.rs:259-270). The caller holds the lease lock.
func (l *Lease) removeIfCurrentLocked() {
	current, err := l.files.readCurrent(l.path)
	if err == nil && current == l.written {
		l.files.removeCurrent(l.path)
	}
}

// Release removes the lease if it is still the one this writer last wrote, under the lease lock, and closes the lease's files (Drop for Lease, quiesce.rs:273-290). A lease another writer replaced, or one a host raised over it, is left in place. It may be called more than once.
func (l *Lease) Release() {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.released {
		return
	}
	l.released = true
	if unlock, err := l.files.lockExclusive(l.path); err == nil {
		l.removeIfCurrentLocked()
		unlock()
	}
	l.files.close()
}

// IsLeaseFile reports whether name is the lease itself, a lease still being staged under `<lease>.<pid>-<n>` (by these writers and by the macOS input method), or the persistent coordination lock (is_lease_file, quiesce.rs:292-302). Copying any of them along with the user directory would carry stale maintenance state into the copy. A name that is not UTF-8 is none of them, as OsStr::to_str fails for it in Rust.
func IsLeaseFile(name string) bool {
	if !utf8.ValidString(name) {
		return false
	}
	rest, ok := strings.CutPrefix(name, LeaseName)
	return ok && (rest == "" || strings.HasPrefix(rest, "."))
}

// LeaseLive is the hosts' rule for lease contents, dictionary_quiesce_lease_live of DictionaryQuiesceLeaseFormat.h:21-31: the decimal digits up to the first newline (or the end) are the expiry in Unix milliseconds, anything else before the newline or a number that would overflow int64 makes the lease dead, and a live lease expires after nowMs and at most LeaseMaxMs after it. Both the Rust format (expiry line, then owner line) and the Linux setup script's expiry line alone pass.
func LeaseLive(contents []byte, nowMs int64) bool {
	const maxInt64 = int64(^uint64(0) >> 1)
	var expiry int64
	digits := false
	for _, c := range contents {
		if c == '\n' {
			break
		}
		if c < '0' || c > '9' || expiry > (maxInt64-9)/10 {
			return false
		}
		expiry = expiry*10 + int64(c-'0')
		digits = true
	}
	return digits && expiry > nowMs && expiry-nowMs <= LeaseMaxMs
}
