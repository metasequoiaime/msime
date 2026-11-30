package quiesce

import (
	"errors"
	"fmt"
	"io/fs"
	"math"
	"math/rand/v2"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"msime"
	"msime/core/base/filelock"
	"msime/core/base/sjson"
	"msime/core/base/storage"
)

// quiesceLeaseExpiry is the expiry on the lease's first line, as lease_expiry reads it in the Rust tests (quiesce.rs:525-529).
func quiesceLeaseExpiry(t *testing.T, directory string) (uint64, bool) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(directory, LeaseName))
	if err != nil {
		return 0, false
	}
	first, _, _ := strings.Cut(string(data), "\n")
	expiry, err := strconv.ParseUint(first, 10, 64)
	return expiry, err == nil
}

func quiesceExists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

func quiesceAcquire(t *testing.T, userData string) *Lease {
	t.Helper()
	lease, err := Acquire(userData)
	if err != nil {
		t.Fatal(err)
	}
	return lease
}

func quiesceEntries(t *testing.T, directory string) []string {
	t.Helper()
	entries, err := os.ReadDir(directory)
	if err != nil {
		t.Fatal(err)
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	return names
}

// a_lease_another_writer_replaced_is_left_in_place, quiesce.rs:531-541.
func TestQuiesceALeaseAnotherWriterReplacedIsLeftInPlace(t *testing.T) {
	directory := t.TempDir()
	first := quiesceAcquire(t, directory)
	// Another writer takes the lease over while the first is still held.
	second := quiesceAcquire(t, directory)
	first.Release()
	if _, ok := quiesceLeaseExpiry(t, directory); !ok {
		t.Fatal("the first writer removed the lease the second one put up")
	}
	second.Release()
	if quiesceExists(filepath.Join(directory, LeaseName)) {
		t.Fatal("the second writer left its lease behind")
	}
}

// lease_owner_removal_is_serialized_with_a_new_publisher, quiesce.rs:543-568.
func TestQuiesceLeaseOwnerRemovalIsSerializedWithANewPublisher(t *testing.T) {
	directory := t.TempDir()
	first := quiesceAcquire(t, directory)
	lockFile, err := storage.OpenPrivateLockFile(filepath.Join(directory, LeaseLockName))
	if err != nil {
		t.Fatal(err)
	}
	lock, err := filelock.Exclusive(lockFile)
	if err != nil {
		t.Fatal(err)
	}

	started := make(chan struct{})
	published := make(chan *Lease, 1)
	failed := make(chan error, 1)
	go func() {
		close(started)
		lease, err := Acquire(directory)
		if err != nil {
			failed <- err
			return
		}
		published <- lease
	}()
	<-started

	// The publisher cannot replace the lease until the owner check and removal below have completed under the same advisory lock.
	first.removeIfCurrentLocked()
	if err := lock.Release(); err != nil {
		t.Fatal(err)
	}
	var second *Lease
	select {
	case second = <-published:
	case err := <-failed:
		t.Fatal(err)
	}
	if current, err := readLease(second.path); err != nil || current != second.written {
		t.Fatalf("the lease holds %q (%v), want the second writer's %q", current, err, second.written)
	}

	first.Release()
	second.Release()
	if quiesceExists(filepath.Join(directory, LeaseName)) {
		t.Fatal("the lease outlived both writers")
	}
}

// an_oversized_lease_is_ignored_without_reading_it_unboundedly, quiesce.rs:570-576.
func TestQuiesceAnOversizedLeaseIsIgnoredWithoutReadingItUnboundedly(t *testing.T) {
	directory := t.TempDir()
	path := filepath.Join(directory, LeaseName)
	if err := os.WriteFile(path, []byte(strings.Repeat("x", maxLeaseBytes+1)), 0o600); err != nil {
		t.Fatal(err)
	}
	if current, err := readLease(path); err == nil {
		t.Fatalf("an oversized lease was read: %d bytes", len(current))
	}
}

// publish_does_not_overwrite_an_existing_staged_file, quiesce.rs:604-629.
func TestQuiescePublishDoesNotOverwriteAnExistingStagedFile(t *testing.T) {
	directory := t.TempDir()
	const serial = 9_999_999
	staged := filepath.Join(directory, stagedLeaseName(os.Getpid(), serial))
	if err := os.WriteFile(staged, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	files, err := openLeaseFiles(directory)
	if err != nil {
		t.Fatal(err)
	}
	lease := &Lease{
		userData: directory,
		path:     filepath.Join(directory, LeaseName),
		files:    files,
		owner:    fmt.Sprintf("%d %d", os.Getpid(), serial),
		serial:   serial,
	}
	defer lease.Release()
	if err := lease.Publish(); err == nil {
		t.Fatal("publishing over an existing staged file succeeded")
	}
	if data, err := os.ReadFile(staged); err != nil || string(data) != "keep" {
		t.Fatalf("the staged file holds %q (%v), want keep", data, err)
	}
	if quiesceExists(filepath.Join(directory, LeaseName)) {
		t.Fatal("a lease was published")
	}
}

// leases_in_one_process_publish_side_by_side, quiesce.rs:702-728.
func TestQuiesceLeasesInOneProcessPublishSideBySide(t *testing.T) {
	directory := t.TempDir()
	leases := make([]*Lease, 2)
	errs := make([]error, 2)
	var wg sync.WaitGroup
	for i := range leases {
		wg.Go(func() {
			lease, err := Acquire(directory)
			if err != nil {
				errs[i] = err
				return
			}
			for range 50 {
				if err := lease.Publish(); err != nil {
					errs[i] = err
					break
				}
			}
			leases[i] = lease
		})
	}
	wg.Wait()
	if err := errors.Join(errs...); err != nil {
		t.Fatal(err)
	}
	// Whichever wrote last owns the lease, and no staged file is left behind.
	current, err := os.ReadFile(filepath.Join(directory, LeaseName))
	if err != nil {
		t.Fatal(err)
	}
	if string(current) != leases[0].written && string(current) != leases[1].written {
		t.Fatalf("the lease %q is neither writer's", current)
	}
	if names := quiesceEntries(t, directory); len(names) != 2 {
		t.Fatalf("the directory holds %q, want the lease and its lock", names)
	}
	for _, lease := range leases {
		lease.Release()
	}
	if names := quiesceEntries(t, directory); len(names) != 1 || names[0] != LeaseLockName {
		t.Fatalf("the directory holds %q, want only the lock", names)
	}
}

// a_lease_a_host_raised_is_left_in_place, quiesce.rs:730-742.
func TestQuiesceALeaseAHostRaisedIsLeftInPlace(t *testing.T) {
	directory := t.TempDir()
	lease := quiesceAcquire(t, directory)
	expiry, ok := quiesceLeaseExpiry(t, directory)
	if !ok {
		t.Fatal("no lease")
	}
	// The macOS input method raises the lease for its own dictionary window with its own owner line (raise_dictionary_quiesce_lease).
	raised := fmt.Sprintf("%d\n4242 0\n", expiry)
	if err := os.WriteFile(filepath.Join(directory, LeaseName), []byte(raised), 0o600); err != nil {
		t.Fatal(err)
	}
	lease.Release()
	if data, err := os.ReadFile(filepath.Join(directory, LeaseName)); err != nil || string(data) != raised {
		t.Fatalf("the lease holds %q (%v), want the host's %q", data, err, raised)
	}
}

// the_windows_server_is_spoken_to_in_utf16, quiesce.rs:932-951. The edition suffixes come from shared/contracts/editions.json, where the Rust test takes them through Edition.
func TestQuiesceTheWindowsServerIsSpokenToInUTF16(t *testing.T) {
	var contract struct {
		Editions []struct {
			ID        string `json:"id"`
			Platforms struct {
				Windows *struct {
					NameSuffix string `json:"name_suffix"`
				} `json:"windows"`
			} `json:"platforms"`
		} `json:"editions"`
	}
	if err := sjson.Unmarshal(msime.EditionsJSON, &contract); err != nil {
		t.Fatal(err)
	}
	suffixes := map[string]string{}
	for _, edition := range contract.Editions {
		if edition.Platforms.Windows != nil {
			suffixes[edition.ID] = edition.Platforms.Windows.NameSuffix
		}
	}
	for id, want := range map[string]string{"full": `\\.\pipe\FanyImeAuxNamedPipe.full`, "wubi": `\\.\pipe\FanyImeAuxNamedPipe.wubi`} {
		suffix, ok := suffixes[id]
		if !ok {
			t.Fatalf("editions.json has no Windows identity for %s", id)
		}
		if got := PipeName(suffix); got != want {
			t.Errorf("PipeName(%q) = %q, want %q", suffix, got, want)
		}
	}
	if got := Message(VerbResume)[:4]; string(got) != "D\x00i\x00" {
		t.Errorf("Message(%q) starts %q", VerbResume, got)
	}
	if got := len(Message(VerbQuiesce)); got != 2*len(VerbQuiesce) {
		t.Errorf("Message(%q) is %d bytes", VerbQuiesce, got)
	}
	if !Answered([]byte("O\x00K\x00")) {
		t.Error("the Server's OK was not taken for an answer")
	}
	for _, reply := range []string{"", "O\x00", "OK", "O\x00K\x00\n\x00"} {
		if Answered([]byte(reply)) {
			t.Errorf("%q was taken for the Server's OK", reply)
		}
	}
}

// lease_files_include_a_lease_being_staged, quiesce.rs:953-964.
func TestQuiesceLeaseFilesIncludeALeaseBeingStaged(t *testing.T) {
	for name, want := range map[string]bool{
		LeaseName:                           true,
		".msime-dictionary-quiesce.4242":    true,
		".msime-dictionary-quiesce.4242-0":  true,
		".msime-dictionary-quiesce.lock":    true,
		".msime-dictionary-quiesced":        false,
		".msime-dictionary-access.lock":     false,
		"msime_user.db":                     false,
		stagedLeaseName(os.Getpid(), 7):     true,
		".msime-dictionary-quiesce.\xff":    false,
		".msime-dictionary-quiesce-staging": false,
	} {
		if got := IsLeaseFile(name); got != want {
			t.Errorf("IsLeaseFile(%q) = %v, want %v", name, got, want)
		}
	}
}

// quiesceCppLive is dictionary_quiesce_lease_live as written in platforms/common/DictionaryQuiesceLeaseFormat.h:21-31, transcribed on its own here so that LeaseLive is checked against the header rather than against itself.
func quiesceCppLive(contents []byte, nowMs int64) bool {
	var expiry int64
	digits := false
	for _, c := range contents {
		if c == '\n' {
			break
		}
		if c < '0' || c > '9' || expiry > (math.MaxInt64-9)/10 {
			return false
		}
		expiry = expiry*10 + int64(c-'0')
		digits = true
	}
	return digits && expiry > nowMs && expiry-nowMs <= 30_000
}

func TestQuiesceLeaseLiveIsTheHostsRule(t *testing.T) {
	const now = int64(1_763_251_200_000)
	cases := []struct {
		contents string
		live     bool
	}{
		// Rust and C++ writers: the expiry, then the owner.
		{fmt.Sprintf("%d\n4242 0\n", now+30_000), true},
		{fmt.Sprintf("%d\n4242 0\n", now+1), true},
		// The Linux setup script writes the expiry line alone (platforms/linux/scripts/msime-linux-setup:455-460).
		{fmt.Sprintf("%d\n", now+10_000), true},
		{fmt.Sprintf("%d", now+10_000), true},
		{fmt.Sprintf("%d\n", now), false},
		{fmt.Sprintf("%d\n", now-1), false},
		{fmt.Sprintf("%d\n", now+30_001), false},
		{"", false},
		{"\n", false},
		{"\n1763251210000", false},
		{" 1763251210000\n", false},
		{"1763251210000 \n", false},
		{"+1763251210000\n", false},
		{"-1\n", false},
		{"17632512100x0\n", false},
		{"9223372036854775807\n", false},
		{"99999999999999999999\n", false},
		{"0000001763251210000\n", true},
	}
	for _, c := range cases {
		if got := LeaseLive([]byte(c.contents), now); got != c.live {
			t.Errorf("LeaseLive(%q) = %v, want %v", c.contents, got, c.live)
		}
		if got := quiesceCppLive([]byte(c.contents), now); got != c.live {
			t.Errorf("the header's rule on %q = %v, want %v", c.contents, got, c.live)
		}
	}
	// Random contents near the rule's edges agree with the header's rule.
	random := rand.New(rand.NewPCG(11, 0))
	alphabet := []byte("0123456789\n x-")
	for range 20_000 {
		var contents []byte
		switch random.IntN(3) {
		case 0:
			contents = fmt.Appendf(nil, "%d\n%d %d\n", now+random.Int64N(70_000)-20_000, random.IntN(1<<22), random.IntN(8))
		case 1:
			contents = fmt.Appendf(nil, "%d", random.Uint64())
		default:
			contents = make([]byte, random.IntN(24))
			for i := range contents {
				contents[i] = alphabet[random.IntN(len(alphabet))]
			}
		}
		nowMs := now + random.Int64N(1000) - 500
		if LeaseLive(contents, nowMs) != quiesceCppLive(contents, nowMs) {
			t.Fatalf("LeaseLive and the header's rule disagree on %q at %d", contents, nowMs)
		}
	}
}

var quiesceRustLeaseFormat = regexp.MustCompile(`^([0-9]+)\n([0-9]+) ([0-9]+)\n$`)

// A Go lease has the bytes the Rust writer puts there (quiesce.rs:195-206: "<expiry>\n<pid> <serial>\n", expiry LeaseMaxMs ahead), and the hosts take it for live under the header's rule until the writer releases it.
func TestQuiesceGoLeasesAreLiveUnderTheHostsRule(t *testing.T) {
	directory := t.TempDir()
	before := time.Now().UnixMilli()
	lease := quiesceAcquire(t, directory)
	after := time.Now().UnixMilli()
	data, err := os.ReadFile(filepath.Join(directory, LeaseName))
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != lease.written {
		t.Fatalf("the lease holds %q, the writer recorded %q", data, lease.written)
	}
	match := quiesceRustLeaseFormat.FindSubmatch(data)
	if match == nil {
		t.Fatalf("the lease %q is not in the Rust writer's format", data)
	}
	expiry, _ := strconv.ParseInt(string(match[1]), 10, 64)
	if expiry < before+LeaseMaxMs || expiry > after+LeaseMaxMs {
		t.Fatalf("the expiry %d is not %d ms after the publish (%d..%d)", expiry, LeaseMaxMs, before, after)
	}
	if pid, _ := strconv.Atoi(string(match[2])); pid != os.Getpid() {
		t.Fatalf("the owner line names pid %d, want %d", pid, os.Getpid())
	}
	if string(match[3]) != strconv.FormatUint(lease.serial, 10) {
		t.Fatalf("the owner line names serial %s, want %d", match[3], lease.serial)
	}
	// The Linux and macOS hosts read at most 31 bytes; the expiry line fits.
	head := data[:min(len(data), liveReadBytes)]
	if !quiesceCppLive(head, after) || !quiesceCppLive(head, expiry-LeaseMaxMs) {
		t.Fatalf("the hosts would not take %q for live", data)
	}
	if quiesceCppLive(head, expiry) || quiesceCppLive(head, expiry-LeaseMaxMs-1) {
		t.Fatalf("the hosts would take %q for live outside its window", data)
	}
	if !Live(directory, time.Now()) {
		t.Fatal("Live does not see the writer's lease")
	}
	if Live(directory, time.UnixMilli(expiry)) {
		t.Fatal("Live sees the lease at its expiry")
	}
	lease.Release()
	if Live(directory, time.Now()) {
		t.Fatal("Live still sees the released lease")
	}
}

// What the Rust and C++ writers and the setup script put in the lease reads in Go as it does in the hosts, and a Go writer leaves each of them in place.
func TestQuiesceForeignLeasesAreReadAndLeftInPlace(t *testing.T) {
	now := time.Now().UnixMilli()
	for name, contents := range map[string]string{
		"rust":   fmt.Sprintf("%d\n%d 0\n", now+LeaseMaxMs, os.Getpid()+1),
		"host":   fmt.Sprintf("%d\n4242 0\n", now+LeaseMaxMs),
		"python": fmt.Sprintf("%d\n", now+LeaseMaxMs),
	} {
		t.Run(name, func(t *testing.T) {
			directory := t.TempDir()
			lease := quiesceAcquire(t, directory)
			path := filepath.Join(directory, LeaseName)
			if err := storage.ReplacePrivateFile(path, []byte(contents)); err != nil {
				t.Fatal(err)
			}
			if !Live(directory, time.UnixMilli(now)) {
				t.Fatalf("Live does not see %q", contents)
			}
			if current, err := readLease(path); err != nil || current != contents {
				t.Fatalf("readLease = %q, %v", current, err)
			}
			lease.Release()
			if data, err := os.ReadFile(path); err != nil || string(data) != contents {
				t.Fatalf("the lease holds %q (%v), want %q left in place", data, err, contents)
			}
		})
	}
}

func TestQuiesceLiveRefusesWhatTheHostsRefuse(t *testing.T) {
	now := time.Now()
	directory := t.TempDir()
	if Live(directory, now) {
		t.Fatal("no lease, yet Live")
	}
	if Live("relative/user", now) || Live("", now) {
		t.Fatal("a relative user directory is live")
	}
	path := filepath.Join(directory, LeaseName)
	for _, contents := range []string{
		fmt.Sprintf("%d\n", now.UnixMilli()+LeaseMaxMs+1),
		fmt.Sprintf("%d\n", now.UnixMilli()),
		"synthetic\n",
	} {
		if err := os.WriteFile(path, []byte(contents), 0o600); err != nil {
			t.Fatal(err)
		}
		if Live(directory, now) {
			t.Fatalf("%q is live", contents)
		}
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(path, 0o700); err != nil {
		t.Fatal(err)
	}
	if Live(directory, now) {
		t.Fatal("a directory in the lease's place is live")
	}
}

// Publish after Release fails instead of raising a lease nobody removes.
func TestQuiescePublishAfterReleaseFails(t *testing.T) {
	directory := t.TempDir()
	lease := quiesceAcquire(t, directory)
	lease.Release()
	lease.Release()
	if err := lease.Publish(); !errors.Is(err, errReleased) {
		t.Fatalf("Publish after Release = %v", err)
	}
	if _, err := os.Lstat(filepath.Join(directory, LeaseName)); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("the lease is back: %v", err)
	}
}
