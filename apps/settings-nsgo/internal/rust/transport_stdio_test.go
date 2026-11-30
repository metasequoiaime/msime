package rust_test

import (
	"bufio"
	"context"
	"encoding/json"
	"os"
	"sync"
	"testing"
	"time"

	"msime/settings-nsgo/internal/hostenv"
	"msime/settings-nsgo/internal/rust"
	"msime/settings-nsgo/internal/rust/rusttest"
)

// bridgeEnv makes the test binary act as msime-host-bridge: JSON lines over stdio, answered by a rusttest core on a goroutine per request, exiting at EOF.
const bridgeEnv = "RUSTTEST_ACT_AS_BRIDGE"

func TestMain(m *testing.M) {
	if os.Getenv(bridgeEnv) == "1" {
		actAsBridge()
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func actAsBridge() {
	core := rusttest.New(rusttest.Options{})
	core.Handle(rust.Method{Name: "echo"}, func(p json.RawMessage) (any, error) { return p, nil })
	core.Handle(rust.Method{Name: "slow"}, func(p json.RawMessage) (any, error) {
		time.Sleep(150 * time.Millisecond)
		return p, nil
	})
	var out sync.Mutex
	w := bufio.NewWriter(os.Stdout)
	sc := bufio.NewScanner(os.Stdin)
	var wg sync.WaitGroup
	for sc.Scan() {
		var req struct {
			ID     uint64          `json:"id"`
			Method string          `json:"method"`
			Params json.RawMessage `json:"params"`
		}
		if json.Unmarshal(sc.Bytes(), &req) != nil {
			continue
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			env, _ := core.Call(context.Background(), req.Method, req.Params)
			line, _ := json.Marshal(map[string]any{"id": req.ID, "envelope": json.RawMessage(env)})
			out.Lock()
			w.Write(append(line, '\n'))
			w.Flush()
			out.Unlock()
		}()
	}
	_ = core.Close()
	wg.Wait()
}

func TestStdioTransportMatchesRepliesOutOfOrder(t *testing.T) {
	t.Setenv(bridgeEnv, "1")
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	g := newSerial(t)
	root := core2Root(t, g)
	c, err := rust.Open(ctx(t), root, hostenv.Env{Bridge: exe, Platform: hostenv.PlatformLinux})
	if err != nil {
		t.Fatalf("Open over the bridge: %v", err)
	}
	t.Cleanup(func() { _ = c.Close() })
	if d := c.Describe(); d.ABI != rust.WantABI || !c.Has("echo") {
		t.Fatalf("describe = %+v", d)
	}
	slow := make(chan string, 1)
	go func() {
		var s string
		if err := c.Call(ctx(t), "slow", "first", &s); err != nil {
			s = err.Error()
		}
		slow <- s
	}()
	time.Sleep(20 * time.Millisecond)
	var fast string
	if err := c.Call(ctx(t), "echo", "second", &fast); err != nil || fast != "second" {
		t.Fatalf("echo = %q, %v", fast, err)
	}
	select {
	case s := <-slow:
		t.Fatalf("the slow call answered (%q) before the fast one", s)
	default:
	}
	if s := <-slow; s != "first" {
		t.Fatalf("slow = %q", s)
	}
}
