package resources_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"msime/core/base/sjson"
	"msime/core/edition"
	"msime/core/resources"
)

// TestSelectedResourcesAreTheActiveValidSelection is host-api's dictionary_updates::selected_resources over client-providers' selected and directory (crates/host-api/src/dictionary_updates.rs:265-273, crates/client-providers/src/dictionary_updates.rs:307-312, :422-429): the active selection valid for the baseline names <canonical state>/dictionary-updates/generations/<desktop generation> and its desktop set; nothing without a record, for another edition's baseline, for a stale record, with only a previous selection, or below a symbolically linked state root.
func TestSelectedResourcesAreTheActiveValidSelection(t *testing.T) {
	root := t.TempDir()
	state := filepath.Join(root, "state")
	full := edition.Full()
	baseline, err := full.ResourceSet()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(state, 0o700); err != nil {
		t.Fatal(err)
	}
	if _, _, ok := resources.SelectedResources(state, baseline); ok {
		t.Fatal("selected without an update record")
	}
	bundled := filepath.Join(root, "bundle", "resources")
	languagedictsRecordUpdate(t, state, full, bundled)
	directory, set, ok := resources.SelectedResources(state, baseline)
	if !ok {
		t.Fatal("the active selection is not selected")
	}
	generation, err := set.Generation()
	if err != nil {
		t.Fatal(err)
	}
	canonical, err := filepath.EvalSymlinks(state)
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(canonical, "dictionary-updates", "generations", generation); directory != want {
		t.Errorf("directory %q, want %q", directory, want)
	}
	if !slices.Equal(resourcesNames(set), resourcesNames(baseline)) {
		t.Errorf("desktop files %v, baseline %v", resourcesNames(set), resourcesNames(baseline))
	}
	if wubi, err := edition.ByID("wubi").ResourceSet(); err != nil {
		t.Fatal(err)
	} else if _, _, ok := resources.SelectedResources(state, wubi); ok {
		t.Error("the wubi baseline accepted the full record")
	}
	linked := filepath.Join(root, "linked")
	if err := os.Symlink(state, linked); err != nil {
		t.Fatal(err)
	}
	if _, _, ok := resources.SelectedResources(linked, baseline); ok {
		t.Error("selected below a symbolically linked state root")
	}
	installed := filepath.Join(state, "dictionary-updates", "installed.json")
	data, err := os.ReadFile(installed)
	if err != nil {
		t.Fatal(err)
	}
	selectedRewrite := func(change func(map[string]any)) {
		t.Helper()
		copied := map[string]any{}
		if err := sjson.Unmarshal(data, &copied); err != nil {
			t.Fatal(err)
		}
		change(copied)
		encoded, err := sjson.Marshal(copied)
		if err != nil {
			t.Fatal(err)
		}
		languagedictsWrite(t, installed, encoded)
	}
	selectedRewrite(func(r map[string]any) { r["previous"], r["active"] = r["active"], nil })
	if _, _, ok := resources.SelectedResources(state, baseline); ok {
		t.Error("a previous selection was selected")
	}
	if actual, ok := resources.DictionarySetForDirectory(state, baseline, directory); !ok {
		t.Fatal("the running session's previous selection was lost")
	} else if actualGeneration, err := actual.Generation(); err != nil || actualGeneration != generation {
		t.Fatalf("previous generation = %q, err = %v, want %q", actualGeneration, err, generation)
	}
	var installedRecord map[string]any
	if err := sjson.Unmarshal(data, &installedRecord); err != nil {
		t.Fatal(err)
	}
	history, err := sjson.Marshal(installedRecord["active"])
	if err != nil {
		t.Fatal(err)
	}
	languagedictsWrite(t, directory+".json", history)
	selectedRewrite(func(r map[string]any) { r["active"], r["previous"] = nil, nil })
	if actual, ok := resources.DictionarySetForDirectory(state, baseline, directory); !ok {
		t.Fatal("the running session's recorded generation was lost")
	} else if actualGeneration, err := actual.Generation(); err != nil || actualGeneration != generation {
		t.Fatalf("historical generation = %q, err = %v, want %q", actualGeneration, err, generation)
	}
	if _, ok := resources.DictionarySetForDirectory(state, baseline, filepath.Join(root, generation)); ok {
		t.Error("accepted a generation with the same name outside the installed directory")
	}
	selectedRewrite(func(r map[string]any) {
		r["active"].(map[string]any)["baseline_generation"] = strings.Repeat("0", 64)
	})
	if _, _, ok := resources.SelectedResources(state, baseline); ok {
		t.Error("a stale selection was selected")
	}
	// A generation directory that is a symbolic link is refused.
	selectedRewrite(func(map[string]any) {})
	if _, _, ok := resources.SelectedResources(state, baseline); !ok {
		t.Fatal("the rewritten record is not selected")
	}
	if err := os.MkdirAll(filepath.Join(state, "dictionary-updates", "generations"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(root, directory); err != nil {
		t.Fatal(err)
	}
	if _, _, ok := resources.SelectedResources(state, baseline); ok {
		t.Error("a symbolically linked generation was selected")
	}
}
