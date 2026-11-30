package prefs

import (
	"bytes"
	"errors"
	"math"
	"os"
	"slices"
	"strings"
	"time"

	"msime/core/base/pathtrust"
	"msime/core/base/serde"
	"msime/core/base/sjson"
	"msime/core/edition"
	"msime/core/prefs/internal/docfile"
)

// The preferences store: crates/client-core/src/preferences.rs PreferencesSnapshot (:4160-4186), LoadedPreferences (:4369-4383) and PreferencesStore (:4391-4472, :4526-4612, :4679-4710, :4803-4823, :4948-5040): reading preferences.json with every read migration and the members this version does not know, and the compare-and-swap save that writes them back. The file layer (paths, locks, bounded read, atomic replacement) is internal/docfile; recovery, the runtime salvage, try_load, restore_defaults, the Android key layout migration and the reporting consent entry points build on readLockedKeepingUnknown and saveLocked.
//
// Persisted state: inventory entry preferences (shared/contracts/persisted-state/inventory.json): <state_root>/preferences.json under the exclusive or lock-less read lock of <state_root>/preferences.lock, written only by saveLocked through docfile.Store.Write.

// PreferencesSnapshot is PreferencesSnapshot (preferences.rs:4160-4166), #[serde(deny_unknown_fields)]: the document's envelope and the preferences it holds. Revision 0 means there is no document yet.
type PreferencesSnapshot struct {
	FormatVersion uint32      `json:"format_version"`
	Revision      uint64      `json:"revision"`
	Preferences   Preferences `json:"preferences"`
}

// DefaultPreferencesSnapshot is PreferencesSnapshot::default (preferences.rs:4168-4176): format 1, revision 0, DefaultPreferences.
func DefaultPreferencesSnapshot() PreferencesSnapshot {
	return PreferencesSnapshot{FormatVersion: docfile.FormatVersion, Preferences: DefaultPreferences()}
}

// PreferencesSnapshotForEdition is PreferencesSnapshot::for_edition (preferences.rs:4178-4185): what the edition reads while there is no document, revision 0 with PreferencesForEdition.
func PreferencesSnapshotForEdition(e *edition.Edition) PreferencesSnapshot {
	return PreferencesSnapshot{FormatVersion: docfile.FormatVersion, Preferences: PreferencesForEdition(e)}
}

// UnmarshalJSON reads the envelope as the derived Deserialize does with deny_unknown_fields: all three members required, no other member, then the preferences as Preferences.UnmarshalJSON reads them. A format_version other than 1 is read as it is; the store rejects it.
func (s *PreferencesSnapshot) UnmarshalJSON(data []byte) error {
	envelope, err := docfile.DecodeEnvelope(data)
	if err != nil {
		return err
	}
	var preferences Preferences
	if err := sjson.Unmarshal(envelope.Preferences, &preferences); err != nil {
		return err
	}
	*s = PreferencesSnapshot{FormatVersion: envelope.FormatVersion, Revision: envelope.Revision, Preferences: preferences}
	return nil
}

// LoadedPreferences is LoadedPreferences (preferences.rs:4369-4383), what LoadReusing reads: the snapshot and the document bytes it was read from (none while there is no document), and the unknown key paths found when they were decoded.
type LoadedPreferences struct {
	bytes           []byte
	present         bool
	Snapshot        PreferencesSnapshot
	unknownKeyPaths []string
}

// TakeUnknownKeyPaths is LoadedPreferences::take_unknown_key_paths (preferences.rs:4377-4382): the paths of the members this version does not know that this read found, joined with dots, sorted and without duplicates, handed over once; the next call returns nothing. Paths hold only key names, never values, so credentials and what the user typed stay out of logs.
func (l *LoadedPreferences) TakeUnknownKeyPaths() []string {
	paths := l.unknownKeyPaths
	l.unknownKeyPaths = nil
	return paths
}

// PreferencesStore is PreferencesStore (preferences.rs:4391-4396): the preferences of one state directory. The edition is the one it was made for, else the one recorded in the directory, else full; it decides only the defaults read while there is no document and those a repair falls back on.
type PreferencesStore struct {
	file           *docfile.Store
	edition        *edition.Edition
	platform       migratePlatform
	installNetwork func(NetworkPreferences)
}

// NewPreferencesStore is PreferencesStore::new (preferences.rs:4399-4405): the store of directory, its edition taken from the directory's edition record (core/edition RecordedIn). The full edition writes no record, so a full state directory behaves as before editions existed.
func NewPreferencesStore(directory string) *PreferencesStore {
	return &PreferencesStore{file: docfile.New(directory), platform: migrateThisPlatform()}
}

// NewPreferencesStoreForEdition is PreferencesStore::for_edition (preferences.rs:4407-4416): the store of directory for e, whatever the directory records.
func NewPreferencesStoreForEdition(directory string, e *edition.Edition) *PreferencesStore {
	return &PreferencesStore{file: docfile.New(directory), edition: e, platform: migrateThisPlatform()}
}

// Edition is PreferencesStore::edition (preferences.rs:4418-4423): the edition the store was made for, else the one recorded in its directory, else full.
func (s *PreferencesStore) Edition() *edition.Edition {
	if s.edition != nil {
		return s.edition
	}
	if recorded := edition.RecordedIn(s.file.Directory()); recorded != nil {
		return recorded
	}
	return edition.Full()
}

// Directory is PreferencesStore::directory (preferences.rs:4470-4473): the directory holding preferences.json, its lock and any backups a repair wrote.
func (s *PreferencesStore) Directory() string {
	return s.file.Directory()
}

// Path is PreferencesStore::path (preferences.rs:4526-4528): <directory>/preferences.json.
func (s *PreferencesStore) Path() string {
	return s.file.Path()
}

// missingDocument is missing_document (preferences.rs:4425-4441): the snapshot read while there is no document, the edition's defaults at revision 0. A directory a host prepared before (storePreparedBefore) without a document was installed by an earlier version whose user never saved: the touch keyboard schemes keep that version's default list, so the keyboard does not change on upgrade. Only a fresh installation gets today's list; preparing the host writes the result as the first document (WriteFirstDocument), and from then on the file decides.
func (s *PreferencesStore) missingDocument() PreferencesSnapshot {
	e := s.Edition()
	snapshot := DefaultPreferencesSnapshot()
	if !e.IsFull() {
		snapshot = PreferencesSnapshotForEdition(e)
	}
	if s.preparedBefore() {
		snapshot.Preferences.TouchKeyboardSchemes = TouchKeyboardSchemePreferencesLegacyForEdition(preferencesEditionOffers{e})
	}
	return snapshot
}

// preparedBefore is prepared_before (preferences.rs:4443-4447): user/dictionaries, the user dictionary generations directory preparing a host creates, is a directory (not followed through a symbolic link), so some version prepared this state directory before. A fresh installation does not have it before its first document is written.
func (s *PreferencesStore) preparedBefore() bool {
	info, err := os.Lstat(pathtrust.Join(pathtrust.Join(s.file.Directory(), "user"), "dictionaries"))
	return err == nil && info.IsDir()
}

// defaultPreferences is default_preferences (preferences.rs:4462-4468): the defaults a repair of a damaged document falls back on, the store's edition's.
func (s *PreferencesStore) defaultPreferences() Preferences {
	e := s.Edition()
	if e.IsFull() {
		return DefaultPreferences()
	}
	return PreferencesForEdition(e)
}

// storeIOError wraps a storage failure of the file layer as Rust's PreferencesError::Io, except a document above the read limit, which is PreferencesError::DocumentTooLarge.
func storeIOError(err error) error {
	if errors.Is(err, docfile.ErrDocumentTooLarge) {
		return &PreferencesError{Kind: PreferencesDocumentTooLarge}
	}
	return &PreferencesError{Kind: PreferencesIo, Err: err}
}

// storeJSONError wraps a JSON failure as PreferencesError::Json.
func storeJSONError(err error) error {
	return &PreferencesError{Kind: PreferencesJSON, Err: err}
}

// lock takes the exclusive lock every read-modify-write holds (lock, preferences.rs:4486-4490).
func (s *PreferencesStore) lock() (*docfile.Guard, error) {
	guard, err := s.file.Lock()
	if err != nil {
		return nil, storeIOError(err)
	}
	return guard, nil
}

// readLock is the lock of the read-only entry points (read_lock, preferences.rs:4492-4524): without write permission on the directory or its lock file the read goes ahead without one (docfile.Store.ReadLock).
func (s *PreferencesStore) readLock() (*docfile.Guard, error) {
	guard, err := s.file.ReadLock()
	if err != nil {
		return nil, storeIOError(err)
	}
	return guard, nil
}

// readDocumentBytes is read_document_bytes (preferences.rs:4543-4563): the document's bytes, present false when there is none. The caller holds the lock, or knows it cannot take one.
func (s *PreferencesStore) readDocumentBytes() ([]byte, bool, error) {
	data, present, err := s.file.Read()
	if err != nil {
		return nil, false, storeIOError(err)
	}
	return data, present, nil
}

// readLocked is read_locked (preferences.rs:4530-4533).
func (s *PreferencesStore) readLocked() (PreferencesSnapshot, error) {
	snapshot, _, err := s.readLockedKeepingUnknown()
	return snapshot, err
}

// readLockedKeepingUnknown is read_locked_keeping_unknown (preferences.rs:4535-4541): readLocked and the members of the document this version does not know, for the save to write back.
func (s *PreferencesStore) readLockedKeepingUnknown() (PreferencesSnapshot, []preferencesUnknownField, error) {
	data, present, err := s.readDocumentBytes()
	if err != nil {
		return PreferencesSnapshot{}, nil, err
	}
	return s.decodeDocument(data, present)
}

// decodeDocument 解码盘上信封并保留未知字段：缺文档取该版本的默认值；已存在的文档先迁移较新标量和繁体变体，再检查信封版本与偏好，最后执行读时迁移。只有成功读取的原始网络值交给本 Store 的安装器，与 Rust decode_document 的安装时机相同。
func (s *PreferencesStore) decodeDocument(data []byte, present bool) (PreferencesSnapshot, []preferencesUnknownField, error) {
	if !present {
		snapshot := s.missingDocument()
		s.installNetworkPreferences(snapshot.Preferences.Network)
		return snapshot, nil, nil
	}
	var document any
	if err := sjson.Unmarshal(data, &document); err != nil {
		// 仅失败路径复用 serde 语法诊断，成功路径的读取和迁移规则保持原样。
		if _, cause := serde.ParseValue(data); cause != nil {
			return PreferencesSnapshot{}, nil, storeJSONError(cause)
		}
		return PreferencesSnapshot{}, nil, storeJSONError(err)
	}
	migrateNewerValuesOnRead(document)
	migrateTraditionalVariantRead(document, s.platform.traditionalVariantFallsBack)
	snapshot, unknown, err := unknownDeserializeKeeping[PreferencesSnapshot](document, []string{"preferences"})
	if err != nil {
		return PreferencesSnapshot{}, nil, storeJSONError(err)
	}
	if preferences, ok := unknownLookup(document, "preferences"); ok {
		unknown = append(unknown, unknownNewerListValues(preferences)...)
	}
	if snapshot.FormatVersion != docfile.FormatVersion {
		return PreferencesSnapshot{}, nil, &PreferencesError{Kind: PreferencesUnsupportedFormat}
	}
	if err := snapshot.Preferences.Validate(); err != nil {
		return PreferencesSnapshot{}, nil, err
	}
	migrateAfterRead(&snapshot.Preferences, s.platform)
	s.installNetworkPreferences(snapshot.Preferences.Network)
	return snapshot, unknown, nil
}

// Load is PreferencesStore::load (preferences.rs:4608-4611): the document under the read lock, or the edition's defaults at revision 0 while there is none. A document this version cannot read is an error and is left untouched.
func (s *PreferencesStore) Load() (PreferencesSnapshot, error) {
	guard, err := s.readLock()
	if err != nil {
		return PreferencesSnapshot{}, err
	}
	defer guard.Release()
	return s.readLocked()
}

// LoadReusing is PreferencesStore::load_reusing (preferences.rs:4678-4710): Load, except that while the document's bytes equal those previous was read from, previous itself is returned without decoding or validating again, since the snapshot depends only on those bytes; the network section is installed all the same. The Android keyboard reads the preferences every second while it is shown, and the file almost never changes. Without a document the defaults are read every time, since they also depend on the directory's edition record. Pass the result to the next call.
func (s *PreferencesStore) LoadReusing(previous *LoadedPreferences) (*LoadedPreferences, error) {
	guard, err := s.readLock()
	if err != nil {
		return nil, err
	}
	defer guard.Release()
	data, present, err := s.readDocumentBytes()
	if err != nil {
		return nil, err
	}
	if previous != nil && present && previous.present && bytes.Equal(previous.bytes, data) {
		s.installNetworkPreferences(previous.Snapshot.Preferences.Network)
		return previous, nil
	}
	snapshot, unknown, err := s.decodeDocument(data, present)
	if err != nil {
		return nil, err
	}
	var paths []string
	for _, field := range unknown {
		if len(field.path) > 0 {
			paths = append(paths, strings.Join(field.path, "."))
		}
	}
	slices.Sort(paths)
	paths = slices.Compact(paths)
	return &LoadedPreferences{bytes: data, present: present, Snapshot: snapshot, unknownKeyPaths: paths}, nil
}

// WriteFirstDocument is PreferencesStore::write_first_document (preferences.rs:4449-4460): while there is no document, what a read gives now (missingDocument) is written as the first one; when there is a document nothing is written and it is returned. Preparing a host calls it before creating user/dictionaries: a fresh installation and an upgrade from an earlier version can only be told apart before the first preparation, and the written file fixes the answer. When the settings app wrote the first document in the meantime, that one stands.
func (s *PreferencesStore) WriteFirstDocument() (PreferencesSnapshot, error) {
	guard, err := s.lock()
	if err != nil {
		return PreferencesSnapshot{}, err
	}
	defer guard.Release()
	current, err := s.readLocked()
	if err != nil {
		return PreferencesSnapshot{}, err
	}
	if current.Revision > 0 {
		return current, nil
	}
	// Without a file there are no unknown members either.
	return s.saveLocked(current, nil, 0, current.Preferences, false, false)
}

// Save is PreferencesStore::save (preferences.rs:4801-4823): the compare-and-swap that keeps a stale settings window or input host from losing another's update. Under the lock the document is read again; when its revision is not expectedRevision the save is Conflict and nothing is written. A document this version cannot read (damaged, a newer format) is never replaced with defaults: the read fails and the save with it. The members of the document this version does not know are written back.
func (s *PreferencesStore) Save(expectedRevision uint64, preferences Preferences) (PreferencesSnapshot, error) {
	guard, err := s.lock()
	if err != nil {
		return PreferencesSnapshot{}, err
	}
	defer guard.Release()
	current, unknown, err := s.readLockedKeepingUnknown()
	if err != nil {
		return PreferencesSnapshot{}, err
	}
	return s.saveLocked(current, unknown, expectedRevision, preferences, false, false)
}

// saveLocked is save_locked (preferences.rs:4948-5040), the body of every write; the caller holds the lock and read current and unknown (the members to carry back) under it.
//
// Conflict unless current.Revision is expectedRevision. Then, in this order: the reporting consent is the store's alone (off clears it; turning on, or initializeReporting while on without one, starts a new one; otherwise the stored one stays, so a client can neither supply nor erase it); the first enable of fuzzy pinyin seeds every rule once unless the writer marked it seeded, and seeded only ever grows; the three one-time migration markers only ever grow, since current was read migrated and a writer that drops them would have the next read undo the user's choice; the toggle hotkeys are stored in their canonical spellings and the shuangpin helpcode triggers normalized; the result must pass Validate. When a document exists and its preferences are unchanged (and not forceWrite) the revision and the file stay as they are. Otherwise the revision advances (RevisionExhausted at the maximum) and the document is written as the pretty form of DocumentForDisk with the unknown members put back.
//
// 免写按 Rust PartialEq 的数值等值判断；编码完全相同可直接返回，否则精确 JSON 树比较将 -0.0 与 0.0 视作相等。
func (s *PreferencesStore) saveLocked(current PreferencesSnapshot, unknown []preferencesUnknownField, expectedRevision uint64, preferences Preferences, initializeReporting, forceWrite bool) (PreferencesSnapshot, error) {
	if current.Revision != expectedRevision {
		return PreferencesSnapshot{}, &PreferencesError{Kind: PreferencesConflict}
	}
	switch {
	case !preferences.UsageReporting:
		preferences.UsageReportingConsent = nil
	case current.Preferences.UsageReporting:
		switch {
		case current.Preferences.UsageReportingConsent != nil:
			consent := *current.Preferences.UsageReportingConsent
			preferences.UsageReportingConsent = &consent
		case initializeReporting:
			consent, err := storeNewUsageReportingConsent(time.Now())
			if err != nil {
				return PreferencesSnapshot{}, err
			}
			preferences.UsageReportingConsent = &consent
		default:
			preferences.UsageReportingConsent = nil
		}
	default:
		consent, err := storeNewUsageReportingConsent(time.Now())
		if err != nil {
			return PreferencesSnapshot{}, err
		}
		preferences.UsageReportingConsent = &consent
	}
	// The first transition from disabled to enabled opts every fuzzy rule in once, as the Windows baseline does; the marker is kept apart from the rules so clearing every rule on purpose does not reseed on a later disable and enable. A writer that marked it seeded itself (the shared settings page seeding on first open, an imported settings file carrying another computer's rules) is not overridden.
	if preferences.FuzzyPinyin.Enabled && !preferences.FuzzyPinyin.Seeded && !current.Preferences.FuzzyPinyin.Enabled && !current.Preferences.FuzzyPinyin.Seeded {
		preferences.FuzzyPinyin.Rules = FuzzyPinyinRulesOf(FuzzyZZh, FuzzyCCh, FuzzySSh, FuzzyNL, FuzzyFH, FuzzyRL, FuzzyAnAng, FuzzyEnEng, FuzzyInIng, FuzzyIanIang, FuzzyUanUang)
		preferences.FuzzyPinyin.Seeded = true
	} else if current.Preferences.FuzzyPinyin.Seeded {
		preferences.FuzzyPinyin.Seeded = true
	}
	if current.Preferences.SmartPunctuationMigrated {
		preferences.SmartPunctuationMigrated = true
	}
	if current.Preferences.TranslationAIMigrated {
		preferences.TranslationAIMigrated = true
	}
	if current.Preferences.KeyboardRerankerMigrated {
		preferences.KeyboardRerankerMigrated = true
	}
	preferences.Keybindings.NormalizeToggleHotkeys()
	preferences.ShuangpinHelpcode.Modes = preferences.ShuangpinHelpcode.Modes.Normalized()
	if err := preferences.Validate(); err != nil {
		return PreferencesSnapshot{}, err
	}
	// Several hosts may save the same settings again; unchanged content keeps the revision so nothing is rewritten or reloaded. The first save still creates the file, and a patch that removed unknown array elements must write even when the known preferences are the same.
	if current.Revision > 0 && !forceWrite {
		unchanged, err := storeSamePreferences(preferences, current.Preferences)
		if err != nil {
			return PreferencesSnapshot{}, err
		}
		if unchanged {
			return current, nil
		}
	}
	if current.Revision == math.MaxUint64 {
		return PreferencesSnapshot{}, &PreferencesError{Kind: PreferencesRevisionExhausted}
	}
	snapshot := PreferencesSnapshot{FormatVersion: docfile.FormatVersion, Revision: current.Revision + 1, Preferences: preferences}
	contents, err := storeDocumentBytes(snapshot, unknown)
	if err != nil {
		return PreferencesSnapshot{}, err
	}
	if err := s.file.Write(contents); err != nil {
		return PreferencesSnapshot{}, storeIOError(err)
	}
	// In effect at once: requests this process sends next use the new proxy without waiting for another read.
	s.installNetworkPreferences(snapshot.Preferences.Network)
	return snapshot, nil
}

// storeDocumentBytes is serde_json::to_vec_pretty(&document_for_disk(snapshot, unknown)) (preferences.rs:5032-5036, :5306-5323): DocumentForDisk with the unknown members put back into its preferences object (unknownRestore), written pretty.
func storeDocumentBytes(snapshot PreferencesSnapshot, unknown []preferencesUnknownField) ([]byte, error) {
	document, err := DocumentForDisk(snapshot.FormatVersion, snapshot.Revision, snapshot.Preferences)
	if err != nil {
		return nil, err
	}
	unknownRestore(document["preferences"], unknown)
	contents, err := sjson.MarshalPretty(document)
	if err != nil {
		return nil, storeJSONError(err)
	}
	return contents, nil
}

// storeSamePreferences 对应 Rust preferences.rs:5021 的免写判断：相同编码直接相等，否则复用精确 JSON 树的等值比较，使 f64 正负零相等，同时保持整数精度、Option 和空集合的既有编码语义。
func storeSamePreferences(a, b Preferences) (bool, error) {
	encodedA, err := sjson.Marshal(a)
	if err != nil {
		return false, storeJSONError(err)
	}
	encodedB, err := sjson.Marshal(b)
	if err != nil {
		return false, storeJSONError(err)
	}
	if bytes.Equal(encodedA, encodedB) {
		return true, nil
	}
	treeA, err := preferencesExactTree(encodedA)
	if err != nil {
		return false, storeJSONError(err)
	}
	treeB, err := preferencesExactTree(encodedB)
	if err != nil {
		return false, storeJSONError(err)
	}
	return unknownValuesEqual(treeA, treeB), nil
}

// storeNewUsageReportingConsent is NewUsageReportingConsent as the store reports it: a failure is a storage failure, as Rust maps it to std::io::Error::other.
func storeNewUsageReportingConsent(now time.Time) (UsageReportingConsent, error) {
	consent, err := NewUsageReportingConsent(now)
	if err != nil {
		return UsageReportingConsent{}, &PreferencesError{Kind: PreferencesIo, Err: err}
	}
	return consent, nil
}
