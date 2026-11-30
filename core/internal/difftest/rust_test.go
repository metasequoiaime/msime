//go:build bridge

package difftest

// The replays against real backends, behind the bridge build tag as the settings app's tests against the Rust bridge are. They replay every session recorded on the platform they run on (corpus). They need msime-host-bridge built with the dispatch-test feature; from the repository root:
//
//	rbuild --pull target/debug/msime-host-bridge -- cargo build -p msime-host-bridge --features dispatch-test
//	MSIME_HOST_BRIDGE=$PWD/target/debug/msime-host-bridge GOTOOLCHAIN=go1.27.4 CGO_ENABLED=0 go test -tags bridge -race ./core/internal/difftest/... -run TestRustVs
//
// With the tag and without MSIME_HOST_BRIDGE they fail rather than skip, so a run that asked for them cannot pass without running them.

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"
)

// rustBridge returns the msime-host-bridge MSIME_HOST_BRIDGE names.
func rustBridge(t *testing.T) Backend {
	t.Helper()
	p := os.Getenv("MSIME_HOST_BRIDGE")
	if p == "" {
		t.Fatal("MSIME_HOST_BRIDGE is not set: build the bridge with rbuild --pull target/debug/msime-host-bridge -- cargo build -p msime-host-bridge --features dispatch-test and set MSIME_HOST_BRIDGE=$PWD/target/debug/msime-host-bridge from the repository root")
	}
	if !filepath.IsAbs(p) {
		t.Fatalf("MSIME_HOST_BRIDGE must be absolute, got %q", p)
	}
	return Backend{Path: p}
}

func repoRoot(t *testing.T) string {
	t.Helper()
	repo, err := RepoRoot(".")
	if err != nil {
		t.Fatal(err)
	}
	return repo
}

// corpus is every session recorded on this platform: those of testdata/difftest/recorded that name it and testdata/difftest/p2/<runtime.GOOS>. The Rust core answers differently per platform (dispatch.describe, load_preferences, the desktop and platform methods), so a session recorded on another one is not replayed here.
func corpus(t *testing.T) []*Session {
	t.Helper()
	sessions, err := LoadCorpus(repoRoot(t), runtime.GOOS)
	if err != nil {
		t.Fatal(err)
	}
	if len(sessions) == 0 {
		t.Fatalf("no session was recorded on %s: run go run ./core/internal/difftest/record or go run ./core/internal/difftest/p2corpus -goos %s there", runtime.GOOS, runtime.GOOS)
	}
	return sessions
}

// replayLimit bounds the sessions replayed at once; each runs two backends.
var replayLimit = make(chan struct{}, 4)

// replayAll replays every session of the corpus on a and b and fails on any difference, and on any step A answers otherwise than the recording did.
func replayAll(t *testing.T, a, b Backend) {
	repo := repoRoot(t)
	sessions := corpus(t)
	var mu sync.Mutex
	steps, files, asRecorded := 0, 0, 0
	t.Cleanup(func() {
		mu.Lock()
		defer mu.Unlock()
		t.Logf("%d sessions, %d steps (%d answered on A as recorded), %d files and directories compared", len(sessions), steps, asRecorded, files)
	})
	for _, s := range sessions {
		t.Run(s.Name, func(t *testing.T) {
			t.Parallel()
			replayLimit <- struct{}{}
			defer func() { <-replayLimit }()
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
			defer cancel()
			res, err := Replay(ctx, s, Options{A: a, B: b, Repo: repo})
			if err != nil {
				t.Fatal(err)
			}
			for _, d := range res.Diffs {
				t.Error(d)
			}
			for _, n := range res.Notes {
				t.Log(n)
			}
			// A answers what the recording's backend answered, from the same seeds and deltas, unless the fixture misses something the test gave the core (a file it wrote that the recorder did not see) or a rule of normalize.go lets timing through; either way the steps would not be compared as recorded.
			if len(res.NotAsRecorded) > 0 {
				t.Errorf("steps answered on A otherwise than recorded: %v", res.NotAsRecorded)
			}
			mu.Lock()
			steps += res.Steps
			files += res.Files
			asRecorded += res.AsRecorded
			mu.Unlock()
		})
	}
}

// TestRustVsRust replays the whole corpus with crates/host-bridge on both sides. Two correct runs of the same core must come out the same once normalised, so every difference here is a rule of normalize.go, tree.go or the replay that lets timing or a path through.
func TestRustVsRust(t *testing.T) {
	rust := rustBridge(t)
	replayAll(t, rust, rust)
}

// TestRustVsRustReportsAnInjectedByteChange changes one byte of a file one backend wrote and expects the replay to report that file: in a file compared byte for byte (preferences.json), in a JSON file compared as values (the byte changed inside a value, so it still parses) and in a file that is not JSON.
func TestRustVsRustReportsAnInjectedByteChange(t *testing.T) {
	rust := rustBridge(t)
	repo := repoRoot(t)
	sessions := corpus(t)
	cases := []struct {
		name string
		pick func(rel, path string) bool
		flip func(t *testing.T, path string)
		want string
	}{
		{"byte-compared", func(rel, _ string) bool { return filepath.Base(rel) == "preferences.json" }, flipByte, "bytes differ"},
		{"value-compared", func(rel, path string) bool {
			if !strings.HasSuffix(rel, ".json") || byteSensitive(rel) {
				return false
			}
			// A document without a string or number member value, such as a credentials file whose profiles were all cleared, has nothing flipValue can change.
			data, err := os.ReadFile(path)
			return err == nil && valueToFlip(data) >= 0
		}, flipValue, "JSON values differ"},
		{"not-json", func(rel, _ string) bool {
			return !strings.HasSuffix(rel, ".json") && !strings.HasSuffix(rel, ".lock")
		}, flipByte, "bytes differ"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var target *Session
			// The first session whose clean replay leaves such a file on both sides with no difference.
			for _, s := range sessions {
				var found string
				res, err := Replay(context.Background(), s, Options{A: rust, B: rust, Repo: repo, Mutate: func(roots map[string]string) {
					found = firstFile(roots, c.pick)
				}})
				if err != nil {
					t.Fatal(err)
				}
				if found != "" && len(res.Diffs) == 0 {
					target = s
					break
				}
			}
			if target == nil {
				t.Fatal("no session of the corpus writes such a file")
			}
			var changed string
			res, err := Replay(context.Background(), target, Options{A: rust, B: rust, Repo: repo, Mutate: func(roots map[string]string) {
				changed = firstFile(roots, c.pick)
				if changed != "" {
					c.flip(t, changed)
				}
			}})
			if err != nil {
				t.Fatal(err)
			}
			if changed == "" {
				t.Fatalf("%s: the file to change is gone on the second replay", target.Name)
			}
			base := filepath.Base(changed)
			reported := false
			for _, d := range res.Diffs {
				if d.Where == "tree" && strings.Contains(d.Detail, base) && strings.Contains(d.Detail, c.want) {
					reported = true
				}
				t.Log(d)
			}
			if !reported {
				t.Errorf("%s: a changed byte in %s was not reported; diffs %v", target.Name, changed, res.Diffs)
			}
		})
	}
}

// firstFile returns the first regular file below any of roots, in path order, that pick accepts by its slash-separated path relative to its root and its absolute path.
func firstFile(roots map[string]string, pick func(rel, path string) bool) string {
	var all []string
	for _, root := range roots {
		_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			rel, _ := filepath.Rel(root, p)
			if info, err := d.Info(); err == nil && info.Mode().IsRegular() && info.Size() > 0 && pick(filepath.ToSlash(rel), p) {
				all = append(all, p)
			}
			return nil
		})
	}
	sort.Strings(all)
	if len(all) == 0 {
		return ""
	}
	return all[0]
}

// flipByte changes one byte in the middle of the file to a different printable byte.
func flipByte(t *testing.T, path string) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil || len(data) == 0 {
		t.Fatalf("read %s: %v (%d bytes)", path, err, len(data))
	}
	i := len(data) / 2
	for i < len(data) && (data[i] == ' ' || data[i] == '\n' || data[i] == '\t' || data[i] == '\r') {
		i++
	}
	if i == len(data) {
		i = 0
	}
	if data[i] == 'x' {
		data[i] = 'y'
	} else {
		data[i] = 'x'
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
}

// flipValue changes one character of the first string or number member value in a JSON file so that the file still parses: a letter or digit of a string becomes another, a non-zero digit of a number becomes another non-zero digit.
func flipValue(t *testing.T, path string) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	j := valueToFlip(data)
	if j < 0 {
		t.Fatalf("%s has no string or number member value to change", path)
	}
	switch {
	case data[j] >= '1' && data[j] <= '8':
		data[j]++
	case data[j] == '9':
		data[j] = '1'
	case data[j] == 'x':
		data[j] = 'y'
	default:
		data[j] = 'x'
	}
	if _, err := decodeJSON(data); err != nil {
		t.Fatalf("%s no longer parses after the change: %v", path, err)
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
}

// valueToFlip is the index of the character flipValue changes: the first letter or digit opening a string member value, or the first non-zero digit opening a number member value; -1 when there is none.
func valueToFlip(data []byte) int {
	isAlnum := func(c byte) bool { return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' }
	for i := 0; i < len(data); i++ {
		if data[i] != ':' {
			continue
		}
		j := i + 1
		for j < len(data) && (data[j] == ' ' || data[j] == '\n') {
			j++
		}
		switch {
		case j+1 < len(data) && data[j] == '"' && isAlnum(data[j+1]):
			return j + 1
		case j < len(data) && data[j] >= '1' && data[j] <= '9':
			return j
		}
	}
	return -1
}

// buildCoreBridge builds cmd/msime-core-bridge into a temporary directory and returns it as a backend in front of rust.
func buildCoreBridge(t *testing.T, rust Backend) Backend {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "msime-core-bridge")
	cmd := exec.Command("go", "build", "-o", bin, "msime/cmd/msime-core-bridge")
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	if err := cmd.Run(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out.Bytes())
	}
	return Backend{Path: bin, Env: []string{"MSIME_CORE_BRIDGE_RUST=" + rust.Path}}
}

// TestRustVsCoreBridge replays the corpus with crates/host-bridge on one side and cmd/msime-core-bridge in front of it on the other: in this phase core/router forwards every method, so any difference is the bridge or the router.
func TestRustVsCoreBridge(t *testing.T) {
	rust := rustBridge(t)
	replayAll(t, rust, buildCoreBridge(t, rust))
}

// TestCoreBridgeShowsAPollFromTheStartWhatTheRustBridgeShows runs a job to its end before the first events.poll and then polls from the start, on crates/host-bridge and on cmd/msime-core-bridge in front of it: a raw protocol client must get the same events from both, the ones emitted before its first poll included.
func TestCoreBridgeShowsAPollFromTheStartWhatTheRustBridgeShows(t *testing.T) {
	rust := rustBridge(t)
	core := buildCoreBridge(t, rust)
	firstPoll := func(t *testing.T, b Backend) []string {
		dir := t.TempDir()
		for _, sub := range []string{"home", "sys"} {
			if err := os.Mkdir(filepath.Join(dir, sub), 0o700); err != nil {
				t.Fatal(err)
			}
		}
		env := IsolatedEnv(os.Environ(), append([]string{"HOME=" + filepath.Join(dir, "home"), "TMPDIR=" + filepath.Join(dir, "sys")}, b.Env...)...)
		p, err := startProc(b, env, dir)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = p.Close() })
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		call := func(method string, params any) map[string]any {
			raw, err := p.Call(ctx, method, Encode(params))
			if err != nil {
				t.Fatalf("%s: %v", method, err)
			}
			var env map[string]any
			if err := json.Unmarshal(raw, &env); err != nil {
				t.Fatalf("%s = %s: %v", method, raw, err)
			}
			return env
		}
		started := call("job.start", map[string]any{"method": "debug.progress", "params": map[string]any{"steps": 3, "delay_ms": 0, "delta": true}})
		value, _ := started["value"].(map[string]any)
		job, ok := value["job"]
		if started["ok"] != true || !ok {
			t.Fatalf("job.start = %v", started)
		}
		for {
			res := call("job.result", map[string]any{"job": job})
			if res["ok"] == true {
				break
			}
			if res["error"] != "dispatch_job_pending" {
				t.Fatalf("job.result = %v", res)
			}
			time.Sleep(10 * time.Millisecond)
		}
		poll := call("events.poll", map[string]any{"after": 0, "max": 256, "wait_ms": 0})
		value, _ = poll["value"].(map[string]any)
		events, _ := value["events"].([]any)
		if poll["ok"] != true || value["dropped"] != false {
			t.Fatalf("events.poll = %v", poll)
		}
		var types []string
		for _, ev := range events {
			e, _ := ev.(map[string]any)
			types = append(types, fmt.Sprintf("%v %s", e["type"], Encode(e["data"])))
		}
		return types
	}
	want := firstPoll(t, rust)
	if len(want) == 0 {
		t.Fatal("crates/host-bridge showed a poll from the start no events")
	}
	if got := firstPoll(t, core); !reflect.DeepEqual(got, want) {
		t.Fatalf("msime-core-bridge: %v, crates/host-bridge: %v", got, want)
	}
}
