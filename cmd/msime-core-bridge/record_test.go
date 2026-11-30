package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"
)

// envFakeChild makes the test binary act as the child msime-host-bridge (fakeChild) instead of running the tests.
const envFakeChild = "MSIME_CORE_BRIDGE_FAKE_CHILD"

func TestMain(m *testing.M) {
	if os.Getenv(envFakeChild) != "" {
		fakeChild()
		os.Exit(0)
	}
	os.Exit(m.Run())
}

// fakeChild speaks the host-bridge protocol: write {path,text} writes a file, read {path} answers its contents, any other method answers its own name; events.poll waits briefly and reports nothing. At end of input it answers what it has, as the Rust bridge does.
func fakeChild() {
	var mu sync.Mutex
	out := bufio.NewWriter(os.Stdout)
	var wg sync.WaitGroup
	sc := bufio.NewScanner(os.Stdin)
	for sc.Scan() {
		var req struct {
			ID     json.RawMessage `json:"id"`
			Method string          `json:"method"`
			Params json.RawMessage `json:"params"`
		}
		if json.Unmarshal(sc.Bytes(), &req) != nil {
			continue
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			var p struct{ Path, Text string }
			_ = json.Unmarshal(req.Params, &p)
			var env any = map[string]any{"ok": true, "value": req.Method}
			switch req.Method {
			case "events.poll":
				time.Sleep(20 * time.Millisecond)
				env = map[string]any{"ok": true, "value": map[string]any{"events": []any{}, "next": 0, "dropped": false}}
			case "write":
				if err := os.WriteFile(p.Path, []byte(p.Text), 0o600); err != nil {
					env = map[string]any{"ok": false, "error": err.Error()}
				}
			case "read":
				data, err := os.ReadFile(p.Path)
				env = map[string]any{"ok": err == nil, "value": string(data)}
			}
			b, _ := json.Marshal(map[string]any{"id": req.ID, "envelope": env})
			mu.Lock()
			_, _ = out.Write(append(b, '\n'))
			_ = out.Flush()
			mu.Unlock()
		}()
	}
	wg.Wait()
}

// recordWith runs the bridge in recorder mode over the fake child (the test binary, with envFakeChild set by the caller) with the given input and returns the raw session's lines by kind.
func recordWith(stdin *os.File, root, raw string) (map[string][]map[string]any, error) {
	self, err := os.Executable()
	if err != nil {
		return nil, err
	}
	env := map[string]string{EnvRust: self, EnvRecord: raw, "HOME": filepath.Join(root, "home")}
	out, err := os.CreateTemp(raw, "out")
	if err != nil {
		return nil, err
	}
	defer out.Close()
	if code := run(stdin, out, func(k string) (string, bool) {
		v, ok := env[k]
		return v, ok
	}); code != 0 {
		return nil, fmt.Errorf("run exited %d", code)
	}
	names, _ := filepath.Glob(filepath.Join(raw, "*.raw.jsonl"))
	if len(names) != 1 {
		return nil, fmt.Errorf("%d raw sessions", len(names))
	}
	data, err := os.ReadFile(names[0])
	if err != nil {
		return nil, err
	}
	lines := map[string][]map[string]any{}
	for l := range strings.SplitSeq(strings.TrimSpace(string(data)), "\n") {
		var m map[string]any
		if err := json.Unmarshal([]byte(l), &m); err != nil {
			return nil, fmt.Errorf("raw line %q: %w", l, err)
		}
		kind := m["kind"].(string)
		lines[kind] = append(lines[kind], m)
	}
	return lines, nil
}

func methods(calls []map[string]any) []string {
	sort.Slice(calls, func(i, j int) bool { return calls[i]["seq"].(float64) < calls[j]["seq"].(float64) })
	var out []string
	for _, c := range calls {
		out = append(out, c["method"].(string))
	}
	return out
}

// TestTheRecorderHandsOverTheCallsStillQueuedAtEndOfInput sends a batch of calls and ends input at once, before the dispatcher's batch has closed: every call must still reach the child and be recorded, in the canonical order, as the Rust bridge would have answered them all.
func TestTheRecorderHandsOverTheCallsStillQueuedAtEndOfInput(t *testing.T) {
	root, err := os.MkdirTemp("", "rec")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(root) })
	in := filepath.Join(t.TempDir(), "in")
	var b strings.Builder
	for i, m := range []string{"zeta", "alpha", "toggle", "toggle", "mid"} {
		fmt.Fprintf(&b, "{\"id\":%d,\"method\":%q,\"params\":null}\n", i+1, m)
	}
	if err := os.WriteFile(in, []byte(b.String()), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv(envFakeChild, "1")
	for range 5 {
		f, err := os.Open(in)
		if err != nil {
			t.Fatal(err)
		}
		lines, err := recordWith(f, root, t.TempDir())
		_ = f.Close()
		if err != nil {
			t.Fatal(err)
		}
		if got, want := strings.Join(methods(lines["call"]), " "), "alpha mid toggle toggle zeta"; got != want {
			t.Fatalf("recorded %q, want %q", got, want)
		}
	}
}

// TestTheRecorderWritesWhatTheCallerChangedBetweenCalls checks the deltas: a file the caller writes into a known root between two calls is written down before the second call, while a file the child writes while serving a call is not.
func TestTheRecorderWritesWhatTheCallerChangedBetweenCalls(t *testing.T) {
	root, err := os.MkdirTemp("", "rec")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(root) })
	dir := filepath.Join(root, "state")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "gone.txt"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	pr, pw, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	send := func(id int, method string, params any) {
		p, _ := json.Marshal(params)
		fmt.Fprintf(pw, "{\"id\":%d,\"method\":%q,\"params\":%s}\n", id, method, p)
	}
	// The caller's calls wait for each other, as a test's do: each is sent once the previous one has had time to answer.
	t.Setenv(envFakeChild, "1")
	raw := t.TempDir()
	type recorded struct {
		lines map[string][]map[string]any
		err   error
	}
	done := make(chan recorded)
	go func() {
		lines, err := recordWith(pr, root, raw)
		done <- recorded{lines, err}
	}()
	send(1, "write", map[string]string{"path": filepath.Join(dir, "core.txt"), "text": "by the core"})
	time.Sleep(300 * time.Millisecond)
	if err := os.WriteFile(filepath.Join(dir, "test.txt"), []byte("by the test"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(dir, "gone.txt")); err != nil {
		t.Fatal(err)
	}
	send(2, "read", map[string]string{"path": filepath.Join(dir, "test.txt")})
	time.Sleep(300 * time.Millisecond)
	_ = pw.Close()
	rec := <-done
	_ = pr.Close()
	if rec.err != nil {
		t.Fatal(rec.err)
	}
	lines := rec.lines

	if got := strings.Join(methods(lines["call"]), " "); got != "write read" {
		t.Fatalf("calls %q", got)
	}
	readSeq := lines["call"][1]["seq"].(float64)
	var written, removed []string
	for _, d := range lines["delta"] {
		if d["seq"].(float64) != readSeq {
			t.Errorf("a delta before call %v, want only before the read (%v): %v", d["seq"], readSeq, d)
		}
		for _, f := range d["files"].([]any) {
			written = append(written, f.(map[string]any)["path"].(string))
		}
		for _, r := range d["removed"].([]any) {
			removed = append(removed, r.(string))
		}
	}
	if strings.Join(written, " ") != "state/test.txt" || strings.Join(removed, " ") != "state/gone.txt" {
		t.Errorf("delta wrote %v and removed %v, want state/test.txt written and state/gone.txt removed", written, removed)
	}
}
