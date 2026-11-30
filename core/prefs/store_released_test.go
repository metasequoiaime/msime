package prefs

import (
	"path/filepath"
	"slices"
	"testing"
)

// The documents released versions wrote (crates/client-core/tests/fixtures/released-preferences, RELEASED_DOCUMENTS in preferences/tests.rs:10705-10731) and the bytes today's Rust writer puts on disk after loading each and changing one setting (shared/contracts/serde-bytes/preferences-<release>-saved*.json, made by crates/client-core/tests/serde_bytes_vectors.rs:613-642).

// storeTestReleases are the six released versions, in RELEASED_DOCUMENTS order.
var storeTestReleases = [...]string{"android-v0.6.0", "harmony-v0.3.0-beta", "ios-v0.52.0", "linux-v0.14.0", "macos-v0.55.0", "windows7-v0.3.0"}

type storeTestReleased struct {
	name     string
	document []byte
}

func storeTestReleasedDocuments(t *testing.T) []storeTestReleased {
	t.Helper()
	var documents []storeTestReleased
	for _, name := range storeTestReleases {
		documents = append(documents, storeTestReleased{name: name, document: storeTestRead(t, filepath.Join(storeTestRepoRoot, "crates/client-core/tests/fixtures/released-preferences", name+".json"))})
	}
	return documents
}

func TestStoreDocumentsWrittenByReleasedVersionsLoadAndSave(t *testing.T) {
	// rust: preferences/tests.rs::documents_written_by_released_versions_load_and_save
	for _, release := range storeTestReleasedDocuments(t) {
		store := NewPreferencesStore(t.TempDir())
		storeTestWrite(t, store.Path(), release.document)
		loaded, err := store.Load()
		if err != nil {
			t.Fatalf("%s: %v", release.name, err)
		}
		if err := loaded.Preferences.Validate(); err != nil {
			t.Errorf("%s: %v", release.name, err)
		}
		if !slices.Equal(loaded.Preferences.TouchTextEditButtonOrder, DefaultTextEditButtonOrder()) {
			t.Errorf("%s: order %v", release.name, loaded.Preferences.TouchTextEditButtonOrder)
		}
		if string(storeTestRead(t, store.Path())) != string(release.document) {
			t.Errorf("%s: the file changed on reading", release.name)
		}
		changed := loaded.Preferences
		changed.CandidatePageSize = 7
		saved := storeTestSave(t, store, loaded.Revision, changed)
		storeTestSameSnapshot(t, storeTestLoad(t, store), saved, release.name)
	}
}

func TestStoreReleasedDocumentsWithAnUnknownWubiProfileStillLoad(t *testing.T) {
	// rust: preferences/tests.rs::released_documents_with_an_unknown_wubi_profile_still_load
	for _, release := range storeTestReleasedDocuments(t) {
		store := NewPreferencesStore(t.TempDir())
		storeTestWrite(t, store.Path(), release.document)
		original, err := store.Load()
		if err != nil {
			t.Fatalf("%s: %v", release.name, err)
		}
		value := storeTestParse(t, release.document)
		preferences := storeTestObject(t, value, "preferences")
		preferences["wubi_profile"] = "wubi2030"
		preferences["scheme"] = "wubi"
		storeTestWrite(t, store.Path(), storeTestCompact(t, value))
		loaded, err := store.Load()
		if err != nil {
			t.Fatalf("%s: %v", release.name, err)
		}
		if err := loaded.Preferences.Validate(); err != nil {
			t.Errorf("%s: %v", release.name, err)
		}
		if loaded.Preferences.WubiProfile != Wubi86 {
			t.Errorf("%s: wubi profile %v", release.name, loaded.Preferences.WubiProfile)
		}
		sameScheme := loaded.Preferences
		sameScheme.Scheme = original.Preferences.Scheme
		storeTestSamePreferences(t, sameScheme, original.Preferences, release.name)
		saved := storeTestSave(t, store, loaded.Revision, loaded.Preferences)
		storeTestSameSnapshot(t, storeTestLoad(t, store), saved, release.name)
	}
}

func TestStoreReproducesTheSerdeBytesPreferencesVectors(t *testing.T) {
	// serde_bytes_vectors.rs:613-642: load each released document, set candidate_page_size to 7 and save; the file is preferences-<release>-saved.pretty.json byte for byte, and its compact form preferences-<release>-saved.json.
	vectors := filepath.Join(storeTestRepoRoot, "shared/contracts/serde-bytes")
	for _, release := range storeTestReleasedDocuments(t) {
		store := NewPreferencesStore(t.TempDir())
		storeTestWrite(t, store.Path(), release.document)
		loaded := storeTestLoad(t, store)
		changed := loaded.Preferences
		changed.CandidatePageSize = 7
		storeTestSave(t, store, loaded.Revision, changed)
		saved := storeTestRead(t, store.Path())
		if want := storeTestRead(t, filepath.Join(vectors, "preferences-"+release.name+"-saved.pretty.json")); string(saved) != string(want) {
			t.Errorf("%s: saved file differs from the Rust vector\n got %s\nwant %s", release.name, saved, want)
		}
		compact := storeTestCompact(t, storeTestParse(t, saved))
		if want := storeTestRead(t, filepath.Join(vectors, "preferences-"+release.name+"-saved.json")); string(compact) != string(want) {
			t.Errorf("%s: compact form differs from the Rust vector", release.name)
		}
	}
}
