package prefs

import (
	"bytes"
	"fmt"
	"sync"
	"testing"
)

// The tests of crates/client-core/src/preferences/patch_tests.rs.

func patchTestApply(t *testing.T, s *PreferencesStore, revision uint64, patch any) PreferencesSnapshot {
	t.Helper()
	saved, err := s.ApplyPatch(revision, patch)
	if err != nil {
		t.Fatalf("patch %s: %v", storeTestCompact(t, patch), err)
	}
	return saved
}

// patchTestSeed writes the default snapshot at revision with edit applied to its preferences object, and returns the bytes written.
func patchTestSeed(t *testing.T, s *PreferencesStore, revision uint64, edit func(preferences map[string]any)) (map[string]any, []byte) {
	t.Helper()
	document := storeTestTree(t, DefaultPreferencesSnapshot())
	document["revision"] = revision
	edit(document["preferences"].(map[string]any))
	data := storeTestCompact(t, document)
	storeTestWrite(t, s.Path(), data)
	return document, data
}

func TestPatchMergesNestedFieldsAndReplacesArrays(t *testing.T) {
	// rust: preferences/patch_tests.rs::patch_merges_nested_fields_and_replaces_arrays
	store := NewPreferencesStore(t.TempDir())
	first := patchTestApply(t, store, 0, map[string]any{"quanpin": map[string]any{"autocorrect_neighbor": false}, "fuzzy_pinyin": map[string]any{"rules": []any{"z-zh", "n-l"}}})
	if first.Preferences.Quanpin.AutocorrectNeighbor || !first.Preferences.Quanpin.AutocorrectTransposition || len(first.Preferences.FuzzyPinyin.Rules.Rules()) != 2 {
		t.Errorf("first %+v %v", first.Preferences.Quanpin, first.Preferences.FuzzyPinyin.Rules.Rules())
	}
	second := patchTestApply(t, store, first.Revision, map[string]any{"fuzzy_pinyin": map[string]any{"rules": []any{"f-h"}}})
	if len(second.Preferences.FuzzyPinyin.Rules.Rules()) != 1 {
		t.Errorf("second rules %v", second.Preferences.FuzzyPinyin.Rules.Rules())
	}
	storeTestSameSnapshot(t, storeTestLoad(t, store), second, "reload")
}

func TestPatchNullRemovesAFieldAndRejectsInvalidDocuments(t *testing.T) {
	// rust: preferences/patch_tests.rs::patch_null_removes_a_field_and_rejects_invalid_documents
	store := NewPreferencesStore(t.TempDir())
	first := patchTestApply(t, store, 0, map[string]any{"caret_edit_suffix": true})
	reset := patchTestApply(t, store, first.Revision, map[string]any{"caret_edit_suffix": nil})
	if reset.Preferences.CaretEditSuffix != DefaultPreferences().CaretEditSuffix {
		t.Errorf("caret_edit_suffix %v", reset.Preferences.CaretEditSuffix)
	}
	data := storeTestRead(t, store.Path())
	for _, patch := range []any{
		map[string]any{"candidate_page_size": uint64(0)},
		map[string]any{"candidate_page_size": "invalid"},
		map[string]any{"fuzzy_pinyin": map[string]any{"rules": []any{"future-rule"}}},
		map[string]any{"synthetic_unknown": true},
		map[string]any{"candidate_page_size": nil},
		nil,
	} {
		if _, err := store.ApplyPatch(reset.Revision, patch); err == nil {
			t.Errorf("patch %s applied", storeTestCompact(t, patch))
		}
		if !bytes.Equal(storeTestRead(t, store.Path()), data) {
			t.Errorf("patch %s changed the document", storeTestCompact(t, patch))
		}
	}
}

func TestPatchConflictPreservesOtherWritesAndExistingUnknownFields(t *testing.T) {
	// rust: preferences/patch_tests.rs::patch_conflict_preserves_other_writes_and_existing_unknown_fields
	store := NewPreferencesStore(t.TempDir())
	document, _ := patchTestSeed(t, store, 4, func(preferences map[string]any) {
		preferences["multilingual_input"] = map[string]any{"enabled": true, "languages": []any{"chinese", "japanese"}, "future_policy": map[string]any{"synthetic": true}}
	})
	saved := patchTestApply(t, store, 4, map[string]any{"candidate_page_size": uint64(7)})
	_, err := store.ApplyPatch(4, map[string]any{"candidate_page_size": uint64(8)})
	storeTestKind(t, err, PreferencesConflict, "stale patch")
	storeTestSameSnapshot(t, storeTestLoad(t, store), saved, "reload")
	written := storeTestParse(t, storeTestRead(t, store.Path()))
	storeTestSameTree(t, storeTestMember(written, "preferences", "multilingual_input", "future_policy"), storeTestMember(document, "preferences", "multilingual_input", "future_policy"), "future_policy")
}

func TestPatchArrayReplacementRemovesFutureElementsEvenWhenKnownValuesMatch(t *testing.T) {
	// rust: preferences/patch_tests.rs::patch_array_replacement_removes_future_elements_even_when_known_values_match
	store := NewPreferencesStore(t.TempDir())
	patchTestSeed(t, store, 3, func(preferences map[string]any) {
		preferences["fuzzy_pinyin"].(map[string]any)["rules"] = []any{"z-zh", "future-rule"}
	})
	saved := patchTestApply(t, store, 3, map[string]any{"fuzzy_pinyin": map[string]any{"rules": []any{"z-zh"}}})
	if saved.Revision != 4 {
		t.Errorf("revision %d", saved.Revision)
	}
	written := storeTestParse(t, storeTestRead(t, store.Path()))
	storeTestSameTree(t, storeTestMember(written, "preferences", "fuzzy_pinyin", "rules"), []any{"z-zh"}, "rules")
}

func TestPatchRejectsNestedTyposAndChangesToExistingUnknownFields(t *testing.T) {
	// rust: preferences/patch_tests.rs::patch_rejects_nested_typos_and_changes_to_existing_unknown_fields
	store := NewPreferencesStore(t.TempDir())
	document, data := patchTestSeed(t, store, 4, func(preferences map[string]any) {
		preferences["quanpin"].(map[string]any)["synthetic_future"] = map[string]any{"enabled": true}
	})
	for _, patch := range []any{
		map[string]any{"quanpin": map[string]any{"synthetic_typo": false}},
		map[string]any{"quanpin": map[string]any{"synthetic_future": nil}},
		map[string]any{"quanpin": map[string]any{"synthetic_future": map[string]any{"enabled": false}}},
	} {
		_, err := store.ApplyPatch(4, patch)
		storeTestKind(t, err, PreferencesInvalidPatch, string(storeTestCompact(t, patch)))
		if !bytes.Equal(storeTestRead(t, store.Path()), data) {
			t.Errorf("patch %s changed the document", storeTestCompact(t, patch))
		}
	}
	saved := patchTestApply(t, store, 4, map[string]any{"quanpin": map[string]any{"autocorrect_neighbor": false}})
	if saved.Preferences.Quanpin.AutocorrectNeighbor {
		t.Error("autocorrect_neighbor stayed on")
	}
	written := storeTestParse(t, storeTestRead(t, store.Path()))
	storeTestSameTree(t, storeTestMember(written, "preferences", "quanpin", "synthetic_future"), storeTestMember(document, "preferences", "quanpin", "synthetic_future"), "synthetic_future")
}

func TestPatchNoOpPreservesRevisionAndFutureArrayElements(t *testing.T) {
	// rust: preferences/patch_tests.rs::patch_no_op_preserves_revision_and_future_array_elements
	store := NewPreferencesStore(t.TempDir())
	document, data := patchTestSeed(t, store, 3, func(preferences map[string]any) {
		preferences["fuzzy_pinyin"].(map[string]any)["rules"] = []any{"z-zh", "future-rule"}
	})
	saved := patchTestApply(t, store, 3, map[string]any{})
	if saved.Revision != 3 || !bytes.Equal(storeTestRead(t, store.Path()), data) {
		t.Errorf("empty patch: revision %d", saved.Revision)
	}
	patchTestApply(t, store, 3, map[string]any{"candidate_page_size": uint64(7)})
	written := storeTestParse(t, storeTestRead(t, store.Path()))
	storeTestSameTree(t, storeTestMember(written, "preferences", "fuzzy_pinyin", "rules"), storeTestMember(document, "preferences", "fuzzy_pinyin", "rules"), "rules")
}

func TestPatchConcurrentPatchesWithTheSameRevisionHaveOneWinner(t *testing.T) {
	// rust: preferences/patch_tests.rs::concurrent_patches_with_the_same_revision_have_one_winner
	dir := t.TempDir()
	store := NewPreferencesStore(dir)
	revision := patchTestApply(t, store, 0, map[string]any{}).Revision
	sizes := []uint64{7, 8}
	results := make([]PreferencesSnapshot, len(sizes))
	errs := make([]error, len(sizes))
	var start, done sync.WaitGroup
	start.Add(len(sizes))
	for index, size := range sizes {
		done.Add(1)
		go func() {
			defer done.Done()
			start.Done()
			start.Wait()
			results[index], errs[index] = NewPreferencesStore(dir).ApplyPatch(revision, map[string]any{"candidate_page_size": size})
		}()
	}
	done.Wait()
	winners, conflicts := 0, 0
	var winner PreferencesSnapshot
	for index, err := range errs {
		switch {
		case err == nil:
			winners++
			winner = results[index]
		case PreferencesErrorKindOf(err) == PreferencesConflict:
			conflicts++
		default:
			t.Errorf("patch %d: %v", index, err)
		}
	}
	if winners != 1 || conflicts != 1 {
		t.Fatalf("%d winners, %d conflicts", winners, conflicts)
	}
	storeTestSameSnapshot(t, storeTestLoad(t, store), winner, "reload")
	if winner.Revision != revision+1 {
		t.Errorf("revision %d", winner.Revision)
	}
}

func TestPatchMergeFollowsTheMergePatchRules(t *testing.T) {
	// merge_preferences_patch and patch_replaces_path (patch.rs:58-92) on small trees.
	target := map[string]any{"a": map[string]any{"b": uint64(1), "c": uint64(2)}, "d": []any{uint64(1)}, "e": "x"}
	merged := patchMerge(target, map[string]any{"a": map[string]any{"b": nil, "f": map[string]any{"g": nil, "h": true}}, "d": []any{}, "e": map[string]any{"i": nil}, "j": uint64(3)})
	want := map[string]any{"a": map[string]any{"c": uint64(2), "f": map[string]any{"h": true}}, "d": []any{}, "e": map[string]any{}, "j": uint64(3)}
	storeTestSameTree(t, merged, want, "merge")
	if got := patchMerge(target, []any{uint64(1)}); fmt.Sprint(got) != "[1]" {
		t.Errorf("a non-object patch replaces the target: %v", got)
	}
	for _, c := range []struct {
		patch any
		path  []string
		want  bool
	}{
		{map[string]any{"fuzzy_pinyin": map[string]any{"rules": []any{}}}, []string{"fuzzy_pinyin", "rules"}, true},
		{map[string]any{"fuzzy_pinyin": map[string]any{"enabled": true}}, []string{"fuzzy_pinyin", "rules"}, false},
		{map[string]any{"fuzzy_pinyin": true}, []string{"fuzzy_pinyin", "rules"}, true},
		{map[string]any{"fuzzy_pinyin": map[string]any{"rules": map[string]any{}}}, []string{"fuzzy_pinyin", "rules"}, false},
		{map[string]any{}, []string{"fuzzy_pinyin", "rules"}, false},
	} {
		if got := patchReplacesPath(c.patch, c.path); got != c.want {
			t.Errorf("%s replaces %v: %v", storeTestCompact(t, c.patch), c.path, got)
		}
	}
}
