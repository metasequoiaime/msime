//go:build bridge

package phrases_test

// The 常用语 page's store against the real core through crates/host-bridge: every operation the page sends round-trips through client-services' CommonPhrases.json in a fresh preferences directory.

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"msime/settings-nsgo/internal/hostenv"
	"msime/settings-nsgo/internal/pages/phrases"
	"msime/settings-nsgo/internal/rust"
)

// serial runs what the client posts on a goroutine of its own, as the graph goroutine would.
type serial struct{ ch chan func() }

func (s *serial) Post(fn func()) { s.ch <- fn }

func TestPhraseCRUDRoundTripsThroughTheRealCore(t *testing.T) {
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
	if err := rust.CheckMethods(c.Describe(), rust.Spec{Name: phrases.Method, Args: []rust.Arg{{Name: "request", Enc: rust.EncJSON}}, Job: rust.JobNever}); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	s := phrases.Store{Client: c, Directory: t.TempDir()}
	do := func(a phrases.Action) phrases.Document {
		t.Helper()
		d, err := s.Do(ctx, a)
		if err != nil {
			t.Fatalf("%v: %v", a, err)
		}
		return d
	}
	if d := do(phrases.Load()); len(d.Phrases) != 0 || d.ExpandedCategory != phrases.ExpandAll {
		t.Fatalf("a fresh store %+v", d)
	}
	note := "给同事"
	d := do(phrases.Add("马上到\n路上堵车", &note))
	if len(d.Phrases) != 1 || d.Phrases[0].Note != note || !d.Phrases[0].Own() {
		t.Fatalf("add %+v", d)
	}
	id := d.Phrases[0].ID
	if _, err := s.Do(ctx, phrases.Add("马上到\n路上堵车", nil)); phrases.Code(err) != "common_phrases_duplicate" {
		t.Errorf("a duplicate: %v", err)
	}
	empty := ""
	d = do(phrases.Replace(id, "马上到", &empty))
	if d.Phrases[0].Text != "马上到" || d.Phrases[0].Note != "" {
		t.Fatalf("replace %+v", d.Phrases[0])
	}
	d = do(phrases.AddCategory(" 工作 "))
	if len(d.Categories) != 1 || d.Categories[0].Name != "工作" {
		t.Fatalf("add_category %+v", d.Categories)
	}
	cat := d.Categories[0].ID
	if _, err := s.Do(ctx, phrases.AddCategory("全部")); phrases.Code(err) != "common_phrases_category_invalid" {
		t.Errorf("a reserved name: %v", err)
	}
	d = do(phrases.Categorize(id, cat))
	if d.Phrases[0].Category != cat {
		t.Fatalf("categorize %+v", d.Phrases[0])
	}
	d = do(phrases.SetExpandedCategory(phrases.ExpandNone))
	if d.ExpandedCategory != phrases.ExpandNone {
		t.Fatalf("set_expanded_category %q", d.ExpandedCategory)
	}
	d = do(phrases.RenameCategory(cat, "家人"))
	if d.Categories[0].Name != "家人" {
		t.Fatalf("rename_category %+v", d.Categories)
	}
	d = do(phrases.RemoveCategory(cat))
	if len(d.Categories) != 0 || d.Phrases[0].Category != "" {
		t.Fatalf("remove_category %+v", d)
	}
	d = do(phrases.Remove(id))
	if len(d.Phrases) != 0 {
		t.Fatalf("remove %+v", d)
	}
	if _, err := s.Do(ctx, phrases.Remove(id)); phrases.Code(err) != "common_phrases_not_found" {
		t.Errorf("removing it again: %v", err)
	}
	if d := do(phrases.Load()); len(d.Phrases) != 0 || d.ExpandedCategory != phrases.ExpandNone {
		t.Errorf("the store did not keep it: %+v", d)
	}
}
