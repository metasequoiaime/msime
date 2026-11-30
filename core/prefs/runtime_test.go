package prefs

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
)

// The runtime read and try_load tests of crates/client-core/src/preferences/tests.rs: load_for_runtime on unreadable documents, every string setting with a future value, the lock-less read of a directory the process cannot write, and try_load.

// runtimeTestDocument is serde_json::to_vec of {"format_version", "revision", "preferences"}.
func runtimeTestDocument(t *testing.T, formatVersion, revision uint64, preferences any) []byte {
	t.Helper()
	return storeTestCompact(t, map[string]any{"format_version": formatVersion, "revision": revision, "preferences": preferences})
}

// runtimeTestWith is base with the member at keys replaced by value, on a deep copy.
func runtimeTestWith(base map[string]any, value any, keys ...string) map[string]any {
	document := salvageClone(base).(map[string]any)
	parent, _ := unknownLookup(document, keys[:len(keys)-1]...)
	parent.(map[string]any)[keys[len(keys)-1]] = value
	return document
}

func runtimeTestLoad(t *testing.T, s *PreferencesStore) RuntimePreferences {
	t.Helper()
	loaded, err := s.LoadForRuntime()
	if err != nil {
		t.Fatal(err)
	}
	return loaded
}

func TestRuntimeLoadKeepsTypingOnUnreadableDocuments(t *testing.T) {
	// rust: preferences/tests.rs::load_for_runtime_keeps_typing_on_unreadable_documents
	dir := t.TempDir()
	store := NewPreferencesStore(dir)

	// A readable document: what Load gives, no error.
	customized := DefaultPreferences()
	customized.Scheme = InputSchemeWubi
	saved := storeTestSave(t, store, 0, customized)
	loaded := runtimeTestLoad(t, store)
	if loaded.LoadError != nil {
		t.Fatalf("load error %v", loaded.LoadError)
	}
	storeTestSameSnapshot(t, loaded.Snapshot, saved, "readable")

	base := storeTestTree(t, customized)
	for _, c := range []struct {
		kind, notKept string
		data          []byte
	}{
		// A newer version's scalar enum value.
		{"future scheme", "candidate_layout", runtimeTestDocument(t, 1, 9, runtimeTestWith(base, "future_value", "candidate_layout"))},
		// A value this version's validation rejects (#9802 was one).
		{"out of range", "candidate_page_size", runtimeTestDocument(t, 1, 9, runtimeTestWith(base, uint64(99), "candidate_page_size"))},
	} {
		storeTestWrite(t, store.Path(), c.data)
		if _, err := store.Load(); err == nil {
			t.Errorf("%s: loaded", c.kind)
		}
		loaded := runtimeTestLoad(t, store)
		if loaded.LoadError == nil {
			t.Errorf("%s: no load error", c.kind)
		}
		if !slices.Equal(loaded.NotKept, []string{c.notKept}) {
			t.Errorf("%s: not kept %q", c.kind, loaded.NotKept)
		}
		if loaded.Snapshot.Revision != 9 {
			t.Errorf("%s: revision %d", c.kind, loaded.Snapshot.Revision)
		}
		if err := loaded.Snapshot.Preferences.Validate(); err != nil {
			t.Errorf("%s: %v", c.kind, err)
		}
		// The key that cannot be read takes its default; the rest (wubi here) stays.
		if loaded.Snapshot.Preferences.Scheme != InputSchemeWubi {
			t.Errorf("%s: scheme %v", c.kind, loaded.Snapshot.Preferences.Scheme)
		}
		// The file is untouched and saving is still refused, so no host can write it.
		if !bytes.Equal(storeTestRead(t, store.Path()), c.data) {
			t.Errorf("%s: the document changed", c.kind)
		}
		if _, err := store.Save(9, loaded.Snapshot.Preferences); err == nil {
			t.Errorf("%s: saved over an unreadable document", c.kind)
		}
		if !bytes.Equal(storeTestRead(t, store.Path()), c.data) {
			t.Errorf("%s: the document changed after the save", c.kind)
		}
	}

	// A newer document format: a key's meaning may have changed, so nothing is salvaged key by key; the revision is kept and the file untouched.
	newer := runtimeTestDocument(t, 2, 9, base)
	storeTestWrite(t, store.Path(), newer)
	loaded = runtimeTestLoad(t, store)
	storeTestKind(t, loaded.LoadError, PreferencesUnsupportedFormat, "newer format")
	if !slices.Equal(loaded.NotKept, []string{"*"}) || loaded.Snapshot.Revision != 9 {
		t.Errorf("newer format: not kept %q revision %d", loaded.NotKept, loaded.Snapshot.Revision)
	}
	storeTestSamePreferences(t, loaded.Snapshot.Preferences, DefaultPreferences(), "newer format")
	if !bytes.Equal(storeTestRead(t, store.Path()), newer) {
		t.Error("newer format: the document changed")
	}

	// Not JSON: the defaults at revision 0, the file untouched as well.
	notJSON := []byte(`{"format_version":1,`)
	storeTestWrite(t, store.Path(), notJSON)
	loaded = runtimeTestLoad(t, store)
	storeTestKind(t, loaded.LoadError, PreferencesJSON, "not JSON")
	if !slices.Equal(loaded.NotKept, []string{"*"}) || loaded.Snapshot.Revision != 0 {
		t.Errorf("not JSON: not kept %q revision %d", loaded.NotKept, loaded.Snapshot.Revision)
	}
	storeTestSamePreferences(t, loaded.Snapshot.Preferences, DefaultPreferences(), "not JSON")
	if !bytes.Equal(storeTestRead(t, store.Path()), notJSON) {
		t.Error("not JSON: the document changed")
	}

	// No file: what Load gives, and no file is created.
	if err := os.Remove(store.Path()); err != nil {
		t.Fatal(err)
	}
	loaded = runtimeTestLoad(t, store)
	if loaded.LoadError != nil || loaded.Snapshot.Revision != 0 {
		t.Errorf("missing: %v revision %d", loaded.LoadError, loaded.Snapshot.Revision)
	}
	if _, err := os.Stat(store.Path()); !os.IsNotExist(err) {
		t.Error("missing: a document was created")
	}
}

// runtimeTestStringPaths is string_pointers (tests.rs:11037-11053): the path (object keys and array indices) of every string in value.
func runtimeTestStringPaths(value any, path []any, found *[][]any) {
	switch value := value.(type) {
	case string:
		*found = append(*found, slices.Clone(path))
	case []any:
		for index, element := range value {
			runtimeTestStringPaths(element, append(slices.Clone(path), index), found)
		}
	case map[string]any:
		for _, key := range unknownSortedKeys(value) {
			runtimeTestStringPaths(value[key], append(slices.Clone(path), key), found)
		}
	}
}

// runtimeTestSet is *document.pointer_mut(path) = value.
func runtimeTestSet(document any, path []any, value any) {
	node := document
	for _, step := range path[:len(path)-1] {
		switch step := step.(type) {
		case string:
			node = node.(map[string]any)[step]
		case int:
			node = node.([]any)[step]
		}
	}
	switch last := path[len(path)-1].(type) {
	case string:
		node.(map[string]any)[last] = value
	case int:
		node.([]any)[last] = value
	}
}

func TestRuntimeEveryStringSettingWithAFutureValueStillRuns(t *testing.T) {
	// rust: preferences/tests.rs::every_string_setting_with_a_future_value_still_runs
	dir := t.TempDir()
	store := NewPreferencesStore(dir)
	base := storeTestTree(t, DefaultPreferencesSnapshot())
	var paths [][]any
	runtimeTestStringPaths(base["preferences"], []any{"preferences"}, &paths)
	if len(paths) <= 20 {
		t.Fatalf("only %d string settings", len(paths))
	}
	unreadable := 0
	for _, path := range paths {
		document := salvageClone(base)
		runtimeTestSet(document, path, "future_value")
		data := storeTestCompact(t, document)
		storeTestWrite(t, store.Path(), data)
		loaded, err := store.LoadForRuntime()
		if err != nil {
			t.Fatalf("%v: %v", path, err)
		}
		if err := loaded.Snapshot.Preferences.Validate(); err != nil {
			t.Errorf("%v: %v", path, err)
		}
		if loaded.LoadError != nil {
			unreadable++
		}
		if !bytes.Equal(storeTestRead(t, store.Path()), data) {
			t.Errorf("%v: the document changed", path)
		}
	}
	// Documents that cannot be read were covered, not only names that all read.
	if unreadable <= 10 {
		t.Errorf("only %d unreadable documents", unreadable)
	}
}

func TestRuntimePreferencesAreReadableFromADirectoryThatCannotBeWritten(t *testing.T) {
	// rust: preferences/tests.rs::preferences_are_readable_from_a_directory_that_cannot_be_written
	if runtime.GOOS == "windows" {
		// #[cfg(unix)] in Rust.
		return
	}
	root := t.TempDir()
	dir := filepath.Join(root, "MSIME")
	store := NewPreferencesStore(dir)
	preferences := DefaultPreferences()
	preferences.Learning = false
	saved := storeTestSave(t, store, 0, preferences)
	lock := filepath.Join(dir, "preferences.lock")
	set := func(path string, mode os.FileMode) {
		if err := os.Chmod(path, mode); err != nil {
			t.Fatal(err)
		}
	}
	set(lock, 0o444)
	set(dir, 0o555)
	t.Cleanup(func() {
		_ = os.Chmod(dir, 0o755)
		_ = os.Chmod(lock, 0o600)
	})
	// Running as root, the permission bits do not stop writes and this test observes nothing.
	probe, err := os.Create(filepath.Join(dir, "probe"))
	enforced := err != nil
	if probe != nil {
		probe.Close()
	}
	loaded, loadErr := store.Load()
	reused, reuseErr := store.LoadReusing(nil)
	forRuntime, runtimeErr := store.LoadForRuntime()
	_, saveErr := store.Save(saved.Revision, DefaultPreferences())
	set(dir, 0o755)
	set(lock, 0o600)
	if !enforced {
		return
	}
	if loadErr != nil {
		t.Fatalf("read: %v", loadErr)
	}
	storeTestSameSnapshot(t, loaded, saved, "read")
	if reuseErr != nil {
		t.Fatalf("reused read: %v", reuseErr)
	}
	storeTestSameSnapshot(t, reused.Snapshot, saved, "reused read")
	if runtimeErr != nil || forRuntime.LoadError != nil {
		t.Fatalf("runtime read: %v %v", runtimeErr, forRuntime.LoadError)
	}
	storeTestSameSnapshot(t, forRuntime.Snapshot, saved, "runtime read")
	if saveErr == nil {
		t.Error("saved into a read-only directory")
	}
	set(root, 0o555)
	missing, missingErr := NewPreferencesStore(filepath.Join(root, "absent")).Load()
	set(root, 0o755)
	if missingErr != nil || missing.Revision != 0 {
		t.Errorf("missing directory read: revision %d, error %v", missing.Revision, missingErr)
	}
}

func TestRuntimeReadingPreferencesWithoutWritingLeavesNoLockFile(t *testing.T) {
	// rust: preferences/tests.rs::reading_preferences_without_writing_leaves_no_lock_file
	root := t.TempDir()
	absent := filepath.Join(root, "absent")
	loaded, err := NewPreferencesStore(absent).LoadForRuntimeWithoutWriting()
	if err != nil || loaded.Snapshot.Revision != 0 {
		t.Fatalf("absent: %v revision %d", err, loaded.Snapshot.Revision)
	}
	if _, err := os.Stat(absent); !os.IsNotExist(err) {
		t.Error("the absent directory was created")
	}

	dir := filepath.Join(root, "MSIME")
	store := NewPreferencesStore(dir)
	saved := storeTestSave(t, store, 0, DefaultPreferences())
	lock := filepath.Join(dir, "preferences.lock")
	if err := os.Remove(lock); err != nil {
		t.Fatal(err)
	}
	loaded, err = store.LoadForRuntimeWithoutWriting()
	if err != nil || loaded.LoadError != nil {
		t.Fatalf("read: %v %v", err, loaded.LoadError)
	}
	storeTestSameSnapshot(t, loaded.Snapshot, saved, "read")
	if _, err := os.Stat(lock); !os.IsNotExist(err) {
		t.Error("the lock file was created")
	}
}

func TestRuntimeTryLoadDistinguishesBusyMissingAndCorrupt(t *testing.T) {
	// rust: preferences/tests.rs::try_load_distinguishes_busy_missing_and_corrupt
	dir := t.TempDir()
	store := NewPreferencesStore(dir)
	snapshot, ok, err := store.TryLoad()
	if err != nil || !ok {
		t.Fatalf("missing: %v %v", ok, err)
	}
	storeTestSameSnapshot(t, snapshot, DefaultPreferencesSnapshot(), "missing")
	guard, err := store.lock()
	if err != nil {
		t.Fatal(err)
	}
	if _, ok, err := store.TryLoad(); err != nil || ok {
		t.Errorf("busy: %v %v", ok, err)
	}
	guard.Release()
	saved := storeTestSave(t, store, 0, DefaultPreferences())
	snapshot, ok, err = store.TryLoad()
	if err != nil || !ok {
		t.Fatalf("saved: %v %v", ok, err)
	}
	storeTestSameSnapshot(t, snapshot, saved, "saved")
	storeTestWrite(t, store.Path(), []byte("broken"))
	if _, _, err := store.TryLoad(); err == nil {
		t.Error("loaded a broken document")
	}
	if got := storeTestRead(t, store.Path()); string(got) != "broken" {
		t.Errorf("document %q", got)
	}
}
