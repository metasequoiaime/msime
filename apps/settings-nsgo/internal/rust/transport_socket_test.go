//go:build (darwin && !ios) || (linux && !android)

package rust_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"msime/core/ipc"
	"msime/core/svc"
	"msime/settings-nsgo/internal/hostenv"
	"msime/settings-nsgo/internal/prefs"
	"msime/settings-nsgo/internal/rust"
)

func TestOpenSocketUsesRemoteCoreForPreferencesEventsAndCAS(t *testing.T) {
	remote, err := svc.NewStandalone(&svc.Deps{})
	if err != nil {
		t.Fatal(err)
	}
	defer remote.Close()
	rootDir, err := os.MkdirTemp("/tmp", "nsipc-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(rootDir)
	path := filepath.Join(rootDir, "core.sock")
	listener, err := ipc.ListenUnix(path)
	if err != nil {
		t.Fatal(err)
	}
	serverContext, stop := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- ipc.Serve(serverContext, listener, remote) }()
	defer func() {
		stop()
		if err := <-done; err != nil {
			t.Error(err)
		}
	}()
	g := newSerial(t)
	root := core2Root(t, g)
	// 若 socket 分支加载本地库或 stdio 子进程，此合成路径会令打开失败。
	env := hostenv.Env{CoreSocket: path, Library: "/synthetic/not-a-host-library"}
	client, err := rust.Open(ctx(t), root, env)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	if _, err := rust.Open(ctx(t), root, hostenv.Env{CoreSocket: path, Bridge: "/synthetic/bridge"}); err == nil {
		t.Fatal("ambiguous transports accepted")
	}
	if _, err := rust.Open(ctx(t), root, hostenv.Env{CoreSocket: path, Mobile: true}); err == nil {
		t.Fatal("mobile socket accepted")
	}
	type snapshot struct {
		FormatVersion int                        `json:"format_version"`
		Revision      uint64                     `json:"revision"`
		Preferences   map[string]json.RawMessage `json:"preferences"`
	}
	directory := t.TempDir()
	var first snapshot
	if err := client.Call(ctx(t), "load_preferences", directory, &first); err != nil {
		t.Fatal(err)
	}
	changed := make(chan uint64, 8)
	unsubscribe := client.On(rust.EventPreferencesChanged, func(event rust.Event) {
		var data struct {
			Revision uint64 `json:"revision"`
		}
		if json.Unmarshal(event.Data, &data) == nil {
			changed <- data.Revision
		}
	})
	defer unsubscribe()
	watch, err := client.Watch(ctx(t), directory, "")
	if err != nil {
		t.Fatal(err)
	}
	defer client.Unwatch(context.Background(), watch)
	first.Preferences["handwriting_theme"] = json.RawMessage(`"dark"`)
	var saved snapshot
	request := map[string]any{"directory": directory, "expected_revision": first.Revision, "snapshot": first}
	if err := client.Call(ctx(t), "save_preferences", request, &saved); err != nil {
		t.Fatal(err)
	}
	if saved.Revision != first.Revision+1 {
		t.Fatal(saved.Revision)
	}
	if err := client.Call(ctx(t), "save_preferences", request, nil); !prefs.IsConflict(err) {
		t.Fatal("stale write accepted", err)
	}
	var reread snapshot
	if err := client.Call(ctx(t), "load_preferences", directory, &reread); err != nil || string(reread.Preferences["handwriting_theme"]) != `"dark"` {
		t.Fatal(reread, err)
	}
	select {
	case revision := <-changed:
		if revision != saved.Revision {
			t.Fatal(revision)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("remote preferences event lost")
	}
}
