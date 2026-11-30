//go:build bridge

package contacts_test

// The 联系人 page's mention list against the real core through crates/host-bridge: save_mentions replaces mentions.json under a fresh preferences directory and load_mentions reads it back.

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"msime/settings-nsgo/internal/hostenv"
	"msime/settings-nsgo/internal/pages/contacts"
	"msime/settings-nsgo/internal/rust"
)

// serial runs what the client posts on a goroutine of its own, as the graph goroutine would.
type serial struct{ ch chan func() }

func (s *serial) Post(fn func()) { s.ch <- fn }

func TestTheMentionListRoundTripsThroughTheRealCore(t *testing.T) {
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
	if err := rust.CheckMethods(c.Describe(), rust.Spec{Name: contacts.Method, Args: []rust.Arg{{Name: "request", Enc: rust.EncJSON}}, Job: rust.JobNever}); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	l := contacts.List{Client: c, Directory: t.TempDir()}
	if got, err := l.Load(ctx); err != nil || len(got) != 0 {
		t.Fatalf("a fresh list %v, %v", got, err)
	}
	want := contacts.Entries([]contacts.Contact{{Name: " 张三 ", Phone: "138 0000 0000"}, {Name: "Li Si"}})
	if err := l.Save(ctx, want); err != nil {
		t.Fatal(err)
	}
	if got, err := l.Load(ctx); err != nil || !slices.Equal(got, want) {
		t.Fatalf("loaded %+v, %v", got, err)
	}
	if err := l.Save(ctx, []contacts.Entry{{Text: "带\t制表符"}}); err == nil {
		t.Error("the core took a name with a tab")
	}
	if err := l.Save(ctx, nil); err != nil {
		t.Fatal(err)
	}
	if got, err := l.Load(ctx); err != nil || len(got) != 0 {
		t.Errorf("after clearing %v, %v", got, err)
	}
}
