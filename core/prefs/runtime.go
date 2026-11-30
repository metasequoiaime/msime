package prefs

import (
	"errors"

	"msime/core/base/sjson"
	"msime/core/prefs/internal/docfile"
)

// Reading the preferences for the input runtime and without waiting: RuntimePreferences (crates/client-core/src/preferences.rs:4336-4344), PreferencesStore::load_for_runtime, load_for_runtime_without_writing and runtime_preferences (:4700-4768), and try_load (:4770-4778). None of them writes the document.
//
// Persisted state: inventory entry preferences, read only: <state_root>/preferences.json under the lock-less read lock (LoadForRuntime), no lock (LoadForRuntimeWithoutWriting) or the try-exclusive lock (TryLoad) of <state_root>/preferences.lock.

// RuntimePreferences is RuntimePreferences (preferences.rs:4336-4344), what LoadForRuntime reads.
type RuntimePreferences struct {
	Snapshot PreferencesSnapshot
	// LoadError is why the strict read failed. When it is set, Snapshot holds the preferences salvaged in memory from the document, the file on disk is untouched, and the host should report it through its diagnostics.
	LoadError error
	// NotKept are the top-level settings keys the document holds that could not be kept whole (the whole section took its default, or only some of its fields were kept), sorted; empty while LoadError is nil, ["*"] when nothing of the document could be used (not JSON, a newer document format). Key names only, never values: diagnostics must not carry what the user typed.
	NotKept []string
}

// LoadForRuntime is PreferencesStore::load_for_runtime (preferences.rs:4700-4716), how the input runtime (preparing a host, building a session) reads the preferences: what Load gives when it can; when it cannot and the failure is not a storage failure, the user must still be able to type, so the settings this version accepts are salvaged from the document in memory, the rest take the store's edition's defaults, and the reason is handed over with them.
//
// A single key a document fails on (a newer version's value, an older version's value this version checks more strictly, damaged bytes) makes the whole document unreadable; hosts used to treat that as a failed preparation, and the iOS keyboard, HarmonyOS and the Windows server could not type at all (#9802). The unreadable file is still not rewritten nor replaced with defaults, for the reason RecoverMalformed gives: it most likely comes from a newer version, and a silent rewrite would lose that version's settings. The downgrade happens only in memory: any later save reads strictly again under the lock (Save), so a document that cannot be read cannot be written either, and the settings page still gets the error from Load and lets the user decide on a repair (Recover).
//
// The salvaged snapshot keeps the document's revision (0 when it cannot be read): once a repair or a newer version rewrites the file the revision advances and hosts read again as usual. A document whose format_version is not 1 takes the defaults whole rather than key by key: a newer format may have changed what a key means, and applying it with the v1 meaning would quietly do the wrong thing.
func (s *PreferencesStore) LoadForRuntime() (RuntimePreferences, error) {
	guard, err := s.readLock()
	if err != nil {
		return RuntimePreferences{}, err
	}
	defer guard.Release()
	return s.runtimePreferences()
}

// LoadForRuntimeWithoutWriting is PreferencesStore::load_for_runtime_without_writing (preferences.rs:4718-4721): LoadForRuntime without the lock and without creating the directory or the lock file, for a host that knows it cannot write the directory (the iOS keyboard's App Group without full access, #10945), which must leave nothing behind in it. Without the lock the read still sees one complete document, since writers only rename complete files into place. A missing directory or document reads as the store's edition's defaults.
func (s *PreferencesStore) LoadForRuntimeWithoutWriting() (RuntimePreferences, error) {
	return s.runtimePreferences()
}

// runtimePreferences is runtime_preferences (preferences.rs:4723-4768), the body of LoadForRuntime; the caller decides about the lock.
func (s *PreferencesStore) runtimePreferences() (RuntimePreferences, error) {
	snapshot, failure := s.readLocked()
	if failure == nil {
		return RuntimePreferences{Snapshot: snapshot, NotKept: []string{}}, nil
	}
	if PreferencesErrorKindOf(failure) == PreferencesIo {
		return RuntimePreferences{}, failure
	}
	// serde_json::from_slice::<Value>(..).ok(), None also for a document above the read limit: parsed tells a document that is JSON null apart from one that could not be used.
	var document any
	parsed := false
	data, err := s.file.ReadExisting()
	switch {
	case errors.Is(err, docfile.ErrDocumentTooLarge):
	case err != nil:
		return RuntimePreferences{}, storeIOError(err)
	default:
		parsed = sjson.Unmarshal(data, &document) == nil
	}
	revision := uint64(0)
	if parsed {
		revision, _ = recoverRevisionOf(document)
		if version, present := runtimeMember(document, "format_version"); present {
			if number, ok := version.(uint64); !ok || number != 1 {
				parsed = false
			}
		}
	}
	preferences, notKept := s.defaultPreferences(), []string{"*"}
	if parsed {
		preferences, notKept, err = salvageFrom(document, s.defaultPreferences(), s.platform)
		if err != nil {
			return RuntimePreferences{}, err
		}
	}
	s.installNetworkPreferences(preferences.Network)
	return RuntimePreferences{
		Snapshot:  PreferencesSnapshot{FormatVersion: docfile.FormatVersion, Revision: revision, Preferences: preferences},
		LoadError: failure,
		NotKept:   notKept,
	}, nil
}

// runtimeMember is value.get(key): the member of an object, absent for anything else.
func runtimeMember(value any, key string) (any, bool) {
	object, ok := value.(map[string]any)
	if !ok {
		return nil, false
	}
	member, ok := object[key]
	return member, ok
}

// TryLoad is PreferencesStore::try_load (preferences.rs:4770-4778): Load under the exclusive lock taken without waiting; ok false means the lock is busy and the caller should retry later rather than use defaults. File operations may still block on storage. Validation is Load's.
func (s *PreferencesStore) TryLoad() (snapshot PreferencesSnapshot, ok bool, err error) {
	guard, err := s.file.TryLock()
	if err != nil {
		return PreferencesSnapshot{}, false, storeIOError(err)
	}
	if guard == nil {
		return PreferencesSnapshot{}, false, nil
	}
	defer guard.Release()
	snapshot, err = s.readLocked()
	if err != nil {
		return PreferencesSnapshot{}, false, err
	}
	return snapshot, true, nil
}
