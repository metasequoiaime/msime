//go:build bridge

package theme

// Checks the tables against the real Rust core through crates/host-bridge, from the repository root:
//
//	rbuild --pull target/debug/msime-host-bridge -- env CARGO_PROFILE_DEV_STRIP=none cargo build -p msime-host-bridge --features dispatch-test
//	MSIME_HOST_BRIDGE=$PWD/target/debug/msime-host-bridge GOTOOLCHAIN=go1.27.4 CGO_ENABLED=0 go test -tags bridge -race ./core/theme/...
//
// The bridge answers theme_catalog for the platform it was compiled for, so each platform is checked by running this test with that platform's bridge. With the tag and without MSIME_HOST_BRIDGE the test fails rather than skips.

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"testing"

	"msime/core/base/hostplatform"
	"msime/core/base/sjson"
	"msime/core/internal/difftest"
	"msime/core/wire"
)

// themeBridge is one running msime-host-bridge.
type themeBridge struct {
	stdin io.WriteCloser
	out   *bufio.Scanner
	next  int
}

func themeStartBridge(t *testing.T) *themeBridge {
	t.Helper()
	path := os.Getenv("MSIME_HOST_BRIDGE")
	if path == "" || !filepath.IsAbs(path) {
		t.Fatal("MSIME_HOST_BRIDGE must be the absolute path of a msime-host-bridge built with --features dispatch-test")
	}
	state := t.TempDir()
	cmd := exec.Command(path)
	cmd.Dir = state
	cmd.Env = difftest.IsolatedEnv(os.Environ(), "HOME="+state, "TMPDIR="+state, "XDG_CONFIG_HOME="+filepath.Join(state, "config"), "XDG_DATA_HOME="+filepath.Join(state, "data"), "XDG_CACHE_HOME="+filepath.Join(state, "cache"), "XDG_STATE_HOME="+filepath.Join(state, "state"))
	cmd.Stderr = os.Stderr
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
	out := bufio.NewScanner(stdout)
	out.Buffer(make([]byte, 64<<10), 64<<20)
	return &themeBridge{stdin: stdin, out: out}
}

// call sends one call and returns the value of its successful envelope.
func (b *themeBridge) call(t *testing.T, method string) []byte {
	t.Helper()
	b.next++
	if _, err := fmt.Fprintf(b.stdin, `{"id":%d,"method":%q,"params":null}`+"\n", b.next, method); err != nil {
		t.Fatal(err)
	}
	if !b.out.Scan() {
		t.Fatalf("the bridge answered nothing to %s: %v", method, b.out.Err())
	}
	var line struct {
		ID       int             `json:"id"`
		Envelope json.RawMessage `json:"envelope"`
	}
	if err := json.Unmarshal(b.out.Bytes(), &line); err != nil {
		t.Fatal(err)
	}
	if line.ID != b.next {
		t.Fatalf("the bridge answered call %d, want %d", line.ID, b.next)
	}
	e, err := wire.ParseEnvelope(line.Envelope)
	if err != nil || !e.OK {
		t.Fatalf("%s = %s (%v)", method, line.Envelope, err)
	}
	return e.Value
}

// TestRustVsGoThemeCatalog compares the catalog built from the Go tables with what the Rust core answers for theme_catalog on the bridge's platform: every id, title, platform list, appearance, palette and colour, and the default.
func TestRustVsGoThemeCatalog(t *testing.T) {
	b := themeStartBridge(t)
	var describe struct {
		Platform string `json:"platform"`
	}
	if err := json.Unmarshal(b.call(t, "dispatch.describe"), &describe); err != nil {
		t.Fatal(err)
	}
	platform, err := hostplatform.Parse(describe.Platform)
	if err != nil {
		t.Fatalf("the bridge reports platform %q: %v", describe.Platform, err)
	}
	rust := b.call(t, "theme_catalog")
	goAnswer := themeCatalogAnswer(t, platform)
	var rustValue, goValue any
	if err := sjson.Unmarshal(rust, &rustValue); err != nil {
		t.Fatal(err)
	}
	if err := sjson.Unmarshal(goAnswer, &goValue); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(rustValue, goValue) {
		t.Fatalf("theme_catalog on %v differs\nrust: %s\ngo:   %s", platform, rust, goAnswer)
	}
	// The comparison covered every built-in palette: the Rust answer lists each theme the platform offers.
	themes, _ := rustValue.(map[string]any)["themes"].([]any)
	if want := len(CatalogFor(platform)); len(themes) != want || want < len(themeBuiltinRows)+2 {
		t.Fatalf("the Rust catalog on %v lists %d themes, want %d", platform, len(themes), want)
	}
	t.Logf("theme_catalog on %v: %d themes equal", platform, len(themes))
}
