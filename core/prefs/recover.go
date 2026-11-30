package prefs

import (
	"math"
	"time"

	"msime/core/base/sjson"
	"msime/core/prefs/internal/docfile"
)

// Repairing a document the store cannot read and restoring the defaults: RecoveryOutcome and RecoveryScope (crates/client-core/src/preferences.rs:4346-4367), PreferencesStore::restore_defaults (:4935-4946), recover, recover_malformed and recover_within (:5042-5113). The verbatim backup is docfile.Store.WriteBackup (write_backup, :5115-5199); the salvage of the damaged document is salvagePreferences (salvage.go).
//
// Persisted state: inventory entries preferences (the replaced <state_root>/preferences.json, written through docfile.Store.Write under the exclusive lock of <state_root>/preferences.lock) and preferences-corrupt-backup (<state_root>/preferences.json.corrupt-YYYYMMDD-HHMMSS[-N], written by docfile.Store.WriteBackup under the same lock before the document is replaced).

// RecoveryOutcome is RecoveryOutcome (preferences.rs:4346-4358), what Recover did. Recovered false is NotNeeded: the document already loads or does not exist yet, Snapshot is what Load gives and nothing was written or backed up. Recovered true: the damaged document was copied verbatim to BackupPath and replaced by Snapshot; Salvaged reports whether at least one setting of the damaged document survived (false means the replacement is the defaults).
type RecoveryOutcome struct {
	Recovered  bool
	Snapshot   PreferencesSnapshot
	BackupPath string
	Salvaged   bool
}

// recoverScope is RecoveryScope (preferences.rs:4360-4367): which damaged documents a repair may rewrite.
type recoverScope uint8

const (
	// recoverUnreadable is anything the normal read rejects, other than a storage failure.
	recoverUnreadable recoverScope = iota
	// recoverMalformed is only bytes that are not well-formed JSON at all. A well-formed document the schema rejects may come from a newer build and is left alone.
	recoverMalformed
)

// RestoreDefaults is PreferencesStore::restore_defaults (preferences.rs:4935-4946), the "restore default settings" action: under one lock the current document is read and replaced by RestoredToDefaultsFor the store's edition (service credentials and fuzzy_pinyin.seeded kept), then saved by compare-and-swap against expectedRevision. A different revision is Conflict and nothing is written. The members this version does not know are not written back: the user asked for the whole document back at its defaults.
func (s *PreferencesStore) RestoreDefaults(expectedRevision uint64) (PreferencesSnapshot, error) {
	guard, err := s.lock()
	if err != nil {
		return PreferencesSnapshot{}, err
	}
	defer guard.Release()
	current, err := s.readLocked()
	if err != nil {
		return PreferencesSnapshot{}, err
	}
	restored := current.Preferences.RestoredToDefaultsFor(s.Edition())
	return s.saveLocked(current, nil, expectedRevision, restored, false, false)
}

// Recover is PreferencesStore::recover (preferences.rs:5042-5049): replace a document that Load rejects, keeping what can be kept.
//
// This is the counterpart of the source's SyncConfigWithInstalledTemplate repair of a config.toml that does not parse. The damaged bytes are first copied verbatim to preferences.json.corrupt-YYYYMMDD-HHMMSS (UTC) beside the document; if that copy cannot be written nothing else happens, so the original is never lost. Then every top-level setting the current schema accepts is carried over one at a time onto the defaults, and a section that fails as a whole is retried field by field, so credentials survive. Whatever still does not fit takes its default; members this version does not know are put back as a save puts them back.
//
// A missing or already loadable document is NotNeeded and nothing is written, so calling this twice, or racing another writer that already repaired the file, is harmless. Storage failures are returned unchanged and never lead to a rewrite. There is no compare-and-swap: the caller has no valid revision to offer, and the lock plus the re-check that the document is still unreadable cover the race.
func (s *PreferencesStore) Recover() (RecoveryOutcome, error) {
	return s.recoverWithin(recoverUnreadable, time.Now())
}

// RecoverMalformed is PreferencesStore::recover_malformed (preferences.rs:5051-5054): Recover, restricted to a document that is not well-formed JSON (truncated, empty, overwritten with other bytes). A well-formed document the schema rejects, a newer format_version say, returns the load error unchanged, because it is most likely a newer build's file and rewriting it behind the user's back would lose that build's settings. Input method hosts call this automatically; the explicit settings-page repair uses Recover.
func (s *PreferencesStore) RecoverMalformed() (RecoveryOutcome, error) {
	return s.recoverWithin(recoverMalformed, time.Now())
}

// recoverWithin is recover_within (preferences.rs:5056-5113); now names the backup and, when the damaged document holds no usable revision, gives the new one.
func (s *PreferencesStore) recoverWithin(scope recoverScope, now time.Time) (RecoveryOutcome, error) {
	guard, err := s.lock()
	if err != nil {
		return RecoveryOutcome{}, err
	}
	defer guard.Release()
	snapshot, failure := s.readLocked()
	if failure == nil {
		return RecoveryOutcome{Snapshot: snapshot}, nil
	}
	if PreferencesErrorKindOf(failure) == PreferencesIo {
		return RecoveryOutcome{}, failure
	}
	data, err := s.file.ReadExisting()
	if err != nil {
		return RecoveryOutcome{}, storeIOError(err)
	}
	// serde_json::from_slice::<Value>(..).ok(): parsed tells a document that is JSON null apart from bytes that are not JSON.
	var document any
	parsed := sjson.Unmarshal(data, &document) == nil
	if scope == recoverMalformed && parsed {
		return RecoveryOutcome{}, failure
	}
	backupPath, err := s.file.WriteBackup(data, now)
	if err != nil {
		return RecoveryOutcome{}, &PreferencesError{Kind: PreferencesIo, Err: err}
	}
	// Members and list elements this version does not know (most likely a newer version's) are put back as a save puts them back: the repair only replaces the values it cannot read and does not erase a newer version's settings on the way.
	preferences, salvaged, unknown := s.defaultPreferences(), false, []preferencesUnknownField(nil)
	if parsed {
		salvage, err := salvagePreferences(document, s.defaultPreferences(), s.platform)
		if err != nil {
			return RecoveryOutcome{}, err
		}
		preferences, salvaged, unknown = salvage.preferences, salvage.kept, salvage.unknown
	}
	// A repaired document cannot prove the earlier consent continued; the next ensure starts a new one from then.
	preferences.UsageReportingConsent = nil
	revision, ok := recoverRevisionOf(document)
	switch {
	case !parsed || !ok:
		// Hosts skip a document whose revision equals the one they last applied, so restarting at 1 could leave a running host on the pre-damage values. Seconds since the epoch are far above any revision a host counted up to and still leave the counter room to grow.
		revision = max(recoverUnixSeconds(now), 1)
	case revision == math.MaxUint64:
		return RecoveryOutcome{}, &PreferencesError{Kind: PreferencesRevisionExhausted}
	default:
		revision++
	}
	repaired := PreferencesSnapshot{FormatVersion: docfile.FormatVersion, Revision: revision, Preferences: preferences}
	contents, err := storeDocumentBytes(repaired, unknown)
	if err != nil {
		return RecoveryOutcome{}, err
	}
	if err := s.file.Write(contents); err != nil {
		return RecoveryOutcome{}, storeIOError(err)
	}
	return RecoveryOutcome{Recovered: true, Snapshot: repaired, BackupPath: backupPath, Salvaged: salvaged}, nil
}

// recoverRevisionOf is document.get("revision").and_then(Value::as_u64): the revision member of an object document when it is a non-negative integer that fits u64.
func recoverRevisionOf(document any) (uint64, bool) {
	object, ok := document.(map[string]any)
	if !ok {
		return 0, false
	}
	revision, ok := object["revision"].(uint64)
	return revision, ok
}

// recoverUnixSeconds is SystemTime::now().duration_since(UNIX_EPOCH).map(as_secs).unwrap_or(0): whole seconds since the epoch, 0 for a clock before it.
func recoverUnixSeconds(now time.Time) uint64 {
	seconds := now.Unix()
	if seconds < 0 {
		return 0
	}
	return uint64(seconds)
}
