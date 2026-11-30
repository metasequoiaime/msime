//go:build bridge

package quiesce

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"msime/core/base/sjson"
	"msime/core/base/storage"
	"msime/core/internal/difftest"
)

// TestQuiesceRustReadsGoLease runs the real Rust Linux data directory move (linux.data_directory_move of crates/settings-host/src/linux_data_directory.rs, built in msime-host-bridge with the dispatch-test feature; MSIME_HOST_BRIDGE names it) over a user directory that holds a live Go lease, a lease staged the way the Go writer stages it and the lease lock Go created. It shows that Rust recognizes every one of them as a lease file (is_lease_file, quiesce.rs:297-302, used at crates/client-services/src/linux_data_directory.rs:526) and leaves them out of the copy, that Rust's own lease in the same directory takes the lock Go created and goes again, and that Go's release afterwards removes nothing it did not write (quiesce.rs:258-270). Run it in Docker:
//
//	rbuild sh scripts/go-core-linux-docker.sh --oracle host-bridge -- go test -tags bridge -race -run '^TestQuiesceRustReadsGoLease$' ./core/dictionary/quiesce/

const quiesceBridgeTimeout = 60 * time.Second

type quiesceBridge struct {
	cmd    *exec.Cmd
	input  io.WriteCloser
	lines  chan []byte
	stderr *quiesceLockedBuffer
	next   uint64
}

type quiesceLockedBuffer struct {
	mu     sync.Mutex
	buffer bytes.Buffer
}

func (b *quiesceLockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buffer.Write(p)
}

func (b *quiesceLockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buffer.String()
}

func quiesceStartBridge(t *testing.T, env []string) *quiesceBridge {
	t.Helper()
	binary := os.Getenv("MSIME_HOST_BRIDGE")
	if binary == "" {
		t.Fatal("MSIME_HOST_BRIDGE names no msime-host-bridge; run this test through scripts/go-core-linux-docker.sh --oracle host-bridge (see the comment on TestQuiesceRustReadsGoLease)")
	}
	cmd := exec.Command(binary)
	cmd.Env = env
	stderr := &quiesceLockedBuffer{}
	cmd.Stderr = stderr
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
	bridge := &quiesceBridge{cmd: cmd, input: input, lines: make(chan []byte, 16), stderr: stderr}
	go func() {
		scanner := bufio.NewScanner(output)
		scanner.Buffer(make([]byte, 64<<10), 16<<20)
		for scanner.Scan() {
			bridge.lines <- append([]byte(nil), scanner.Bytes()...)
		}
		close(bridge.lines)
	}()
	t.Cleanup(func() {
		input.Close()
		done := make(chan error, 1)
		go func() { done <- cmd.Wait() }()
		select {
		case <-done:
		case <-time.After(quiesceBridgeTimeout):
			cmd.Process.Kill()
			<-done
			t.Error("msime-host-bridge did not exit at end of input")
		}
		if t.Failed() {
			t.Logf("msime-host-bridge stderr:\n%s", stderr.String())
		}
	})
	return bridge
}

// call sends one request and waits for its envelope; requests go one at a time.
func (b *quiesceBridge) call(t *testing.T, method string, params any) map[string]any {
	t.Helper()
	b.next++
	request, err := sjson.Marshal(struct {
		ID     uint64 `json:"id"`
		Method string `json:"method"`
		Params any    `json:"params"`
	}{b.next, method, params})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := b.input.Write(append(request, '\n')); err != nil {
		t.Fatalf("%s: %v\n%s", method, err, b.stderr.String())
	}
	deadline := time.After(quiesceBridgeTimeout)
	for {
		select {
		case line, ok := <-b.lines:
			if !ok {
				t.Fatalf("%s: msime-host-bridge closed its output\n%s", method, b.stderr.String())
			}
			var answer struct {
				ID       uint64         `json:"id"`
				Envelope map[string]any `json:"envelope"`
			}
			if err := sjson.Unmarshal(line, &answer); err != nil {
				t.Fatalf("%s: answer %q: %v", method, line, err)
			}
			if answer.ID == b.next {
				return answer.Envelope
			}
		case <-deadline:
			t.Fatalf("%s: no answer\n%s", method, b.stderr.String())
		}
	}
}

// runJob starts method as a job and polls job.result until it is no longer pending.
func (b *quiesceBridge) runJob(t *testing.T, method string, params any) map[string]any {
	t.Helper()
	started := b.call(t, "job.start", map[string]any{"method": method, "params": params})
	if started["ok"] != true {
		t.Fatalf("job.start %s: %v", method, started)
	}
	job := started["value"].(map[string]any)["job"]
	deadline := time.Now().Add(quiesceBridgeTimeout)
	for {
		result := b.call(t, "job.result", map[string]any{"job": job})
		if result["error"] != "dispatch_job_pending" {
			return result
		}
		if time.Now().After(deadline) {
			t.Fatalf("%s is still pending", method)
		}
		time.Sleep(RetryInterval)
	}
}

func quiesceWrite(t *testing.T, path string, contents []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, contents, 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestQuiesceRustReadsGoLease(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Fatalf("linux.data_directory_move is a Linux method; run this test on Linux (scripts/go-core-linux-docker.sh), not on %s", runtime.GOOS)
	}
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	// The layout of the Rust tests (linux_data_directory.rs:753-779), with the state in a custom directory the input method did not make, so the move copies it and keeps the source (linux_data_directory.rs:422-425): the source's user directory is still there for Go's release afterwards.
	home := filepath.Join(base, "home")
	config := filepath.Join(base, "config")
	defaultRoot := filepath.Join(config, "msime-client")
	source := filepath.Join(base, "custom-source")
	user := filepath.Join(source, "user")
	target := filepath.Join(base, "chosen-empty")
	emptyPath := filepath.Join(base, "no-programs")
	for _, directory := range []string{home, defaultRoot, user, target, emptyPath, filepath.Join(base, "tmp")} {
		if err := os.MkdirAll(directory, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	quiesceWrite(t, filepath.Join(source, "preferences.json"), []byte("synthetic-preferences"))
	quiesceWrite(t, filepath.Join(user, "msime_user.db"), []byte("synthetic-dictionary"))
	locator := filepath.Join(defaultRoot, "runtime-options.json")
	document, err := sjson.MarshalPretty(struct {
		Resources            string `json:"resources"`
		UserData             string `json:"user_data"`
		Cache                string `json:"cache"`
		PreferencesDirectory string `json:"preferences_directory"`
	}{filepath.Join(base, "resources"), user, filepath.Join(source, "cache"), source})
	if err != nil {
		t.Fatal(err)
	}
	quiesceWrite(t, locator, document)

	// The Go writer's lease, a lease it is still staging (named as publishLocked names it) and the lock it created.
	lease, err := Acquire(user)
	if err != nil {
		t.Fatal(err)
	}
	defer lease.Release()
	goStaged := stagedLeaseName(os.Getpid(), lease.serial+1_000_000)
	quiesceWrite(t, filepath.Join(user, goStaged), []byte(lease.written))
	goLease := lease.written
	for _, name := range []string{LeaseName, goStaged, LeaseLockName} {
		if !quiesceExists(filepath.Join(user, name)) || !IsLeaseFile(name) {
			t.Fatalf("the user directory does not hold the Go lease file %s", name)
		}
	}
	if !Live(user, time.Now()) {
		t.Fatal("the Go lease is not live before the move")
	}

	// PATH names an empty directory, so the restart after the move finds neither gdbus nor ibus and nothing outside the test is touched; the move reports inputMethodRestarted false.
	env := difftest.IsolatedEnv(os.Environ(),
		"HOME="+home,
		"XDG_CONFIG_HOME="+config,
		"TMPDIR="+filepath.Join(base, "tmp"),
		"MSIME_CLIENT_HOST_OPTIONS="+locator,
		"PATH="+emptyPath,
	)
	bridge := quiesceStartBridge(t, env)
	finished := bridge.runJob(t, "linux.data_directory_move", map[string]any{"target": target})
	// job.result carries the method's own envelope as its value.
	moved, _ := finished["value"].(map[string]any)
	if finished["ok"] != true || moved["ok"] != true {
		t.Fatalf("linux.data_directory_move: %v", finished)
	}
	value := moved["value"].(map[string]any)
	if path, _ := value["path"].(string); path != target {
		t.Fatalf("linux.data_directory_move answered the path %#v, want %q", value["path"], target)
	}
	if retained, _ := value["retainedOldData"].(bool); !retained {
		t.Fatalf("linux.data_directory_move answered retainedOldData %#v, want true for a custom source the input method did not make", value["retainedOldData"])
	}

	// The copy carries the state and none of the lease files.
	if data, err := os.ReadFile(filepath.Join(target, "user", "msime_user.db")); err != nil || string(data) != "synthetic-dictionary" {
		t.Fatalf("the user directory was not copied: %q (%v)", data, err)
	}
	var copied []string
	if err := filepath.WalkDir(target, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if IsLeaseFile(entry.Name()) {
			copied = append(copied, strings.TrimPrefix(path, target))
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if len(copied) != 0 {
		t.Fatalf("the Rust move copied lease files: %q", copied)
	}

	// Rust's own lease replaced Go's under the shared lock and went again (Lease::acquire at linux_data_directory.rs:618, dropped with HostsHeldOff, :588-593); Go's staging file and the lock stay in the source, which Rust never cleans.
	if quiesceExists(filepath.Join(user, LeaseName)) {
		t.Fatal("a lease is still up in the source after the move")
	}
	for _, name := range []string{goStaged, LeaseLockName} {
		if !quiesceExists(filepath.Join(user, name)) {
			t.Fatalf("the move removed %s from the source", name)
		}
	}

	// A lease another writer raises now, even with the expiry Go wrote, is not Go's to remove.
	expiry, _, _ := strings.Cut(goLease, "\n")
	foreign := fmt.Sprintf("%s\n4242 0\n", expiry)
	if err := storage.ReplacePrivateFile(filepath.Join(user, LeaseName), []byte(foreign)); err != nil {
		t.Fatal(err)
	}
	lease.Release()
	if data, err := os.ReadFile(filepath.Join(user, LeaseName)); err != nil || string(data) != foreign {
		t.Fatalf("Go's release removed or changed a lease it did not write: %q (%v)", data, err)
	}
	if data, err := os.ReadFile(filepath.Join(user, goStaged)); err != nil || string(data) != goLease {
		t.Fatalf("Go's release touched the staged file: %q (%v)", data, err)
	}
}
