//go:build bridge

package dictionary_test

// The dictionary page's Rust methods against the real core through crates/host-bridge: their contract as dispatch.describe states it, and the answers that need no Engine resources.

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"msime/settings-nsgo/internal/hostenv"
	"msime/settings-nsgo/internal/rust"
)

func bridgeClient(t *testing.T) *rust.Client {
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
	graph := &serial{ch: make(chan func(), 64)}
	go func() {
		for fn := range graph.ch {
			fn()
		}
	}()
	t.Cleanup(func() { close(graph.ch) })
	client, err := rust.NewClient(context.Background(), tr, rust.Options{Graph: graph, PollWait: 200 * time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.Close() })
	return client
}

// serial runs what the client posts on a goroutine of its own, as the graph goroutine would.
type serial struct{ ch chan func() }

func (s *serial) Post(fn func()) { s.ch <- fn }

func TestTheDictionaryMethodsAreDescribedAsThePageCallsThem(t *testing.T) {
	c := bridgeClient(t)
	text := func(name string) rust.Arg { return rust.Arg{Name: name, Enc: rust.EncText} }
	value := func(name string) rust.Arg { return rust.Arg{Name: name, Enc: rust.EncJSON} }
	err := rust.CheckMethods(c.Describe(),
		rust.Spec{Name: "dictionary.settings", Args: []rust.Arg{text("host_options"), value("action")}, Job: rust.JobAllowed},
		rust.Spec{Name: "dictionary.sync", Args: []rust.Arg{text("host_options"), text("account_directory"), value("action")}, Job: rust.JobAllowed},
		rust.Spec{Name: "dictionary_scel_text", Args: []rust.Arg{value("request")}, Job: rust.JobNever},
		rust.Spec{Name: "vocabulary.review", Args: []rust.Arg{text("host_options"), text("directory"), text("day"), value("action")}, Job: rust.JobNever},
		rust.Spec{Name: "settings.export_personal_vocabulary", Args: []rust.Arg{text("directory")}},
	)
	if err != nil {
		t.Fatal(err)
	}
}

func TestAnUnreadableHostOptionsDocumentIsAStorageFailure(t *testing.T) {
	c := bridgeClient(t)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	missing := filepath.Join(t.TempDir(), "runtime-options.json")
	err := c.Call(ctx, "dictionary.settings", map[string]any{"host_options": missing,
		"action": map[string]any{"operation": "list", "offset": 0, "limit": 100, "kind": "pinyin", "query": ""}}, nil)
	if !rust.IsCode(err, "storage") {
		t.Fatalf("list without host options = %v, want storage", err)
	}
	// Writes run as jobs, with the same answer.
	job, err := c.Start(ctx, "dictionary.settings", map[string]any{"host_options": missing, "action": map[string]any{"operation": "reset"}})
	if err != nil {
		t.Fatal(err)
	}
	if err := job.Wait(ctx, nil); !rust.IsCode(err, "storage") {
		t.Fatalf("reset without host options = %v, want storage", err)
	}
}

func TestABrokenCellDictionaryIsRefusedByCode(t *testing.T) {
	c := bridgeClient(t)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	err := c.Call(ctx, "dictionary_scel_text", map[string]string{"bytes_base64": "QBUAAA=="}, nil)
	var e *rust.Error
	if !errors.As(err, &e) || (e.Code != "dictionary_scel_malformed" && e.Code != "dictionary_scel_unsupported") {
		t.Fatalf("truncated cell dictionary = %v", err)
	}
	if err := c.Call(ctx, "dictionary_scel_text", map[string]string{"bytes_base64": "!"}, nil); !rust.IsCode(err, "dictionary_scel_invalid") {
		t.Fatalf("bad base64 = %v", err)
	}
}

func TestTheSyncKeepsItsStateInTheAccountDirectory(t *testing.T) {
	c := bridgeClient(t)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	dir := t.TempDir()
	options := filepath.Join(dir, "runtime-options.json")
	raw, _ := json.Marshal(map[string]any{})
	if err := os.WriteFile(options, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	err := c.Call(ctx, "dictionary.sync", map[string]any{"host_options": options, "account_directory": filepath.Join(dir, "account"),
		"action": map[string]any{"operation": "status"}}, nil)
	if !rust.IsCode(err, "invalid_dictionary_sync") {
		t.Fatalf("status with a document that is no HostOptions = %v", err)
	}
	err = c.Call(ctx, "dictionary.sync", map[string]any{"host_options": options, "account_directory": "account", "action": map[string]any{"operation": "status"}}, nil)
	if !rust.IsCode(err, rust.CodeInvalidParams) {
		t.Fatalf("relative account directory = %v", err)
	}
}
