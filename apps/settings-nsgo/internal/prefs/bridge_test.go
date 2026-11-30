//go:build bridge

package prefs_test

// The store against the real Rust core through crates/host-bridge (see internal/rust/bridge_test.go for how to build it): what the fake core in rusttest stands in for in the other tests.

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"msime/settings-nsgo/internal/hostenv"
	"msime/settings-nsgo/internal/prefs"
	"msime/settings-nsgo/internal/rust"
)

func bridge(t *testing.T) rust.Transport {
	t.Helper()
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
	t.Cleanup(func() { _ = tr.Close() })
	return tr
}

// rawSnapshot is a PreferencesSnapshot with its members kept as the core wrote them.
type rawSnapshot struct {
	FormatVersion int                        `json:"format_version"`
	Revision      uint64                     `json:"revision"`
	Preferences   map[string]json.RawMessage `json:"preferences"`
}

// rawCall is one call on the transport, outside the store, as another process editing the same file would make.
func rawCall(t *testing.T, tr rust.Transport, method string, params, out any) {
	t.Helper()
	b, err := json.Marshal(params)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	reply, err := tr.Call(ctx, method, b)
	if err != nil {
		t.Fatal(err)
	}
	var env struct {
		OK    bool            `json:"ok"`
		Value json.RawMessage `json:"value"`
	}
	if err := json.Unmarshal(reply, &env); err != nil || !env.OK {
		t.Fatalf("%s = %s", method, reply)
	}
	if out != nil {
		if err := json.Unmarshal(env.Value, out); err != nil {
			t.Fatal(err)
		}
	}
}

func TestTheStoreSavesAndFollowsTheRealFile(t *testing.T) {
	tr := bridge(t)
	dir := t.TempDir()
	var s *prefs.Store
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		c, err := rust.NewClient(context.Background(), tr, rust.Options{Graph: cx, PollWait: 200 * time.Millisecond})
		if err != nil {
			t.Fatal(err)
		}
		cx.Cleanup(func() { _ = c.Close() })
		s = prefs.Open(cx, c, dir)
		return core.View{}
	})
	app.WaitUntil(10*time.Second, func() bool { return s.State() == prefs.Ready })
	start := s.Revision()
	if got := prefs.String(s, "handwriting_theme", "")(); got != "follow" {
		t.Fatalf("handwriting_theme = %q, want the default follow", got)
	}

	s.Set("handwriting_theme", "dark")
	app.WaitUntil(10*time.Second, func() bool { return !s.Dirty() && s.Revision() == start+1 })
	var onDisk rawSnapshot
	rawCall(t, tr, "load_preferences", dir, &onDisk)
	if onDisk.Revision != start+1 || string(onDisk.Preferences["handwriting_theme"]) != `"dark"` {
		t.Fatalf("the file holds revision %d theme %s, want %d and \"dark\"", onDisk.Revision, onDisk.Preferences["handwriting_theme"], start+1)
	}
	if s.SaveErr() != "" {
		t.Errorf("SaveErr = %q", s.SaveErr())
	}

	// Another process changes the file: with no edits of its own the store follows it through events.watch.
	onDisk.Preferences["handwriting_theme"] = json.RawMessage(`"light"`)
	rawCall(t, tr, "save_preferences", map[string]any{"directory": dir, "expected_revision": onDisk.Revision, "snapshot": onDisk}, nil)
	app.WaitUntil(10*time.Second, func() bool {
		return s.Revision() == start+2 && prefs.String(s, "handwriting_theme", "")() == "light"
	})
	if s.State() != prefs.Ready {
		t.Errorf("state %v after an outside change, want Ready", s.State())
	}
}
