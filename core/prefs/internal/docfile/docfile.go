// Package docfile is the file layer of the preferences store, the Go port of the parts of PreferencesStore in crates/client-core/src/preferences.rs that touch the disk without knowing the preferences schema: the paths of preferences.json and preferences.lock in the state directory, which lock each operation takes (exclusive for read-modify-write and locked reads, try-exclusive for try_load, none for a directory the process cannot write), the bounded read of the document, its atomic replacement after stale staged writes are swept, the verbatim backup preferences.json.corrupt-YYYYMMDD-HHMMSS written before a repair, and the {format_version, revision, preferences} envelope with the preferences kept raw for the store to decode.
//
// Errors: ErrDocumentTooLarge and the errors of DecodeEnvelope are what Rust reports as PreferencesError::DocumentTooLarge and PreferencesError::Json; every other error returned here is a storage failure, what Rust wraps in PreferencesError::Io.
package docfile

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"sync"
	"time"

	"github.com/go-json-experiment/json/jsontext"

	"msime/core/base/boundedio"
	"msime/core/base/filelock"
	"msime/core/base/pathtrust"
	"msime/core/base/serde"
	"msime/core/base/sjson"
	"msime/core/base/storage"
)

const (
	// DocumentName is the preferences document in the state directory.
	DocumentName = "preferences.json"
	// LockName is the lock file every reader and writer of the document coordinates on.
	LockName = "preferences.lock"
	// MaxDocumentBytes bounds every read of the document (MAX_DOCUMENT_BYTES, preferences.rs:49).
	MaxDocumentBytes uint64 = 1024 * 1024
	// StaleTemporaryAge is how old a staged write in the directory has to be before a write sweeps it away (STALE_TEMPORARY_AGE, preferences.rs:5904). A staged write takes milliseconds; a day is far past anything a slow disk explains.
	StaleTemporaryAge = 24 * time.Hour
	// FormatVersion is the only envelope format this build reads and writes.
	FormatVersion uint32 = 1
	// BackupPrefix starts the name of every backup WriteBackup writes; the UTC time and, when that name is taken, -N follow it.
	BackupPrefix = DocumentName + ".corrupt-"
	// stagedWritePrefix starts the names the sweep looks at: the names tempfile::NamedTempFile gives its staged writes.
	stagedWritePrefix = ".tmp"
)

var (
	// ErrDocumentTooLarge is a document above MaxDocumentBytes. It is not a storage failure: Rust reports it as PreferencesError::DocumentTooLarge.
	ErrDocumentTooLarge = errors.New("preferences document is too large")
	// ErrNotRealDirectory is a state directory path that is not a real directory once created (preferences.rs:4735-4740).
	ErrNotRealDirectory = errors.New("preferences directory is not a real directory")
	// ErrNotRegularDocument is a document path that holds something other than a regular file, a symbolic link included (preferences.rs:4810-4815).
	ErrNotRegularDocument = errors.New("preferences document is not a regular file")
)

// LocklessDirectories remembers the state directories whose lock could not be opened for lack of permission, so later reads of them skip the attempt: on iOS every attempt adds a sandbox denial to the system log and the keyboard rereads the preferences every few seconds (the static WITHOUT_LOCK of read_lock, preferences.rs:4754-4784). Reading without the lock is safe anyway, because writers only ever rename a complete file into place, so permissions coming back later only cost a lock that was not needed.
type LocklessDirectories struct {
	mu          sync.Mutex
	directories []string
}

func (l *LocklessDirectories) contains(directory string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, known := range l.directories {
		if known == directory {
			return true
		}
	}
	return false
}

func (l *LocklessDirectories) remember(directory string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, known := range l.directories {
		if known == directory {
			return
		}
	}
	l.directories = append(l.directories, directory)
}

// processLocklessDirectories is the memory every Store made by New shares, one per process as in Rust.
var processLocklessDirectories = &LocklessDirectories{}

// Store is the file layer of the preferences in one state directory.
type Store struct {
	directory string
	lockless  *LocklessDirectories
}

// New is the file layer of the preferences in directory, remembering lock-less directories for the whole process.
func New(directory string) *Store {
	return NewWithLocklessMemory(directory, processLocklessDirectories)
}

// NewWithLocklessMemory is New with its own memory of lock-less directories, so tests do not see each other's.
func NewWithLocklessMemory(directory string, lockless *LocklessDirectories) *Store {
	return &Store{directory: directory, lockless: lockless}
}

// Directory holds preferences.json, its lock and any backups WriteBackup wrote.
func (s *Store) Directory() string {
	return s.directory
}

// Path is the preferences document.
func (s *Store) Path() string {
	return pathtrust.Join(s.directory, DocumentName)
}

// LockPath is the lock file.
func (s *Store) LockPath() string {
	return pathtrust.Join(s.directory, LockName)
}

// Guard is a held preferences lock, or no lock at all for a read in a directory that cannot be written (ReadLock). Release may be called on either, and more than once.
type Guard struct {
	scoped *filelock.Scoped
}

// Locked reports whether the guard holds the lock.
func (g *Guard) Locked() bool {
	return g != nil && g.scoped != nil
}

// File is the locked lock file, as ScopedFileLock::file is; nil when the guard holds nothing. The caller must not unlock or close it.
func (g *Guard) File() *os.File {
	if g == nil || g.scoped == nil {
		return nil
	}
	return g.scoped.File()
}

// Release gives the lock up.
func (g *Guard) Release() error {
	if g == nil || g.scoped == nil {
		return nil
	}
	scoped := g.scoped
	g.scoped = nil
	return scoped.Release()
}

// openLock creates the state directory (it must end up a real directory) and opens or creates the lock file in it (open_lock, preferences.rs:4734-4743).
func (s *Store) openLock() (*os.File, error) {
	real, err := storage.CreateDirectoryAndCheck(s.directory)
	if err != nil {
		return nil, err
	}
	if !real {
		return nil, &fs.PathError{Op: "open", Path: s.directory, Err: ErrNotRealDirectory}
	}
	return storage.OpenLockFile(s.LockPath())
}

// Lock waits for the exclusive lock, creating the directory and the lock file as needed. Every read-modify-write holds it (lock, preferences.rs:4745-4749).
func (s *Store) Lock() (*Guard, error) {
	file, err := s.openLock()
	if err != nil {
		return nil, err
	}
	scoped, err := filelock.Exclusive(file)
	if err != nil {
		return nil, err
	}
	return &Guard{scoped: scoped}, nil
}

// ReadLock is the lock of the read-only entry points (load, load_reusing, load_for_runtime): Lock, except that when the directory cannot be created or the lock file cannot be opened for lack of permission or on a read-only file system, the read goes ahead without a lock and the directory is remembered so later reads do not try again (read_lock, preferences.rs:4751-4784). The returned guard then holds nothing.
func (s *Store) ReadLock() (*Guard, error) {
	if s.lockless.contains(s.directory) {
		return &Guard{}, nil
	}
	guard, err := s.Lock()
	if err == nil {
		return guard, nil
	}
	if errors.Is(err, fs.ErrPermission) || isReadOnlyFileSystem(err) {
		s.lockless.remember(s.directory)
		return &Guard{}, nil
	}
	return nil, err
}

// TryLock takes the exclusive lock without waiting, as try_load does (preferences.rs:5031-5037); it returns nil when someone else holds it. Unlike ReadLock it never falls back to reading without the lock.
func (s *Store) TryLock() (*Guard, error) {
	file, err := s.openLock()
	if err != nil {
		return nil, err
	}
	scoped, err := filelock.TryExclusive(file)
	if err != nil || scoped == nil {
		return nil, err
	}
	return &Guard{scoped: scoped}, nil
}

// Read returns the document's bytes, or present false when there is no document (read_document_bytes, preferences.rs:4802-4822). A document that is not a regular file, a symbolic link included, fails with ErrNotRegularDocument and is not read through. The caller holds the lock, or knows it cannot take one.
func (s *Store) Read() (bytes []byte, present bool, err error) {
	path := s.Path()
	info, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	if !info.Mode().IsRegular() {
		return nil, false, &fs.PathError{Op: "read", Path: path, Err: ErrNotRegularDocument}
	}
	bytes, err = s.ReadExisting()
	if err != nil {
		return nil, false, err
	}
	return bytes, true, nil
}

// ReadExisting reads the document through its opened directory without first looking whether it is there, as the repair and runtime salvage paths do (preferences.rs:4985-4999, :5321-5326): a missing document is a storage failure here (errors.Is(err, fs.ErrNotExist)).
func (s *Store) ReadExisting() ([]byte, error) {
	file, err := storage.OpenPrivateFileIn(s.Path())
	if err != nil {
		return nil, err
	}
	defer file.Close()
	bytes, err := boundedio.ReadBoundedFile(file, MaxDocumentBytes, func() error { return ErrDocumentTooLarge })
	if err != nil {
		return nil, err
	}
	if bytes == nil {
		bytes = []byte{}
	}
	return bytes, nil
}

// Write replaces the document with contents: first staged writes in the directory that were abandoned at least StaleTemporaryAge ago are removed, then contents go to a private temporary file that is synced and renamed over the document (atomic_write, preferences.rs:5877-5900). The caller holds the lock.
func (s *Store) Write(contents []byte) error {
	sweepStaleTemporaries(s.directory, time.Now())
	return replaceDocument(s.directory, s.Path(), contents)
}

// SweepStaleTemporaries removes the staged writes in the directory that are at least StaleTemporaryAge old at now (sweep_stale_temporaries, preferences.rs:5906-5992). Write calls it; it is exported for callers that stage their own writes into the same directory.
//
// NamedTempFile removes itself when dropped, but a process killed between creating the file and renaming it drops nothing, and the input method is stopped exactly that way on every reinstall. Only regular files named like a staged write and a day old are removed, and the age is what makes this safe rather than the lock: the statistics document stages into this same directory under a lock of its own. Every failure is ignored: the sweep is housekeeping and must never fail a write.
func SweepStaleTemporaries(directory string, now time.Time) {
	sweepStaleTemporaries(directory, now)
}

func isAbandoned(modified, now time.Time) bool {
	// A time in the future is not an age (SystemTime::duration_since fails), so it never counts as abandoned.
	age := now.Sub(modified)
	return age >= StaleTemporaryAge
}

// BackupName is the name of the backup written at now before any -N suffix: preferences.json.corrupt-YYYYMMDD-HHMMSS in UTC (preferences.rs:5380-5389).
func BackupName(now time.Time) string {
	utc := now.UTC()
	return fmt.Sprintf("%s%04d%02d%02d-%02d%02d%02d", BackupPrefix, utc.Year(), int(utc.Month()), utc.Day(), utc.Hour(), utc.Minute(), utc.Second())
}

// WriteBackup copies bytes verbatim to a new backup beside the document and syncs it, and returns its path; a name that is taken gets -1, -2 and so on (write_backup, preferences.rs:5373-5447). A repair must call this before it replaces the document and must replace nothing when it fails, so the damaged original is never lost (preferences.rs:5303, :5329). The directory is opened without following a symbolic link, and nothing is written when that fails.
func (s *Store) WriteBackup(bytes []byte, now time.Time) (string, error) {
	directory, err := storage.OpenPrivateDirectory(s.directory)
	if err != nil {
		return "", err
	}
	defer directory.Close()
	stem := BackupName(now)
	for attempt := 0; ; attempt++ {
		name := stem
		if attempt > 0 {
			name = fmt.Sprintf("%s-%d", stem, attempt)
		}
		written, err := directory.WriteFileNoClobber(name, bytes)
		if err != nil {
			return "", err
		}
		if written {
			return pathtrust.Join(s.directory, name), nil
		}
	}
}

// Envelope is the document's outer object, PreferencesSnapshot (preferences.rs:4418-4425), with the preferences left as the raw JSON value for the store to decode.
type Envelope struct {
	FormatVersion uint32
	Revision      uint64
	Preferences   jsontext.Value
}

// wireEnvelope reads the envelope: deny_unknown_fields as in Rust, pointers so a missing member is told apart from a zero.
type wireEnvelope struct {
	_             sjson.DenyUnknownFields
	FormatVersion *uint32        `json:"format_version"`
	Revision      *uint64        `json:"revision"`
	Preferences   jsontext.Value `json:"preferences"`
}

// 错误诊断按 Rust 的结构体字段顺序读取；原有文件解码器仍决定成功路径。
type serdeEnvelope struct {
	_             serde.Serde     `serde:"PreferencesSnapshot,deny_unknown_fields"`
	FormatVersion uint32          `serde:"format_version"`
	Revision      uint64          `serde:"revision"`
	Preferences   json.RawMessage `serde:"preferences"`
}

// DecodeEnvelope reads the envelope of a document as serde_json reads PreferencesSnapshot, except for the preferences, which stay raw: malformed JSON, a member other than the three, a missing or null member and an out-of-range number all fail. A format_version other than FormatVersion is returned as read; the store decides (preferences.rs:4845-4847).
func DecodeEnvelope(bytes []byte) (Envelope, error) {
	var wire wireEnvelope
	if err := sjson.Unmarshal(bytes, &wire); err != nil {
		var diagnostic serdeEnvelope
		if cause := serde.Parse(bytes, &diagnostic); cause != nil {
			return Envelope{}, cause
		}
		if len(diagnostic.Preferences) > 0 && diagnostic.Preferences[0] != '{' && diagnostic.Preferences[0] != '[' {
			return Envelope{}, serde.StructTypeError(diagnostic.Preferences, "Preferences")
		}
		return Envelope{}, err
	}
	switch {
	case wire.FormatVersion == nil:
		return Envelope{}, errors.New("missing or null field `format_version`")
	case wire.Revision == nil:
		return Envelope{}, errors.New("missing or null field `revision`")
	case wire.Preferences == nil:
		return Envelope{}, errors.New("missing field `preferences`")
	case wire.Preferences.Kind() == 'n':
		return Envelope{}, errors.New("invalid type: null, expected struct Preferences")
	}
	return Envelope{FormatVersion: *wire.FormatVersion, Revision: *wire.Revision, Preferences: wire.Preferences}, nil
}
