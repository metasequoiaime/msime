//go:build bridge

package vocabulary_test

// The 背单词 page's methods against the real core through crates/host-bridge: the review round trip of the shared layer, with a HostOptions document whose resources hold no bundled books.

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"msime/settings-nsgo/internal/hostenv"
	"msime/settings-nsgo/internal/pages/vocabulary"
	"msime/settings-nsgo/internal/rust"
)

// serial runs what the client posts on a goroutine of its own, as the graph goroutine would.
type serial struct{ ch chan func() }

func (s *serial) Post(fn func()) { s.ch <- fn }

func TestAWordListImportsReviewsAndGoesThroughTheRealCore(t *testing.T) {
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
	if err := rust.CheckMethods(c.Describe(), rust.Spec{Name: "vocabulary.review", Args: []rust.Arg{{Name: "host_options", Enc: rust.EncText},
		{Name: "directory", Enc: rust.EncText}, {Name: "day", Enc: rust.EncText}, {Name: "action", Enc: rust.EncJSON}}}); err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	resources := filepath.Join(root, "EngineResources")
	if err := os.MkdirAll(resources, 0o700); err != nil {
		t.Fatal(err)
	}
	options := filepath.Join(root, "runtime-options.json")
	raw, _ := json.Marshal(map[string]any{"resources": resources})
	if err := os.WriteFile(options, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	directory := filepath.Join(root, "preferences")
	if err := os.MkdirAll(directory, 0o700); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	review := func(action map[string]any) (vocabulary.Status, error) {
		var s vocabulary.Status
		err := c.Call(ctx, "vocabulary.review", map[string]any{"host_options": options, "directory": directory,
			"day": time.Now().Format("2006-01-02"), "action": action}, &s)
		return s, err
	}
	loaded, err := review(map[string]any{"operation": "load"})
	if err != nil || len(loaded.Wordbooks) != 0 {
		t.Fatalf("load = %+v, %v", loaded, err)
	}
	imported, err := review(map[string]any{"operation": "import", "name": "水果", "text": "apple,/ˈæpl/,苹果\nbanana,香蕉\n"})
	if err != nil || len(imported.Wordbooks) != 1 || imported.Wordbooks[0].Total != 2 || imported.Settings.Wordbook != imported.Wordbooks[0].ID {
		t.Fatalf("import = %+v, %v", imported, err)
	}
	if len(imported.Queue) == 0 {
		t.Fatalf("no cards to review after the import: %+v", imported)
	}
	card := imported.Queue[0]
	answered, err := review(map[string]any{"operation": "answer", "wordbook": imported.Settings.Wordbook, "word": card.Word, "known": true})
	if err != nil || answered.AnsweredToday != 1 {
		t.Fatalf("answer = %+v, %v", answered, err)
	}
	if _, err := review(map[string]any{"operation": "remove", "wordbook": "nope"}); !rust.IsCode(err, "wordbook_missing") {
		t.Fatalf("remove of an unknown book = %v", err)
	}
	var text *string
	if err := c.Call(ctx, "settings.export_personal_vocabulary", map[string]string{"directory": directory}, &text); err != nil || text != nil {
		t.Fatalf("export of a missing personal book = %v, %v", text, err)
	}
}
