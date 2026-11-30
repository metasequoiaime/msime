package resources_test

import (
	"os"
	"path/filepath"
	"testing"

	"msime/core/resources"
)

// readyBaseline is a baseline callback answering set.
func readyBaseline(set resources.ResourceSet) func() (resources.ResourceSet, bool) {
	return func() (resources.ResourceSet, bool) { return set, true }
}

// TestReadyResourcesNeedAnAbsoluteDocumentAndABaseline shows what runtime_resources_ready (crates/host-api/src/lib.rs:2087-2108) answers false for before it looks at a file: a document that is not an object, resources or preferences_directory missing, not a string or relative, and no baseline for the document's edition.
func TestReadyResourcesNeedAnAbsoluteDocumentAndABaseline(t *testing.T) {
	root := t.TempDir()
	directory := filepath.Join(root, "resources")
	state := filepath.Join(root, "state")
	if err := os.MkdirAll(directory, 0o700); err != nil {
		t.Fatal(err)
	}
	resourcesWrite(t, filepath.Join(directory, "msime-pinyin.db"), []byte("fixture"))
	baseline := readyBaseline(resourcesSpecification())
	if !resources.RuntimeResourcesReady(map[string]any{"resources": directory, "preferences_directory": state}, baseline) {
		t.Fatal("verified resources are not ready")
	}
	for name, document := range map[string]any{
		"not an object":         []any{directory, state},
		"no resources":          map[string]any{"preferences_directory": state},
		"no state":              map[string]any{"resources": directory},
		"resources not a text":  map[string]any{"resources": 7, "preferences_directory": state},
		"relative resources":    map[string]any{"resources": "resources", "preferences_directory": state},
		"relative state":        map[string]any{"resources": directory, "preferences_directory": "state"},
		"null preferences path": map[string]any{"resources": directory, "preferences_directory": nil},
	} {
		if resources.RuntimeResourcesReady(document, baseline) {
			t.Errorf("%s: ready", name)
		}
	}
	if resources.RuntimeResourcesReady(map[string]any{"resources": directory, "preferences_directory": state}, func() (resources.ResourceSet, bool) { return resources.ResourceSet{}, false }) {
		t.Error("ready without a baseline")
	}
}

// TestReadyResourcesVerifyTheBytesAndTrustAnEqualMarker is runtime_resources_ready_with (lib.rs:2110-2131): damaged bytes are not ready, a marker describing the directory as it is now is trusted without hashing, a symbolically linked state root is never ready, and the check writes no marker.
func TestReadyResourcesVerifyTheBytesAndTrustAnEqualMarker(t *testing.T) {
	root := t.TempDir()
	directory := filepath.Join(root, "resources")
	state := filepath.Join(root, "state")
	for _, d := range []string{directory, state} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	spec := resourcesSpecification()
	document := map[string]any{"resources": directory, "preferences_directory": state}
	marker := filepath.Join(state, "verified-resources.json")
	resourcesWrite(t, filepath.Join(directory, "msime-pinyin.db"), []byte("fixture"))
	if !resources.RuntimeResourcesReady(document, readyBaseline(spec)) {
		t.Fatal("verified resources are not ready")
	}
	if _, err := os.Lstat(marker); !os.IsNotExist(err) {
		t.Fatalf("the check wrote a marker: %v", err)
	}
	resourcesWrite(t, filepath.Join(directory, "msime-pinyin.db"), []byte("damaged"))
	if resources.RuntimeResourcesReady(document, readyBaseline(spec)) {
		t.Fatal("damaged resources are ready")
	}
	// A marker recording the directory as it is now stands for a verification that passed.
	resourcesWriteMarker(t, marker, resourcesDescribe(t, directory, spec))
	if !resources.RuntimeResourcesReady(document, readyBaseline(spec)) {
		t.Error("an equal marker was not trusted")
	}
	// The on-demand Japanese group absent from the directory is left out of what it must hold; the other files are hashed.
	resourcesWriteCore(t, directory)
	if !resources.RuntimeResourcesReady(document, readyBaseline(resourcesDesktopSpecification())) {
		t.Error("the shipped subset is not ready")
	}
	linked := filepath.Join(root, "linked")
	if err := os.Symlink(state, linked); err != nil {
		t.Fatal(err)
	}
	if resources.RuntimeResourcesReady(map[string]any{"resources": directory, "preferences_directory": linked}, readyBaseline(resourcesDesktopSpecification())) {
		t.Error("a symbolically linked state root is ready")
	}
}
