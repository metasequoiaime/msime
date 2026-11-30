//go:build bridge

package router

// Checks the generated table against the real Rust core through crates/host-bridge:
//
//	rbuild --pull target/debug/msime-host-bridge -- env CARGO_PROFILE_DEV_STRIP=none cargo build -p msime-host-bridge --features dispatch-test
//	MSIME_HOST_BRIDGE=$PWD/target/debug/msime-host-bridge GOTOOLCHAIN=go1.27.4 CGO_ENABLED=0 go test -tags bridge ./core/router/

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"msime/core/wire"
)

// bridgePath is MSIME_HOST_BRIDGE, which the bridge tests require.
func bridgePath(t *testing.T) string {
	t.Helper()
	path := os.Getenv("MSIME_HOST_BRIDGE")
	if path == "" || !filepath.IsAbs(path) {
		t.Fatal("MSIME_HOST_BRIDGE must be the absolute path of a msime-host-bridge built with --features dispatch-test")
	}
	return path
}

// bridgeGOOS is the GOOS of a dispatch.describe platform.
func bridgeGOOS(t *testing.T, platform string) string {
	t.Helper()
	switch platform {
	case "macos":
		return "darwin"
	case "linux", "windows", "ios", "android":
		return platform
	}
	t.Fatalf("the bridge reports platform %q, which has no GOOS", platform)
	return ""
}

// TestEveryDescribedMethodIsInTheTable fails when the Rust core describes a method routes.json lacks: run go run ./internal/genroutes -bridge "$MSIME_HOST_BRIDGE" in core/router.
func TestEveryDescribedMethodIsInTheTable(t *testing.T) {
	path := bridgePath(t)
	cmd := exec.Command(path)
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
	t.Cleanup(func() {
		_ = stdin.Close()
		_ = cmd.Wait()
	})
	if _, err := io.WriteString(stdin, `{"id":1,"method":"dispatch.describe","params":null}`+"\n"); err != nil {
		t.Fatal(err)
	}
	sc := bufio.NewScanner(stdout)
	sc.Buffer(make([]byte, 64<<10), 64<<20)
	if !sc.Scan() {
		t.Fatalf("the bridge answered nothing: %v", sc.Err())
	}
	var line struct {
		Envelope json.RawMessage `json:"envelope"`
	}
	if err := json.Unmarshal(sc.Bytes(), &line); err != nil {
		t.Fatal(err)
	}
	e, err := wire.ParseEnvelope(line.Envelope)
	if err != nil || !e.OK {
		t.Fatalf("dispatch.describe = %s (%v)", line.Envelope, err)
	}
	var d wire.Describe
	if err := json.Unmarshal(e.Value, &d); err != nil {
		t.Fatal(err)
	}
	table := Generated()
	described := map[string]bool{}
	for _, m := range d.Methods {
		described[m.Name] = true
		if wire.IsAdapter(m.Name) {
			continue
		}
		if _, ok := table[m.Name]; !ok {
			t.Errorf("%s is described by the Rust core but missing from routes.json", m.Name)
		}
	}
	// Every listed method the Rust core does not describe belongs to another GOOS or is a Go-only route (genroutes Check).
	goos := bridgeGOOS(t, d.Platform)
	for name, rt := range table {
		if !described[name] && rt.AppliesOn(goos) && (rt.State != Go || len(rt.GOOS) == 0) {
			t.Errorf("%s is in routes.json but the Rust core for %s does not describe it, and its goos does not exclude %s", name, goos, goos)
		}
	}
	// Every adapter the Go core serves is one the Rust core describes too, with the same parameters.
	rust := map[string]wire.Method{}
	for _, m := range d.Methods {
		rust[m.Name] = m
	}
	for _, m := range wire.New(wire.Options{}).Describe().Methods {
		r, ok := rust[m.Name]
		if !ok {
			t.Errorf("the Go core serves %s, which the Rust core does not describe", m.Name)
			continue
		}
		got, _ := json.Marshal(m)
		want, _ := json.Marshal(r)
		if string(got) != string(want) {
			t.Errorf("%s: Go describes %s, Rust %s", m.Name, got, want)
		}
	}
}

// bridgeFallback is a Fallback over msime-host-bridge's stdio: one JSON line per request, {"id","method","params"}, and one per answer, {"id","envelope"}, in any order.
type bridgeFallback struct {
	cmd     *exec.Cmd
	stdin   io.WriteCloser
	writeMu sync.Mutex
	mu      sync.Mutex
	next    uint64
	waiting map[uint64]chan []byte
	done    chan struct{}
}

func openBridgeFallback(t *testing.T) *bridgeFallback {
	t.Helper()
	cmd := exec.Command(bridgePath(t))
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
	f := &bridgeFallback{cmd: cmd, stdin: stdin, waiting: map[uint64]chan []byte{}, done: make(chan struct{})}
	go f.read(stdout)
	return f
}

func (f *bridgeFallback) read(stdout io.Reader) {
	defer close(f.done)
	sc := bufio.NewScanner(stdout)
	sc.Buffer(make([]byte, 64<<10), 256<<20)
	for sc.Scan() {
		var line struct {
			ID       uint64          `json:"id"`
			Envelope json.RawMessage `json:"envelope"`
		}
		if json.Unmarshal(sc.Bytes(), &line) != nil {
			continue
		}
		f.mu.Lock()
		ch := f.waiting[line.ID]
		delete(f.waiting, line.ID)
		f.mu.Unlock()
		if ch != nil {
			ch <- slices.Clone(line.Envelope)
		}
	}
}

func (f *bridgeFallback) Call(ctx context.Context, method string, params []byte) ([]byte, error) {
	if len(params) == 0 {
		params = []byte("null")
	}
	ch := make(chan []byte, 1)
	f.mu.Lock()
	f.next++
	id := f.next
	f.waiting[id] = ch
	f.mu.Unlock()
	line := fmt.Appendf(nil, `{"id":%d,"method":%q,"params":%s}`+"\n", id, method, params)
	f.writeMu.Lock()
	_, err := f.stdin.Write(line)
	f.writeMu.Unlock()
	if err != nil {
		return nil, err
	}
	select {
	case env := <-ch:
		return env, nil
	case <-f.done:
		return nil, errors.New("the bridge exited")
	case <-ctx.Done():
		f.mu.Lock()
		delete(f.waiting, id)
		f.mu.Unlock()
		return nil, ctx.Err()
	}
}

func (f *bridgeFallback) Close() error {
	_ = f.stdin.Close()
	exited := make(chan error, 1)
	go func() { exited <- f.cmd.Wait() }()
	select {
	case err := <-exited:
		return err
	case <-time.After(5 * time.Second):
		_ = f.cmd.Process.Kill()
		return <-exited
	}
}

// TestRouterHooksAndIdentityOverTheRealRustCore runs the router in front of the real Rust core: the describe identity, post hooks on a synchronous call and on a Rust job's result, and a Go handler that reaches the Rust core through the direct caller.
func TestRouterHooksAndIdentityOverTheRealRustCore(t *testing.T) {
	ctx := context.Background()
	f := openBridgeFallback(t)
	want, err := f.Call(ctx, "dispatch.describe", nil)
	if err != nil {
		t.Fatal(err)
	}
	e, err := wire.ParseEnvelope(want)
	if err != nil || !e.OK {
		t.Fatalf("dispatch.describe = %s (%v)", want, err)
	}
	var d wire.Describe
	if err := json.Unmarshal(e.Value, &d); err != nil {
		t.Fatal(err)
	}

	var mu sync.Mutex
	var runs []string
	hook := func(name string, scope Scope, method string) Hook {
		return Hook{Method: method, Scope: scope, Fn: func(_ context.Context, m string, params, envelope []byte) []byte {
			mu.Lock()
			runs = append(runs, name+":"+string(params))
			mu.Unlock()
			return fmt.Appendf(nil, `{"ok":true,"value":{"by":%q,"prev":%s}}`, name, envelope)
		}}
	}
	taken := func() string {
		mu.Lock()
		defer mu.Unlock()
		out := strings.Join(runs, " ")
		runs = nil
		return out
	}
	identity := &Identity{SettingsHost: d.SettingsHost, Platform: d.Platform}
	r, err := phase2FirstRustFixtureNew(f, Options{
		RegisterWithRust: func(c *wire.Core, rust Caller) {
			c.Handle(wire.Method{Name: "go_wake"}, func(ctx context.Context, p json.RawMessage) (any, error) {
				raw, err := rust.Call(ctx, "debug.echo", p)
				return json.RawMessage(raw), err
			})
		},
		Routes:    map[string]State{"go_wake": Go},
		Identity:  identity,
		PostHooks: []Hook{hook("echo", Always, "debug.echo"), hook("go", GoRouted, "debug.progress"), hook("progress", Always, "debug.progress")},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = r.Close() }()

	// With the identity the Rust core reports and the go route added, describe is the Rust table plus go_wake under the same identity.
	got, err := r.Call(ctx, "dispatch.describe", nil)
	if err != nil {
		t.Fatal(err)
	}
	var merged wire.Describe
	if ge, err := wire.ParseEnvelope(got); err != nil || !ge.OK || json.Unmarshal(ge.Value, &merged) != nil {
		t.Fatalf("merged describe = %s", got)
	}
	if merged.Platform != d.Platform || (merged.SettingsHost == nil) != (d.SettingsHost == nil) || len(merged.Methods) != len(d.Methods)+1 {
		t.Fatalf("merged describe: platform %s, settings_host %v, %d methods; the Rust core: %s, %v, %d", merged.Platform, merged.SettingsHost, len(merged.Methods), d.Platform, d.SettingsHost, len(d.Methods))
	}
	// Without a go route, the identity the Rust core reports keeps its envelope byte for byte.
	plain, err := phase2FirstRustFixtureNew(f, Options{Identity: identity})
	if err != nil {
		t.Fatal(err)
	}
	if got, err := plain.Call(ctx, "dispatch.describe", nil); err != nil || !bytes.Equal(got, want) {
		t.Fatalf("describe with the Rust core's identity = %s (%v), want %s", got, err, want)
	}
	other := 7
	renamed, err := phase2FirstRustFixtureNew(f, Options{Identity: &Identity{SettingsHost: &other, Platform: "windows"}})
	if err != nil {
		t.Fatal(err)
	}
	var od wire.Describe
	if got, err := renamed.Call(ctx, "dispatch.describe", nil); err != nil {
		t.Fatal(err)
	} else if oe, err := wire.ParseEnvelope(got); err != nil || !oe.OK || json.Unmarshal(oe.Value, &od) != nil {
		t.Fatalf("renamed describe = %s", got)
	}
	if od.Platform != "windows" || od.SettingsHost == nil || *od.SettingsHost != 7 || len(od.Methods) != len(d.Methods) {
		t.Fatalf("renamed describe = %+v", od)
	}

	// A synchronous Rust call: the Always hook, on the Rust envelope.
	if got, err := r.Call(ctx, "debug.echo", []byte(`{"a":1}`)); err != nil || string(got) != `{"ok":true,"value":{"by":"echo","prev":{"ok":true,"value":{"a":1}}}}` {
		t.Fatalf("debug.echo = %s (%v)", got, err)
	}
	if got := taken(); got != `echo:{"a":1}` {
		t.Fatalf("runs = %s", got)
	}

	// A Rust job: an untagged id and the Always hook once on its result.
	raw, err := r.Call(ctx, "job.start", []byte(`{"method":"debug.progress","params":{"steps":2}}`))
	if err != nil {
		t.Fatal(err)
	}
	var s struct {
		Job uint64 `json:"job"`
	}
	if se, err := wire.ParseEnvelope(raw); err != nil || !se.OK || json.Unmarshal(se.Value, &s) != nil || s.Job == 0 || s.Job&GoTag != 0 {
		t.Fatalf("job.start = %s", raw)
	}
	deadline := time.Now().Add(30 * time.Second)
	var result []byte
	for {
		result, err = r.Call(ctx, "job.result", fmt.Appendf(nil, `{"job":%d}`, s.Job))
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Contains(result, []byte(wire.CodeJobPending)) {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("debug.progress never finished")
		}
		time.Sleep(5 * time.Millisecond)
	}
	if string(result) != `{"ok":true,"value":{"ok":true,"value":{"by":"progress","prev":{"ok":true,"value":{"steps":2}}}}}` {
		t.Fatalf("job.result = %s", result)
	}
	if got := taken(); got != `progress:{"steps":2}` {
		t.Fatalf("runs = %s", got)
	}
	if again, err := r.Call(ctx, "job.result", fmt.Appendf(nil, `{"job":%d}`, s.Job)); err != nil || !bytes.Contains(again, []byte(wire.CodeUnknownJob)) || taken() != "" {
		t.Fatalf("a second job.result = %s (%v)", again, err)
	}

	// A Go handler that reaches the Rust core directly: no routing, no hooks on the inner call.
	if got, err := r.Call(ctx, "go_wake", []byte(`"x"`)); err != nil || string(got) != `{"ok":true,"value":{"ok":true,"value":"x"}}` {
		t.Fatalf("go_wake = %s (%v)", got, err)
	}
	if got := taken(); got != "" {
		t.Fatalf("hooks ran on the direct call: %s", got)
	}
}
