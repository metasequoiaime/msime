//go:build bridge

package pluginruntime

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"msime/core/prefs"
	msimeengine "msime/engine-go"
)

func nativeRuntimeSession(t *testing.T) (*msimeengine.InputSession, string) {
	t.Helper()
	path := os.Getenv("MSIME_ENGINE_LIB")
	if path == "" {
		t.Fatal("MSIME_ENGINE_LIB must name the real Engine built with scripts")
	}
	library, err := msimeengine.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	previous, err := library.EnableScripts(true)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = library.EnableScripts(previous) })
	root := t.TempDir()
	resources := filepath.Join(root, "resources")
	if output, err := exec.Command("python3", filepath.Join("..", "..", "crates", "engine-capi", "tests", "fixture", "make_fixture.py"), resources).CombinedOutput(); err != nil {
		t.Fatalf("synthetic dictionary: %v %s", err, output)
	}
	paths := msimeengine.Paths{Resources: resources, UserData: filepath.Join(root, "user"), Cache: filepath.Join(root, "cache")}
	paths.Dictionaries, err = library.PrepareRuntime(paths, "synthetic")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = library.FlushLearning(0); _ = library.CloseDatabases() })
	document, err := json.Marshal(map[string]any{"api_version": 1, "paths": paths, "surface": "desktop", "statistics": false, "host": map[string]any{"keyboard_reranker": false}, "preferences": map[string]any{"doc": prefs.DefaultPreferencesSnapshot()}})
	if err != nil {
		t.Fatal(err)
	}
	session, err := library.NewInputSession(document)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := session.Close(); err != nil {
			t.Error(err)
		}
	})
	return session, root
}
