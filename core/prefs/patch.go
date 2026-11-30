package prefs

import (
	"slices"
)

// A partial update of the preferences document in one locked transaction, reusing the full save's validation, migrations and atomic replacement: PreferencesStore::apply_patch, merge_preferences_patch and patch_replaces_path (crates/client-core/src/preferences/patch.rs:1-92).
//
// Persisted state: inventory entry preferences, <state_root>/preferences.json read and written through saveLocked under the exclusive lock of <state_root>/preferences.lock.

// ApplyPatch is PreferencesStore::apply_patch (patch.rs:9-55): patch, an object as sjson reads any, is merged into the document under the preferences lock as a JSON merge patch (patchMerge): null removes a member, an object merges recursively, anything else (an array included) replaces the member whole. Anything but an object is InvalidPatch, before the lock is taken. A different revision is Conflict.
//
// The merged preferences must declare exactly the unknown members the document had, with the same values: a patch can neither add a member this version does not know (a typo, nested or not) nor change or remove one a newer version wrote (InvalidPatch). A patch that replaces a list still holding elements a newer version wrote (fuzzy_pinyin.rules with a newer rule, say) with one that holds such elements again is InvalidPatch too; replacing it with known elements drops the newer ones, and the save then writes even when the known preferences did not change. The merged preferences must pass Validate, and are saved as Save saves them: unchanged content keeps the revision and the file.
func (s *PreferencesStore) ApplyPatch(expectedRevision uint64, patch any) (PreferencesSnapshot, error) {
	if _, ok := patch.(map[string]any); !ok {
		return PreferencesSnapshot{}, &PreferencesError{Kind: PreferencesInvalidPatch}
	}
	guard, err := s.lock()
	if err != nil {
		return PreferencesSnapshot{}, err
	}
	defer guard.Release()
	current, unknown, err := s.readLockedKeepingUnknown()
	if err != nil {
		return PreferencesSnapshot{}, err
	}
	if current.Revision != expectedRevision {
		return PreferencesSnapshot{}, &PreferencesError{Kind: PreferencesConflict}
	}
	document, err := DocumentForDisk(current.FormatVersion, current.Revision, current.Preferences)
	if err != nil {
		return PreferencesSnapshot{}, err
	}
	unknownRestore(document["preferences"], unknown)
	// The original stays apart from the tree the patch is merged into: the unknown members read from it share their values with it, and the merge changes objects in place.
	original := salvageClone(document["preferences"])
	if _, ok := original.(map[string]any); !ok {
		return PreferencesSnapshot{}, &PreferencesError{Kind: PreferencesInvalidPatch}
	}
	_, originalUnknown, err := unknownDeserializeKeeping[Preferences](original, nil)
	if err != nil {
		return PreferencesSnapshot{}, storeJSONError(err)
	}
	preferences := patchMerge(salvageClone(original), patch)
	next, patchedUnknown, err := unknownDeserializeKeeping[Preferences](preferences, nil)
	if err != nil {
		return PreferencesSnapshot{}, storeJSONError(err)
	}
	if !slices.EqualFunc(patchedUnknown, originalUnknown, patchSameUnknown) {
		return PreferencesSnapshot{}, &PreferencesError{Kind: PreferencesInvalidPatch}
	}
	for _, field := range unknownNewerListValues(preferences) {
		if patchReplacesPath(patch, field.path) {
			return PreferencesSnapshot{}, &PreferencesError{Kind: PreferencesInvalidPatch}
		}
	}
	if err := next.Validate(); err != nil {
		return PreferencesSnapshot{}, err
	}
	retained := make([]preferencesUnknownField, 0, len(unknown))
	for _, field := range unknown {
		if !field.elements || !patchReplacesPath(patch, field.path) {
			retained = append(retained, field)
		}
	}
	removedUnknown := len(retained) != len(unknown)
	return s.saveLocked(current, retained, expectedRevision, next, false, removedUnknown)
}

// patchSameUnknown is PartialEq of UnknownPreferenceField: the same path, value and kind.
func patchSameUnknown(a, b preferencesUnknownField) bool {
	return a.elements == b.elements && slices.Equal(a.path, b.path) && unknownValuesEqual(a.value, b.value)
}

// patchMerge is merge_preferences_patch (patch.rs:58-79), the JSON merge patch rule for objects, returning the merged target: a patch that is not an object replaces the target; otherwise a target that is not an object becomes an empty one, a null member removes the member, and any other member is merged into the target's member (a missing one starting as null). Objects of target are changed in place; values of patch are shared, never changed.
func patchMerge(target, patch any) any {
	changes, ok := patch.(map[string]any)
	if !ok {
		return patch
	}
	fields, ok := target.(map[string]any)
	if !ok {
		fields = map[string]any{}
	}
	for key, value := range changes {
		if value == nil {
			delete(fields, key)
			continue
		}
		fields[key] = patchMerge(fields[key], value)
	}
	return fields
}

// patchReplacesPath is patch_replaces_path (patch.rs:82-92): whether patch replaces the member at path whole (an array patch replaces the whole list, so a list element an older version does not know cannot be appended back): following path through patch, a node that is not an object replaces everything below it, a missing key leaves the member alone, and at the end anything but an object replaces it.
func patchReplacesPath(patch any, path []string) bool {
	node := patch
	for _, segment := range path {
		fields, ok := node.(map[string]any)
		if !ok {
			return true
		}
		next, ok := fields[segment]
		if !ok {
			return false
		}
		node = next
	}
	_, object := node.(map[string]any)
	return !object
}
