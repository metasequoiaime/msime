//go:build lockpeer

package filelock_test

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"msime/core/base/filelock"
	"msime/core/base/storage"
)

// The cross-language tests run against the Rust lock peer, crates/client-base/examples/lock_peer.rs, which takes the same locks through msime-client-base. Build it and point MSIME_LOCK_PEER at it:
//
//	rbuild --pull target/debug/examples/lock_peer -- cargo build -p msime-client-base --example lock_peer
//	MSIME_LOCK_PEER=$PWD/target/debug/examples/lock_peer go test -tags lockpeer -race -run CrossLanguage ./core/base/filelock/...

const answerTimeout = 30 * time.Second

type lockPeer struct {
	t     *testing.T
	cmd   *exec.Cmd
	input io.WriteCloser
	lines chan string
}

func startLockPeer(t *testing.T) *lockPeer {
	t.Helper()
	binary := os.Getenv("MSIME_LOCK_PEER")
	if binary == "" {
		t.Fatal("MSIME_LOCK_PEER names no Rust lock peer; build it with `rbuild --pull target/debug/examples/lock_peer -- cargo build -p msime-client-base --example lock_peer` and set MSIME_LOCK_PEER to its absolute path (see the comment at the top of crosslang_test.go)")
	}
	cmd := exec.Command(binary)
	cmd.Stderr = os.Stderr
	input, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	output, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	peer := &lockPeer{t: t, cmd: cmd, input: input, lines: make(chan string, 16)}
	go func() {
		scanner := bufio.NewScanner(output)
		scanner.Buffer(make([]byte, 0, 64*1024), 1<<20)
		for scanner.Scan() {
			peer.lines <- scanner.Text()
		}
		close(peer.lines)
	}()
	t.Cleanup(peer.stop)
	if ready := peer.answer(t); !strings.HasPrefix(ready, "ready ") {
		t.Fatalf("the peer started with %q", ready)
	}
	return peer
}

func (p *lockPeer) stop() {
	fmt.Fprintln(p.input, "quit")
	p.input.Close()
	done := make(chan error, 1)
	go func() { done <- p.cmd.Wait() }()
	select {
	case err := <-done:
		if err != nil {
			p.t.Errorf("the peer exited with %v", err)
		}
	case <-time.After(answerTimeout):
		p.cmd.Process.Kill()
		<-done
		p.t.Error("the peer did not exit on quit")
	}
}

func (p *lockPeer) send(t *testing.T, command string) {
	t.Helper()
	if _, err := fmt.Fprintln(p.input, command); err != nil {
		t.Fatal(err)
	}
}

func (p *lockPeer) answer(t *testing.T) string {
	t.Helper()
	select {
	case line, ok := <-p.lines:
		if !ok {
			t.Fatal("the peer closed its output")
		}
		return line
	case <-time.After(answerTimeout):
		t.Fatal("the peer did not answer")
	}
	return ""
}

func (p *lockPeer) expect(t *testing.T, command, want string) {
	t.Helper()
	p.send(t, command)
	if got := p.answer(t); got != want {
		t.Fatalf("%s: the peer answered %q, want %q", command, got, want)
	}
}

// goOpeners open a lock file the way the Go core will, each paired with the Rust opener for the same call.
var goOpeners = []struct {
	rust string
	open func(t *testing.T, path string) *os.File
}{
	{"lock", func(t *testing.T, path string) *os.File { return must(t)(storage.OpenLockFile(path)) }},
	{"private", func(t *testing.T, path string) *os.File { return must(t)(storage.OpenPrivateLockFile(path)) }},
	{"at", func(t *testing.T, path string) *os.File {
		directory, err := storage.OpenPrivateDirectory(filepath.Dir(path))
		if err != nil {
			t.Fatal(err)
		}
		defer directory.Close()
		return must(t)(directory.OpenLockFile(filepath.Base(path)))
	}},
}

func must(t *testing.T) func(*os.File, error) *os.File {
	return func(file *os.File, err error) *os.File {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return file
	}
}

func TestCrossLanguageRustHoldsGoCannotAcquire(t *testing.T) {
	peer := startLockPeer(t)
	for _, opener := range goOpeners {
		t.Run(opener.rust, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "preferences.lock")
			peer.expect(t, "lock try-exclusive "+opener.rust+" "+path, "held")
			file := opener.open(t, path)
			defer file.Close()
			if locked, err := filelock.TryLockExclusive(file); err != nil || locked {
				t.Fatalf("Go took the exclusive lock Rust holds: %v, %v", locked, err)
			}
			if locked, err := filelock.TryLockExclusiveWithGrace(file); err != nil || locked {
				t.Fatalf("Go took the exclusive lock Rust holds after the grace: %v, %v", locked, err)
			}
			if locked, err := filelock.TryLockShared(file); err != nil || locked {
				t.Fatalf("Go took a shared lock while Rust holds the exclusive one: %v, %v", locked, err)
			}
			peer.expect(t, "release", "released")
			if locked, err := filelock.TryLockExclusive(file); err != nil || !locked {
				t.Fatalf("Go could not take the lock Rust released: %v, %v", locked, err)
			}
		})
	}
}

func TestCrossLanguageGoHoldsRustCannotAcquire(t *testing.T) {
	peer := startLockPeer(t)
	for _, opener := range goOpeners {
		t.Run(opener.rust, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "preferences.lock")
			held, err := filelock.Exclusive(opener.open(t, path))
			if err != nil {
				t.Fatal(err)
			}
			for _, mode := range []string{"try-exclusive", "try-exclusive-grace", "try-shared"} {
				peer.expect(t, "lock "+mode+" "+opener.rust+" "+path, "busy")
			}
			if err := held.Release(); err != nil {
				t.Fatal(err)
			}
			peer.expect(t, "lock try-exclusive "+opener.rust+" "+path, "held")
			peer.expect(t, "release", "released")
		})
	}
}

func TestCrossLanguageSharedLocks(t *testing.T) {
	peer := startLockPeer(t)
	path := filepath.Join(t.TempDir(), "preferences.lock")
	peer.expect(t, "lock try-shared lock "+path, "held")
	reader, err := filelock.TryShared(must(t)(storage.OpenLockFile(path)))
	if err != nil || reader == nil {
		t.Fatalf("Go could not share the lock Rust shares: %v", err)
	}
	writer := must(t)(storage.OpenLockFile(path))
	defer writer.Close()
	if locked, err := filelock.TryLockExclusive(writer); err != nil || locked {
		t.Fatalf("Go took the exclusive lock over Rust's shared lock: %v, %v", locked, err)
	}
	peer.expect(t, "release", "released")
	// Go's shared lock alone still keeps Rust's writer out, and admits Rust's reader.
	peer.expect(t, "lock try-exclusive lock "+path, "busy")
	peer.expect(t, "lock try-shared lock "+path, "held")
	peer.expect(t, "release", "released")
	if err := reader.Release(); err != nil {
		t.Fatal(err)
	}
	peer.expect(t, "lock try-exclusive lock "+path, "held")
	read := must(t)(storage.OpenExistingLockFileReadOnly(path))
	defer read.Close()
	if locked, err := filelock.TryLockShared(read); err != nil || locked {
		t.Fatalf("a read-only Go reader shared the lock Rust holds exclusively: %v, %v", locked, err)
	}
	peer.expect(t, "release", "released")
	if locked, err := filelock.TryLockShared(read); err != nil || !locked {
		t.Fatalf("a read-only Go reader could not share the free lock: %v, %v", locked, err)
	}
}

func TestCrossLanguageWaitingLocks(t *testing.T) {
	peer := startLockPeer(t)
	path := filepath.Join(t.TempDir(), "preferences.lock")
	held, err := filelock.Exclusive(must(t)(storage.OpenLockFile(path)))
	if err != nil {
		t.Fatal(err)
	}
	// Rust waits for the lock Go holds and gets it once Go lets go.
	peer.send(t, "lock exclusive lock "+path)
	select {
	case line := <-peer.lines:
		t.Fatalf("Rust answered %q while Go held the lock", line)
	case <-time.After(300 * time.Millisecond):
	}
	if err := held.Release(); err != nil {
		t.Fatal(err)
	}
	if got := peer.answer(t); got != "held" {
		t.Fatalf("Rust answered %q after Go released", got)
	}
	// And the other way round.
	acquired := make(chan *filelock.Scoped, 1)
	go func() {
		file, err := storage.OpenLockFile(path)
		if err == nil {
			var scoped *filelock.Scoped
			if scoped, err = filelock.Exclusive(file); err == nil {
				acquired <- scoped
				return
			}
		}
		t.Error(err)
		close(acquired)
	}()
	select {
	case <-acquired:
		t.Fatal("Go took the lock while Rust held it")
	case <-time.After(300 * time.Millisecond):
	}
	peer.expect(t, "release", "released")
	select {
	case scoped, ok := <-acquired:
		if !ok {
			t.FailNow()
		}
		scoped.Release()
	case <-time.After(answerTimeout):
		t.Fatal("Go did not get the lock Rust released")
	}
}

func TestCrossLanguageLockFilesAreCreatedAlike(t *testing.T) {
	if runtime.GOOS == "windows" {
		// Windows has no mode bits; the locks themselves are checked by the other cross-language tests.
		return
	}
	peer := startLockPeer(t)
	for _, opener := range goOpeners[1:] {
		directory := t.TempDir()
		rustMade := filepath.Join(directory, "rust.lock")
		goMade := filepath.Join(directory, "go.lock")
		peer.expect(t, "lock try-exclusive "+opener.rust+" "+rustMade, "held")
		opener.open(t, goMade).Close()
		for _, path := range []string{rustMade, goMade} {
			info, err := os.Stat(path)
			if err != nil {
				t.Fatal(err)
			}
			if info.Mode().Perm() != 0o600 {
				t.Errorf("%s (%s) has mode %v, want 0600", path, opener.rust, info.Mode().Perm())
			}
		}
		peer.expect(t, "release", "released")
	}
}

type document struct {
	revision uint64
	counters map[string]uint64
	raw      map[string]any
}

// readDocument reads the document without the lock, as a settings page reads before it saves.
func readDocument(directory string) (document, error) {
	file, err := storage.OpenPrivateFileIn(filepath.Join(directory, "preferences.json"))
	if errors.Is(err, fs.ErrNotExist) {
		return document{raw: map[string]any{"format_version": json.Number("1"), "revision": json.Number("0"), "preferences": map[string]any{}}, counters: map[string]uint64{}}, nil
	}
	if err != nil {
		return document{}, err
	}
	defer file.Close()
	contents, err := io.ReadAll(io.LimitReader(file, 1<<20))
	if err != nil {
		return document{}, err
	}
	decoder := json.NewDecoder(bytes.NewReader(contents))
	decoder.UseNumber()
	doc := document{counters: map[string]uint64{}}
	if err := decoder.Decode(&doc.raw); err != nil {
		return document{}, fmt.Errorf("preferences.json %q: %w", contents, err)
	}
	if version, _ := doc.raw["format_version"].(json.Number); version != "1" {
		return document{}, fmt.Errorf("format_version %v", doc.raw["format_version"])
	}
	number, _ := doc.raw["revision"].(json.Number)
	if doc.revision, err = strconv.ParseUint(string(number), 10, 64); err != nil {
		return document{}, fmt.Errorf("revision %v: %w", doc.raw["revision"], err)
	}
	preferences, _ := doc.raw["preferences"].(map[string]any)
	counters, _ := preferences["counters"].(map[string]any)
	for writer, value := range counters {
		number, _ := value.(json.Number)
		if doc.counters[writer], err = strconv.ParseUint(string(number), 10, 64); err != nil {
			return document{}, fmt.Errorf("counter %s: %w", writer, err)
		}
	}
	return doc, nil
}

// casCommit is the Go writer's compare-and-swap, the same steps the Rust peer takes: read the revision, take preferences.lock, read again, and write revision + 1 only if nobody committed in between.
func casCommit(directory, writer string) (revision uint64, conflicts int, err error) {
	for {
		before, err := readDocument(directory)
		if err != nil {
			return 0, conflicts, err
		}
		file, err := storage.OpenLockFile(filepath.Join(directory, "preferences.lock"))
		if err != nil {
			return 0, conflicts, err
		}
		held, err := filelock.Exclusive(file)
		if err != nil {
			return 0, conflicts, err
		}
		current, err := readDocument(directory)
		if err == nil && current.revision != before.revision {
			held.Release()
			conflicts++
			continue
		}
		if err == nil {
			revision = current.revision + 1
			current.raw["revision"] = revision
			preferences, _ := current.raw["preferences"].(map[string]any)
			if preferences == nil {
				preferences = map[string]any{}
				current.raw["preferences"] = preferences
			}
			counters, _ := preferences["counters"].(map[string]any)
			if counters == nil {
				counters = map[string]any{}
				preferences["counters"] = counters
			}
			counters[writer] = current.counters[writer] + 1
			var contents []byte
			if contents, err = json.MarshalIndent(current.raw, "", "  "); err == nil {
				err = storage.ReplacePrivateFile(filepath.Join(directory, "preferences.json"), contents)
			}
		}
		if releaseErr := held.Release(); err == nil {
			err = releaseErr
		}
		return revision, conflicts, err
	}
}

func TestCrossLanguageCASWritersNeverLoseAnUpdate(t *testing.T) {
	const rounds = 1000
	peer := startLockPeer(t)
	directory := t.TempDir()
	// Private directories are 0700. That matters to the readers below, which read without the lock: a reader that opens preferences.json just before a writer renames a new one over it holds an inode whose link count is 0 by the time it checks, and both the Rust and the Go storage accept a file with a link count other than 1 only in a directory no one but its owner can write. t.TempDir follows the umask and may be group-writable.
	if err := os.Chmod(directory, 0o700); err != nil {
		t.Fatal(err)
	}

	// An observer reads without the lock the whole time: every read must be a complete document and the revision must never go back.
	stop := make(chan struct{})
	var observed struct {
		sync.Mutex
		reads, regressions int
		failures           []error
	}
	var observer sync.WaitGroup
	observer.Go(func() {
		var last uint64
		for {
			select {
			case <-stop:
				return
			default:
			}
			doc, err := readDocument(directory)
			observed.Lock()
			observed.reads++
			if err != nil {
				observed.failures = append(observed.failures, err)
			} else if doc.revision < last {
				observed.regressions++
			} else {
				last = doc.revision
			}
			observed.Unlock()
		}
	})

	started := time.Now()
	peer.send(t, fmt.Sprintf("cas %s rust %d", directory, rounds))
	var goRevisions []uint64
	goConflicts := 0
	for range rounds {
		revision, conflicts, err := casCommit(directory, "go")
		goConflicts += conflicts
		if err != nil {
			close(stop)
			observer.Wait()
			t.Fatalf("Go commit %d: %v", len(goRevisions)+1, err)
		}
		goRevisions = append(goRevisions, revision)
	}
	answer := peer.answer(t)
	elapsed := time.Since(started)
	close(stop)
	observer.Wait()

	fields := strings.Fields(answer)
	if len(fields) != 3 || fields[0] != "done" {
		t.Fatalf("the Rust writer answered %q", answer)
	}
	rustConflicts, err := strconv.Atoi(fields[1])
	if err != nil {
		t.Fatal(err)
	}
	var rustRevisions []uint64
	for _, field := range strings.Split(fields[2], ",") {
		revision, err := strconv.ParseUint(field, 10, 64)
		if err != nil {
			t.Fatal(err)
		}
		rustRevisions = append(rustRevisions, revision)
	}

	for name, revisions := range map[string][]uint64{"go": goRevisions, "rust": rustRevisions} {
		if len(revisions) != rounds {
			t.Errorf("%s committed %d times, want %d", name, len(revisions), rounds)
		}
		for i := 1; i < len(revisions); i++ {
			if revisions[i] <= revisions[i-1] {
				t.Errorf("%s's revisions went from %d to %d", name, revisions[i-1], revisions[i])
			}
		}
	}
	// Every revision from 1 to 2000 was committed exactly once, by one of the two writers.
	owner := make(map[uint64]string, 2*rounds)
	for name, revisions := range map[string][]uint64{"go": goRevisions, "rust": rustRevisions} {
		for _, revision := range revisions {
			if previous, taken := owner[revision]; taken {
				t.Errorf("revision %d was committed by %s and %s", revision, previous, name)
			}
			owner[revision] = name
		}
	}
	switches := 0
	for revision := uint64(1); revision <= 2*rounds; revision++ {
		if owner[revision] == "" {
			t.Errorf("revision %d was never committed", revision)
		}
		if revision > 1 && owner[revision] != owner[revision-1] {
			switches++
		}
	}
	final, err := readDocument(directory)
	if err != nil {
		t.Fatal(err)
	}
	if final.revision != 2*rounds || final.counters["go"] != rounds || final.counters["rust"] != rounds {
		t.Errorf("the final document has revision %d and counters %v, want %d and %d each", final.revision, final.counters, 2*rounds, rounds)
	}
	names, err := os.ReadDir(directory)
	if err != nil {
		t.Fatal(err)
	}
	var left []string
	for _, entry := range names {
		left = append(left, entry.Name())
	}
	if !slices.Equal(left, []string{"preferences.json", "preferences.lock"}) {
		t.Errorf("the directory holds %v", left)
	}
	observed.Lock()
	defer observed.Unlock()
	if len(observed.failures) > 0 || observed.regressions > 0 {
		t.Errorf("the observer saw %d failed reads (first: %v) and %d revisions going back in %d reads", len(observed.failures), firstError(observed.failures), observed.regressions, observed.reads)
	}
	// A run in which one writer finished before the other started would not have tested the lock: the second writer would read a settled revision and never conflict. A conflict proves the writers overlapped, because a write raced a revision the other side had just committed and the revision check refused it. How often they take turns is the scheduler's business (flock gives waiters no fairness, and under -race one side can win every round while the other conflicts on each), so the number of switches is only logged.
	if goConflicts+rustConflicts == 0 {
		t.Errorf("the writers did not overlap: they changed hands %d times in %d revisions with conflicts go %d, rust %d", switches, 2*rounds, goConflicts, rustConflicts)
	}
	t.Logf("%d revisions in %v; writers changed hands %d times; conflicts go %d, rust %d; observer read %d times", 2*rounds, elapsed.Round(time.Millisecond), switches, goConflicts, rustConflicts, observed.reads)
}

func firstError(errs []error) error {
	if len(errs) == 0 {
		return nil
	}
	return errs[0]
}
