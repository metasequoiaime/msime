package prefs

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"msime/core/base/sjson"
	"msime/core/edition"
)

// The store tests of crates/client-core/src/preferences/tests.rs whose subject is load or save: persistence and the compare-and-swap, the unchanged-content shortcut, the sweep of abandoned staged writes, load_reusing, the first document, the newer scalar values read from disk and the Android traditional variant read. The migration tests are in migrate_test.go, the unknown members in unknown_test.go, the released documents and the serde-bytes vectors in store_released_test.go.

// storeTestRepoRoot is the repository root seen from core/prefs.
const storeTestRepoRoot = "../.."

// storeTestKind fails unless err is a PreferencesError of kind want.
func storeTestKind(t *testing.T, err error, want PreferencesErrorKind, context string) {
	t.Helper()
	if got := PreferencesErrorKindOf(err); err == nil || got != want {
		t.Errorf("%s: got %v (%v), want %v", context, got, err, want)
	}
}

// storeTestTree is serde_json::to_value of v: its encoding as a tree with serde_json's number types.
func storeTestTree(t *testing.T, v any) map[string]any {
	t.Helper()
	encoded, err := sjson.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	tree, err := preferencesExactTree(encoded)
	if err != nil {
		t.Fatal(err)
	}
	return tree.(map[string]any)
}

// storeTestParse is serde_json::from_slice::<Value>.
func storeTestParse(t *testing.T, data []byte) any {
	t.Helper()
	var value any
	if err := sjson.Unmarshal(data, &value); err != nil {
		t.Fatalf("parse %q: %v", data, err)
	}
	return value
}

// storeTestCompact is serde_json::to_vec.
func storeTestCompact(t *testing.T, v any) []byte {
	t.Helper()
	encoded, err := sjson.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return encoded
}

func storeTestWrite(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
}

func storeTestRead(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// storeTestMember is value[keys...] on a tree; nil when a key is missing.
func storeTestMember(value any, keys ...string) any {
	member, _ := unknownLookup(value, keys...)
	return member
}

// storeTestObject is a member that must be an object.
func storeTestObject(t *testing.T, value any, keys ...string) map[string]any {
	t.Helper()
	object, ok := storeTestMember(value, keys...).(map[string]any)
	if !ok {
		t.Fatalf("%v is not an object", keys)
	}
	return object
}

// storeTestFromTree is serde_json::from_value::<Preferences>.
func storeTestFromTree(tree any) (Preferences, error) {
	var preferences Preferences
	encoded, err := sjson.Marshal(tree)
	if err != nil {
		return preferences, err
	}
	err = sjson.Unmarshal(encoded, &preferences)
	return preferences, err
}

func storeTestMustFromTree(t *testing.T, tree any) Preferences {
	t.Helper()
	preferences, err := storeTestFromTree(tree)
	if err != nil {
		t.Fatal(err)
	}
	return preferences
}

func storeTestEncoded(t *testing.T, p Preferences) string {
	t.Helper()
	return string(storeTestCompact(t, p))
}

// storeTestSamePreferences is assert_eq! on two Preferences, compared on their encoding.
func storeTestSamePreferences(t *testing.T, got, want Preferences, context string) {
	t.Helper()
	if g, w := storeTestEncoded(t, got), storeTestEncoded(t, want); g != w {
		t.Errorf("%s: preferences differ\n got %s\nwant %s", context, g, w)
	}
}

// storeTestSameSnapshot is assert_eq! on two PreferencesSnapshots.
func storeTestSameSnapshot(t *testing.T, got, want PreferencesSnapshot, context string) {
	t.Helper()
	if got.FormatVersion != want.FormatVersion || got.Revision != want.Revision {
		t.Errorf("%s: snapshot %d/%d, want %d/%d", context, got.FormatVersion, got.Revision, want.FormatVersion, want.Revision)
	}
	storeTestSamePreferences(t, got.Preferences, want.Preferences, context)
}

// storeTestSameTree is assert_eq! on two serde_json::Values.
func storeTestSameTree(t *testing.T, got, want any, context string) {
	t.Helper()
	if !unknownValuesEqual(got, want) {
		t.Errorf("%s:\n got %s\nwant %s", context, storeTestCompact(t, got), storeTestCompact(t, want))
	}
}

func storeTestLoad(t *testing.T, s *PreferencesStore) PreferencesSnapshot {
	t.Helper()
	snapshot, err := s.Load()
	if err != nil {
		t.Fatal(err)
	}
	return snapshot
}

func storeTestSave(t *testing.T, s *PreferencesStore, revision uint64, preferences Preferences) PreferencesSnapshot {
	t.Helper()
	snapshot, err := s.Save(revision, preferences)
	if err != nil {
		t.Fatal(err)
	}
	return snapshot
}

// storeTestRestoreDefaults is PreferencesStore::restore_defaults (RestoreDefaults, recover.go), for the tests whose Rust original restores the defaults on the way.
func storeTestRestoreDefaults(t *testing.T, s *PreferencesStore, revision uint64) PreferencesSnapshot {
	t.Helper()
	restored, err := s.RestoreDefaults(revision)
	if err != nil {
		t.Fatal(err)
	}
	return restored
}

func TestStorePersistsAcrossInstancesAndRejectsStaleSave(t *testing.T) {
	// rust: preferences/tests.rs::persists_across_instances_and_rejects_stale_save
	dir := t.TempDir()
	first := NewPreferencesStore(dir)
	second := NewPreferencesStore(dir)
	preferences := DefaultPreferences()
	preferences.Learning = false
	saved := storeTestSave(t, first, 0, preferences)
	if saved.Revision != 1 {
		t.Fatalf("revision %d", saved.Revision)
	}
	storeTestSameSnapshot(t, storeTestLoad(t, second), saved, "second store")
	_, err := second.Save(0, DefaultPreferences())
	storeTestKind(t, err, PreferencesConflict, "stale save")
	storeTestSameSnapshot(t, storeTestLoad(t, first), saved, "after the stale save")
}

func TestStoreInvalidValuesDoNotChangeDisk(t *testing.T) {
	// rust: preferences/tests.rs::invalid_values_do_not_change_disk
	store := NewPreferencesStore(t.TempDir())
	initial := storeTestSave(t, store, 0, DefaultPreferences())
	for _, size := range []uint8{0, 11, 255} {
		preferences := DefaultPreferences()
		preferences.CandidatePageSize = size
		_, err := store.Save(1, preferences)
		storeTestKind(t, err, PreferencesInvalidPageSize, "page size")
	}
	storeTestSameSnapshot(t, storeTestLoad(t, store), initial, "after rejected saves")
}

func TestStoreMalformedAndFutureFormatDocumentsArePreserved(t *testing.T) {
	// rust: preferences/tests.rs::malformed_and_future_format_documents_are_preserved
	store := NewPreferencesStore(t.TempDir())
	future := DefaultPreferencesSnapshot()
	future.FormatVersion = 2
	for _, data := range [][]byte{[]byte("broken"), storeTestCompact(t, future)} {
		storeTestWrite(t, store.Path(), data)
		if _, err := store.Save(0, DefaultPreferences()); err == nil {
			t.Errorf("%s: saved", data)
		}
		if got := storeTestRead(t, store.Path()); string(got) != string(data) {
			t.Errorf("rewritten: %s", got)
		}
	}
	// A document that only holds a newer build's key saves as usual, and the key stays.
	storeTestWrite(t, store.Path(), []byte(`{"format_version":1,"revision":0,"preferences":{"scheme":"quanpin","candidate_page_size":5,"learning":true,"chinese_punctuation":true,"future_option":true}}`))
	storeTestSave(t, store, 0, DefaultPreferences())
	written := storeTestParse(t, storeTestRead(t, store.Path()))
	if storeTestMember(written, "preferences", "future_option") != true {
		t.Errorf("future_option not kept: %s", storeTestRead(t, store.Path()))
	}
}

func TestStoreConcurrentStoresHaveExactlyOneWinner(t *testing.T) {
	// rust: preferences/tests.rs::concurrent_stores_have_exactly_one_winner
	dir := t.TempDir()
	start := make(chan struct{})
	errs := make([]error, 8)
	var wait sync.WaitGroup
	for i := range errs {
		store := NewPreferencesStore(dir)
		wait.Go(func() {
			<-start
			_, errs[i] = store.Save(0, DefaultPreferences())
		})
	}
	close(start)
	wait.Wait()
	ok, conflicts := 0, 0
	for _, err := range errs {
		switch {
		case err == nil:
			ok++
		case PreferencesErrorKindOf(err) == PreferencesConflict:
			conflicts++
		default:
			t.Errorf("unexpected error %v", err)
		}
	}
	if ok != 1 || conflicts != 7 {
		t.Errorf("%d saves won and %d conflicted", ok, conflicts)
	}
}

func TestStoreSavingUnchangedPreferencesKeepsTheRevisionAndTheFile(t *testing.T) {
	// rust: preferences/tests.rs::saving_unchanged_preferences_keeps_the_revision_and_the_file
	dir := t.TempDir()
	store := NewPreferencesStore(dir)
	// The first save creates the document even though it holds only defaults.
	created := storeTestSave(t, store, 0, DefaultPreferences())
	if created.Revision != 1 {
		t.Fatalf("revision %d", created.Revision)
	}
	path := filepath.Join(dir, "preferences.json")
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	written := info.ModTime()
	again := storeTestSave(t, store, 1, DefaultPreferences())
	storeTestSameSnapshot(t, again, created, "unchanged save")
	if info, err := os.Stat(path); err != nil || !info.ModTime().Equal(written) {
		t.Errorf("the file was rewritten (%v)", err)
	}
	// A stale revision is still a conflict, unchanged content or not.
	_, err = store.Save(0, DefaultPreferences())
	storeTestKind(t, err, PreferencesConflict, "stale unchanged save")
	changed := DefaultPreferences()
	changed.UsageReporting = !changed.UsageReporting
	if got := storeTestSave(t, store, 1, changed); got.Revision != 2 {
		t.Errorf("revision %d", got.Revision)
	}
}

func TestStoreSavingClearsStagedWritesThatWereAbandoned(t *testing.T) {
	// The same Rust test as internal/docfile's port of saving_clears_staged_writes_that_were_abandoned (which carries its marker), run through PreferencesStore.Save.
	dir := t.TempDir()
	store := NewPreferencesStore(dir)
	storeTestSave(t, store, 0, DefaultPreferences())
	age := func(path string, seconds int) {
		when := time.Now().Add(-time.Duration(seconds) * time.Second)
		if err := os.Chtimes(path, when, when); err != nil {
			t.Fatal(err)
		}
	}
	abandoned := filepath.Join(dir, ".tmpAbandoned")
	storeTestWrite(t, abandoned, []byte("{}"))
	age(abandoned, 48*60*60)
	// A staged write from a moment ago may belong to something still running, the statistics document stages into this same directory under a lock of its own, so it is left alone.
	inFlight := filepath.Join(dir, ".tmpInFlight")
	storeTestWrite(t, inFlight, []byte("{}"))
	// Age alone is not the rule: a file that is not a staged write keeps its place however old it is, and so does a directory named like one.
	unrelated := filepath.Join(dir, "old-export.json")
	storeTestWrite(t, unrelated, []byte("{}"))
	age(unrelated, 48*60*60)
	namedLikeATemporary := filepath.Join(dir, ".tmpDirectory")
	if err := os.Mkdir(namedLikeATemporary, 0o700); err != nil {
		t.Fatal(err)
	}
	preferences := DefaultPreferences()
	preferences.CandidateFontSize = 20
	storeTestSave(t, store, 1, preferences)
	if _, err := os.Lstat(abandoned); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the abandoned staged write is still there (%v)", err)
	}
	if _, err := os.Lstat(inFlight); err != nil {
		t.Errorf("a staged write from a moment ago was removed: %v", err)
	}
	if _, err := os.Lstat(unrelated); err != nil {
		t.Errorf("an unrelated file was removed: %v", err)
	}
	if info, err := os.Lstat(namedLikeATemporary); err != nil || !info.IsDir() {
		t.Errorf("the directory was removed: %v", err)
	}
	if got := storeTestLoad(t, store).Preferences.CandidateFontSize; got != 20 {
		t.Errorf("font size %d", got)
	}
}

func TestStoreLoadReusingSkipsDecodingOnlyWhileTheDocumentBytesAreUnchanged(t *testing.T) {
	// rust: preferences/tests.rs::load_reusing_skips_decoding_only_while_the_document_bytes_are_unchanged
	store := NewPreferencesStore(t.TempDir())
	// Without a file every read takes the default snapshot again instead of the previous one.
	missing, err := store.LoadReusing(nil)
	if err != nil {
		t.Fatal(err)
	}
	storeTestSameSnapshot(t, missing.Snapshot, storeTestLoad(t, store), "missing")
	stale := &LoadedPreferences{Snapshot: DefaultPreferencesSnapshot()}
	stale.Snapshot.Revision = 99
	fromStale, err := store.LoadReusing(stale)
	if err != nil {
		t.Fatal(err)
	}
	storeTestSameSnapshot(t, fromStale.Snapshot, missing.Snapshot, "stale without bytes")

	preferences := DefaultPreferences()
	preferences.Learning = false
	saved := storeTestSave(t, store, 0, preferences)
	loaded, err := store.LoadReusing(missing)
	if err != nil {
		t.Fatal(err)
	}
	storeTestSameSnapshot(t, loaded.Snapshot, saved, "after the save")
	storeTestSameSnapshot(t, loaded.Snapshot, storeTestLoad(t, store), "against load")

	// Unchanged bytes hand back the snapshot passed in without decoding; a changed snapshot shows it was reused.
	marked := &LoadedPreferences{bytes: loaded.bytes, present: loaded.present, Snapshot: loaded.Snapshot}
	marked.Snapshot.Revision = 99
	reused, err := store.LoadReusing(marked)
	if err != nil {
		t.Fatal(err)
	}
	if reused.Snapshot.Revision != 99 {
		t.Errorf("revision %d, the snapshot was decoded again", reused.Snapshot.Revision)
	}

	// A changed file (a save, or a direct rewrite) is read again, and a damaged document fails as usual.
	resaved := storeTestSave(t, store, saved.Revision, DefaultPreferences())
	reloaded, err := store.LoadReusing(loaded)
	if err != nil {
		t.Fatal(err)
	}
	storeTestSameSnapshot(t, reloaded.Snapshot, resaved, "after the second save")
	// The reusing read shares the tolerant rules for newer values with the ordinary read.
	future := storeTestTree(t, resaved)
	order := storeTestObject(t, future, "preferences")
	order["touch_text_edit_button_order"] = append(order["touch_text_edit_button_order"].([]any), "future_action")
	storeTestWrite(t, store.Path(), storeTestCompact(t, future))
	reloaded, err = store.LoadReusing(reloaded)
	if err != nil {
		t.Fatal(err)
	}
	storeTestSameSnapshot(t, reloaded.Snapshot, storeTestLoad(t, store), "future action")
	storeTestWrite(t, store.Path(), []byte("broken"))
	if _, err := store.LoadReusing(reloaded); err == nil {
		t.Error("a broken document loaded")
	}
}

func TestStoreLoadReusingExposesUnknownKeyPathsOncePerDocumentRead(t *testing.T) {
	// rust: preferences/tests.rs::load_reusing_exposes_unknown_key_paths_once_per_document_read
	store := NewPreferencesStore(t.TempDir())
	document := storeTestTree(t, DefaultPreferencesSnapshot())
	storeTestObject(t, document, "preferences")["synthetic_unknown_preferences_path"] = "synthetic-value"
	storeTestWrite(t, store.Path(), storeTestCompact(t, document))
	loaded, err := store.LoadReusing(nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := loaded.TakeUnknownKeyPaths(); !slices.Equal(got, []string{"synthetic_unknown_preferences_path"}) {
		t.Errorf("unknown paths %q", got)
	}
	if got := loaded.TakeUnknownKeyPaths(); len(got) != 0 {
		t.Errorf("second take %q", got)
	}
	reused, err := store.LoadReusing(loaded)
	if err != nil {
		t.Fatal(err)
	}
	if len(reused.unknownKeyPaths) != 0 {
		t.Errorf("reused read reports %q again", reused.unknownKeyPaths)
	}
}

func TestStoreTraditionalVariantStoreReloadDoesNotKeepThePreviousDocumentVariant(t *testing.T) {
	// rust: preferences/tests.rs::traditional_variant_store_reload_does_not_keep_the_previous_document_variant
	// Rust checks the branch of the platform it runs on (FALLS_BACK_ON_READ is Android only); both branches are checked here.
	for _, fallsBack := range []bool{false, true} {
		store := NewPreferencesStore(t.TempDir())
		store.platform.traditionalVariantFallsBack = fallsBack
		for _, initial := range []string{"s2tw", "s2twp"} {
			for _, next := range []any{nil, "s2hk", uint64(1)} {
				document := storeTestParse(t, []byte(`{"format_version": 1, "revision": 7, "preferences": {"scheme": "quanpin", "learning": false, "chinese_punctuation": true, "traditional_chinese_output": true, "traditional_chinese_variant": "`+initial+`", "candidate_page_size": 7}}`))
				storeTestWrite(t, store.Path(), storeTestCompact(t, document))
				previous, err := store.LoadReusing(nil)
				if err != nil {
					t.Fatal(err)
				}
				want := TraditionalTaiwan
				if initial == "s2twp" {
					want = TraditionalTaiwanPhrases
				}
				if got := previous.Snapshot.Preferences.TraditionalChineseVariant; got != want {
					t.Errorf("%s: variant %v", initial, got)
				}
				document.(map[string]any)["revision"] = uint64(8)
				preferences := storeTestObject(t, document, "preferences")
				if next == nil {
					delete(preferences, "traditional_chinese_variant")
				} else {
					preferences["traditional_chinese_variant"] = next
				}
				data := storeTestCompact(t, document)
				storeTestWrite(t, store.Path(), data)
				loaded, err := store.LoadReusing(previous)
				context := initial + " then " + string(storeTestCompact(t, next))
				if fallsBack || next == nil {
					if err != nil {
						t.Fatalf("%s: %v", context, err)
					}
					got := loaded.Snapshot
					if got.Preferences.TraditionalChineseVariant != TraditionalStandard || got.Revision != 8 || !got.Preferences.TraditionalChineseOutput || got.Preferences.CandidatePageSize != 7 {
						t.Errorf("%s: read %s", context, storeTestCompact(t, got))
					}
					storeTestSameSnapshot(t, storeTestLoad(t, store), got, context)
				} else {
					if err == nil {
						t.Errorf("%s: loaded", context)
					}
					if _, err := store.Load(); err == nil {
						t.Errorf("%s: Load loaded", context)
					}
				}
				if got := storeTestRead(t, store.Path()); string(got) != string(data) {
					t.Errorf("%s: the file changed", context)
				}
			}
		}
	}
}

func TestStoreKoreanUnknownDiskLayoutFallsBackWithoutResettingOtherPreferences(t *testing.T) {
	// rust: preferences/tests.rs::korean_unknown_disk_layout_falls_back_without_resetting_other_preferences
	store := NewPreferencesStore(t.TempDir())
	document := storeTestTree(t, DefaultPreferencesSnapshot())
	preferences := storeTestObject(t, document, "preferences")
	preferences["korean"] = map[string]any{"layout": "future", "future_option": true}
	preferences["candidate_page_size"] = uint64(4)
	data := storeTestCompact(t, document)
	storeTestWrite(t, store.Path(), data)
	loaded := storeTestLoad(t, store)
	if loaded.Preferences.Korean.Layout != KoreanDubeolsik || loaded.Preferences.CandidatePageSize != 4 {
		t.Errorf("read %v, page size %d", loaded.Preferences.Korean.Layout, loaded.Preferences.CandidatePageSize)
	}
	if got := storeTestRead(t, store.Path()); string(got) != string(data) {
		t.Error("the file changed on reading")
	}
	storeTestSave(t, store, loaded.Revision, loaded.Preferences)
	saved := storeTestParse(t, storeTestRead(t, store.Path()))
	if storeTestMember(saved, "preferences", "korean", "future_option") != true {
		t.Errorf("future_option not kept: %s", storeTestRead(t, store.Path()))
	}
	if _, err := storeTestFromTree(preferences); err == nil {
		t.Error("a submission with the unknown layout was accepted")
	}
}

func TestStoreCantoneseUnknownDiskInputMethodFallsBackWithoutResettingOtherPreferences(t *testing.T) {
	// rust: preferences/tests.rs::cantonese_unknown_disk_input_method_falls_back_without_resetting_other_preferences
	store := NewPreferencesStore(t.TempDir())
	document := storeTestTree(t, DefaultPreferencesSnapshot())
	preferences := storeTestObject(t, document, "preferences")
	preferences["cantonese"] = map[string]any{"input_method": "future"}
	preferences["candidate_page_size"] = uint64(4)
	storeTestWrite(t, store.Path(), storeTestCompact(t, document))
	loaded := storeTestLoad(t, store)
	if loaded.Preferences.Cantonese.InputMethod != CantoneseJyutping || loaded.Preferences.CandidatePageSize != 4 {
		t.Errorf("read %v, page size %d", loaded.Preferences.Cantonese.InputMethod, loaded.Preferences.CandidatePageSize)
	}
	if _, err := storeTestFromTree(preferences); err == nil {
		t.Error("a submission with the unknown input method was accepted")
	}
}

func TestStoreFirstDocumentTellsAFreshInstallFromAnUpgrade(t *testing.T) {
	// rust: preferences/tests.rs::first_document_tells_a_fresh_install_from_an_upgrade
	legacy := NewTouchKeyboardSchemeSet(LegacyDefaultEnabledTouchKeyboardSchemes[:]...)
	chinese := NewTouchKeyboardSchemeSet(DefaultEnabledTouchKeyboardSchemes[:]...)
	names := func(schemes []TouchKeyboardScheme) []any {
		var list []any
		for _, scheme := range schemes {
			list = append(list, scheme.String())
		}
		return list
	}
	writtenList := func(store *PreferencesStore) any {
		return storeTestMember(storeTestParse(t, storeTestRead(t, store.Path())), "preferences", "touch_keyboard_schemes", "enabled")
	}
	prepare := func(dir string) {
		if err := os.MkdirAll(filepath.Join(dir, "user", "dictionaries"), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	writeFirst := func(store *PreferencesStore) PreferencesSnapshot {
		first, err := store.WriteFirstDocument()
		if err != nil {
			t.Fatal(err)
		}
		return first
	}

	// A fresh installation.
	fresh := t.TempDir()
	store := NewPreferencesStore(fresh)
	missing := storeTestLoad(t, store)
	if missing.Revision != 0 || missing.Preferences.TouchKeyboardSchemes.Enabled != chinese {
		t.Errorf("fresh: revision %d, schemes %v", missing.Revision, missing.Preferences.TouchKeyboardSchemes.Enabled.Schemes())
	}
	storeTestSamePreferences(t, missing.Preferences, DefaultPreferences(), "fresh")
	first := writeFirst(store)
	if first.Revision != 1 {
		t.Errorf("first revision %d", first.Revision)
	}
	storeTestSamePreferences(t, first.Preferences, DefaultPreferences(), "fresh first document")
	// The list is written even at its default, or reading it back would take it for an earlier version's document.
	storeTestSameTree(t, writtenList(store), names(DefaultEnabledTouchKeyboardSchemes[:]), "fresh written list")
	prepare(fresh)
	storeTestSameSnapshot(t, storeTestLoad(t, store), first, "fresh after preparing")
	storeTestSameSnapshot(t, writeFirst(store), first, "fresh second first document")

	// An upgrade from an earlier version that never saved.
	upgraded := t.TempDir()
	prepare(upgraded)
	store = NewPreferencesStore(upgraded)
	missing = storeTestLoad(t, store)
	if missing.Revision != 0 || missing.Preferences.TouchKeyboardSchemes.Enabled != legacy || missing.Preferences.TouchKeyboardSchemes.Selected != nil {
		t.Errorf("upgraded: revision %d, schemes %v", missing.Revision, missing.Preferences.TouchKeyboardSchemes.Enabled.Schemes())
	}
	// Only the touch schemes differ; everything else is the default.
	onlySchemes := missing.Preferences
	onlySchemes.TouchKeyboardSchemes = DefaultTouchKeyboardSchemePreferences()
	storeTestSamePreferences(t, onlySchemes, DefaultPreferences(), "upgraded")
	first = writeFirst(store)
	if first.Revision != 1 {
		t.Errorf("upgraded first revision %d", first.Revision)
	}
	storeTestSamePreferences(t, first.Preferences, missing.Preferences, "upgraded first document")
	storeTestSameTree(t, writtenList(store), names(LegacyDefaultEnabledTouchKeyboardSchemes[:]), "upgraded written list")
	storeTestSameSnapshot(t, storeTestLoad(t, store), first, "upgraded reload")

	// A user/dictionaries that links elsewhere does not count as prepared.
	if runtime.GOOS != "windows" {
		elsewhere := t.TempDir()
		linked := t.TempDir()
		if err := os.MkdirAll(filepath.Join(linked, "user"), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(elsewhere, filepath.Join(linked, "user", "dictionaries")); err != nil {
			t.Fatal(err)
		}
		if got := storeTestLoad(t, NewPreferencesStore(linked)).Preferences.TouchKeyboardSchemes.Enabled; got != chinese {
			t.Errorf("linked: schemes %v", got.Schemes())
		}
	}

	// Another edition upgrading also keeps the earlier default list, narrowed to the entries it offers: the pinyin edition never had Japanese and Korean.
	pinyin := edition.ByID("pinyin")
	if pinyin == nil {
		t.Fatal("no pinyin edition")
	}
	editionDir := t.TempDir()
	prepare(editionDir)
	store = NewPreferencesStoreForEdition(editionDir, pinyin)
	if got, want := storeTestLoad(t, store).Preferences.TouchKeyboardSchemes, TouchKeyboardSchemePreferencesLegacyForEdition(preferencesEditionOffers{pinyin}); !got.Equal(want) {
		t.Errorf("pinyin: %v, want %v", got.Enabled.Schemes(), want.Enabled.Schemes())
	}
	if got := TouchKeyboardSchemePreferencesLegacyForEdition(preferencesEditionOffers{edition.Full()}).Enabled; got != legacy {
		t.Errorf("full legacy %v", got.Schemes())
	}
}

func TestStorePreferencesErrorsAreTypedAtTheFileLayer(t *testing.T) {
	// The kinds Rust's PreferencesError gives the store's own failures: a document over the read limit, malformed JSON, a newer format.
	store := NewPreferencesStore(t.TempDir())
	storeTestWrite(t, store.Path(), []byte(strings.Repeat(" ", 1024*1024+1)))
	_, err := store.Load()
	storeTestKind(t, err, PreferencesDocumentTooLarge, "oversized")
	storeTestWrite(t, store.Path(), []byte("{"))
	_, err = store.Load()
	storeTestKind(t, err, PreferencesJSON, "malformed")
	future := storeTestTree(t, DefaultPreferencesSnapshot())
	future["format_version"] = uint64(2)
	storeTestWrite(t, store.Path(), storeTestCompact(t, future))
	_, err = store.Load()
	storeTestKind(t, err, PreferencesUnsupportedFormat, "format 2")
	delete(future, "revision")
	storeTestWrite(t, store.Path(), storeTestCompact(t, future))
	_, err = store.Load()
	storeTestKind(t, err, PreferencesJSON, "missing revision")
}
