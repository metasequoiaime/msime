//go:build bridge

package devices_test

// The 我的设备 page's account method against the real core through crates/host-bridge: its parameter contract, and that the core describes it store:true, so the client injects the phone's session store and the page never names a directory.

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"msime/settings-nsgo/internal/hostenv"
	"msime/settings-nsgo/internal/pages/devices"
	"msime/settings-nsgo/internal/rust"
)

// serial runs what the client posts on a goroutine of its own, as the graph goroutine would.
type serial struct{ ch chan func() }

func (s *serial) Post(fn func()) { s.ch <- fn }

func TestTheAccountMethodTakesTheInjectedSessionStore(t *testing.T) {
	p := os.Getenv(hostenv.EnvBridge)
	if p == "" || !filepath.IsAbs(p) {
		t.Fatalf("%s must be the absolute path of msime-host-bridge", hostenv.EnvBridge)
	}
	// The first TempDir of a test registers the removal of all of them. Made before the bridge, that removal runs after the bridge is closed, which keeps writing into them until it exits.
	t.TempDir()
	tr, err := rust.OpenBridge(p)
	if err != nil {
		t.Fatal(err)
	}
	graph := &serial{ch: make(chan func(), 64)}
	go func() {
		for fn := range graph.ch {
			fn()
		}
	}()
	t.Cleanup(func() { close(graph.ch) })
	c, err := rust.NewClient(context.Background(), tr, rust.Options{Graph: graph, PollWait: 200 * time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close() })
	if err := rust.CheckMethods(c.Describe(), rust.Spec{Name: devices.Method, Args: []rust.Arg{{Name: "request", Enc: rust.EncJSON}}}); err != nil {
		t.Fatal(err)
	}
	if m, _ := c.Describe().Lookup(devices.Method); !m.Store {
		t.Fatal("account is not described store:true, so no session store is injected")
	}
}
