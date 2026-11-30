//go:build bridge

package developer_test

// The settings file export and import of the maintenance page against the real core through crates/host-bridge, in a temporary preferences directory.

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"msime/settings-nsgo/internal/hostenv"
	"msime/settings-nsgo/internal/pages/developer"
	"msime/settings-nsgo/internal/rust"
)

type serial struct{ ch chan func() }

func (s *serial) Post(fn func()) { s.ch <- fn }

func TestASettingsFileRoundTripsThroughTheRealCore(t *testing.T) {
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
	ctx := context.Background()
	dir := t.TempDir()
	var snapshot struct {
		Revision uint64 `json:"revision"`
	}
	if err := c.Call(ctx, "load_preferences", dir, &snapshot); err != nil {
		t.Fatal(err)
	}
	var document string
	if err := c.Call(ctx, developer.MethodExportSettings, dir, &document); err != nil || document == "" {
		t.Fatalf("export: %q %v", document, err)
	}
	if err := c.Call(ctx, developer.MethodImportSettings, map[string]any{"directory": dir, "expected_revision": snapshot.Revision, "document": document}, nil); err != nil {
		t.Fatalf("import of the export: %v", err)
	}
	err = c.Call(ctx, developer.MethodImportSettings, map[string]any{"directory": dir, "expected_revision": snapshot.Revision + 100, "document": document}, nil)
	if !rust.IsCode(err, "settings_conflict") {
		t.Errorf("an import at a stale revision: %v", err)
	}
	err = c.Call(ctx, developer.MethodImportSettings, map[string]any{"directory": dir, "expected_revision": snapshot.Revision, "document": "not a settings file"}, nil)
	if !rust.IsCode(err, "settings_document_invalid") {
		t.Errorf("an import of another file: %v", err)
	}
}
