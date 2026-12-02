package svc

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"msime/core/dictionary/snapshot"
	"msime/core/wire"
)

func TestSnapshotVersionUsesInjectedProcessor(t *testing.T) {
	c := wire.New(wire.Options{})
	defer c.Close()
	snapshotVersionRegister(c, &Deps{SnapshotProcessor: snapshotQueueProcessorFake{}})
	raw, err := c.Call(context.Background(), "snapshot_version", []byte(`{"resources":"/synthetic/resources","user_data":"/synthetic/user","cache":"/synthetic/cache","dictionaries":"/synthetic/dictionaries"}`))
	want := `{"ok":true,"value":{"generation":"legacy","version":"0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"}}`
	if err != nil || string(raw) != want {
		t.Fatalf("response = %s, err=%v", raw, err)
	}
}

func TestSnapshotVersionUsesStandaloneReaderWithoutProcessor(t *testing.T) {
	c := wire.New(wire.Options{})
	defer c.Close()
	snapshotVersionRegister(c, &Deps{SnapshotVersionReader: snapshotQueueProcessorFake{}})
	raw, err := c.Call(context.Background(), "snapshot_version", []byte(`{"resources":"/synthetic/resources","user_data":"/synthetic/user","cache":"/synthetic/cache","dictionaries":"/synthetic/dictionaries"}`))
	want := `{"ok":true,"value":{"generation":"legacy","version":"0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"}}`
	if err != nil || string(raw) != want {
		t.Fatalf("response = %s, err=%v", raw, err)
	}
}

func TestSnapshotVersionPathsAcceptsOlderOptions(t *testing.T) {
	root := t.TempDir()
	want := snapshot.VersionPaths{
		Resources:    filepath.Join(root, "resources"),
		UserData:     filepath.Join(root, "user"),
		Cache:        filepath.Join(root, "cache"),
		Dictionaries: filepath.Join(root, "dictionaries"),
	}
	options := map[string]any{
		"api_version": 1, "resources": want.Resources, "user_data": want.UserData,
		"cache": want.Cache, "dictionaries": want.Dictionaries, "preferences_directory": root,
	}
	for _, copy := range []any{
		dictionaryTestOptions(t)["preferences"],
		map[string]any{"candidate_page_size": "old", "retired_field": true},
		map[string]any{"retired_field": strings.Repeat("a", 70*1024)},
	} {
		options["preferences"] = copy
		if got, err := SnapshotVersionPaths(dictionaryTestJSON(t, options)); err != nil || got != want {
			t.Fatalf("paths = %+v, err = %v", got, err)
		}
	}
	delete(options, "preferences")
	if _, err := SnapshotVersionPaths(dictionaryTestJSON(t, options)); err == nil {
		t.Fatal("accepted options with no stored or copied preferences")
	}
	preferencesPath := filepath.Join(root, "preferences.json")
	const old = `{"format_version":1,"revision":3,"preferences":{"candidate_page_size":"old"}}`
	if err := os.WriteFile(preferencesPath, []byte(old), 0o600); err != nil {
		t.Fatal(err)
	}
	if got, err := SnapshotVersionPaths(dictionaryTestJSON(t, options)); err != nil || got != want {
		t.Fatalf("paths from stored preferences = %+v, err = %v", got, err)
	}
	if got, err := os.ReadFile(preferencesPath); err != nil || string(got) != old {
		t.Fatalf("stored preferences = %q, err = %v", got, err)
	}
	options["cache"] = "relative/cache"
	if _, err := SnapshotVersionPaths(dictionaryTestJSON(t, options)); err == nil {
		t.Fatal("accepted relative cache path")
	}
	options["cache"], options["unknown"] = want.Cache, true
	if _, err := SnapshotVersionPaths(dictionaryTestJSON(t, options)); err == nil {
		t.Fatal("accepted unknown host options field")
	}
}

func TestSnapshotVersionReportsUnavailableWithoutProcessor(t *testing.T) {
	runner := &snapshotQueueRustTestCaller{}
	c := wire.New(wire.Options{})
	defer c.Close()
	snapshotVersionRegister(c, &Deps{Rust: runner})
	raw, err := c.Call(context.Background(), "snapshot_version", []byte(`{"resources":"/synthetic"}`))
	if err != nil || string(raw) != `{"error":"snapshot version unavailable","ok":false}` || runner.called {
		t.Fatalf("response = %s, err=%v, called=%v", raw, err, runner.called)
	}
}

func TestSnapshotVersionRejectsInvalidJSON(t *testing.T) {
	c := wire.New(wire.Options{})
	defer c.Close()
	snapshotVersionRegister(c, &Deps{SnapshotProcessor: snapshotQueueProcessorFake{}})
	raw, err := c.Call(context.Background(), "snapshot_version", []byte(`{"resources":`))
	if err != nil || string(raw) != `{"error":"invalid snapshot buffer","ok":false}` {
		t.Fatalf("response = %s, err=%v", raw, err)
	}
}
