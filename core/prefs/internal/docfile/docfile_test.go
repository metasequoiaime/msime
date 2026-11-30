package docfile_test

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"msime/core/prefs/internal/docfile"
)

// docfileNewStore is a store over a fresh directory with its own memory of lock-less directories, so no test sees another's.
func docfileNewStore(t *testing.T, directory string) *docfile.Store {
	t.Helper()
	return docfile.NewWithLocklessMemory(directory, &docfile.LocklessDirectories{})
}

func docfileLock(t *testing.T, store *docfile.Store) *docfile.Guard {
	t.Helper()
	guard, err := store.Lock()
	if err != nil {
		t.Fatal(err)
	}
	return guard
}

// docfileWrite writes contents under the lock, as a save does.
func docfileWrite(t *testing.T, store *docfile.Store, contents []byte) {
	t.Helper()
	guard := docfileLock(t, store)
	defer guard.Release()
	if err := store.Write(contents); err != nil {
		t.Fatal(err)
	}
}

func docfileAge(t *testing.T, path string, age time.Duration) {
	t.Helper()
	when := time.Now().Add(-age)
	if err := os.Chtimes(path, when, when); err != nil {
		t.Fatal(err)
	}
}

func docfileBackups(t *testing.T, directory string) []string {
	t.Helper()
	entries, err := os.ReadDir(directory)
	if err != nil {
		t.Fatal(err)
	}
	var backups []string
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), docfile.BackupPrefix) {
			backups = append(backups, entry.Name())
		}
	}
	return backups
}

const docfileValidDocument = "{\n  \"format_version\": 1,\n  \"revision\": 3,\n  \"preferences\": {\n    \"learning\": false\n  }\n}"

// rust: preferences/tests.rs::oversized_preference_documents_are_rejected_before_loading
func TestDocfileOversizedDocumentsAreRejectedBeforeLoading(t *testing.T) {
	directory := t.TempDir()
	store := docfileNewStore(t, directory)
	file, err := os.Create(store.Path())
	if err != nil {
		t.Fatal(err)
	}
	if err := file.Truncate(int64(docfile.MaxDocumentBytes) + 1); err != nil {
		t.Fatal(err)
	}
	file.Close()
	if _, _, err := store.Read(); !errors.Is(err, docfile.ErrDocumentTooLarge) {
		t.Fatalf("Read = %v, want ErrDocumentTooLarge", err)
	}
	if _, err := store.ReadExisting(); !errors.Is(err, docfile.ErrDocumentTooLarge) {
		t.Fatalf("ReadExisting = %v, want ErrDocumentTooLarge", err)
	}
	// Exactly the limit still reads.
	if err := os.Truncate(store.Path(), int64(docfile.MaxDocumentBytes)); err != nil {
		t.Fatal(err)
	}
	read, present, err := store.Read()
	if err != nil || !present || uint64(len(read)) != docfile.MaxDocumentBytes {
		t.Fatalf("Read at the limit = %d bytes, %v, %v", len(read), present, err)
	}
}

// 文件层的补充回归；完整的偏好读取用例由 TestRuntimeTryLoadDistinguishesBusyMissingAndCorrupt 覆盖。
func TestDocfileTryLockDistinguishesBusyMissingAndCorrupt(t *testing.T) {
	directory := t.TempDir()
	store := docfileNewStore(t, directory)

	guard, err := store.TryLock()
	if err != nil || guard == nil {
		t.Fatalf("TryLock on a fresh directory = %v, %v", guard, err)
	}
	if _, present, err := store.Read(); err != nil || present {
		t.Fatalf("Read of a missing document = %v, %v", present, err)
	}
	guard.Release()

	held := docfileLock(t, store)
	busy, err := store.TryLock()
	if err != nil || busy != nil {
		t.Fatalf("TryLock while held = %v, %v; want nil, nil", busy, err)
	}
	// Another store over the same directory is excluded too: the lock is the file's, not the Store's.
	busy, err = docfileNewStore(t, directory).TryLock()
	if err != nil || busy != nil {
		t.Fatalf("TryLock of a second store while held = %v, %v; want nil, nil", busy, err)
	}
	if err := store.Write([]byte(docfileValidDocument)); err != nil {
		t.Fatal(err)
	}
	held.Release()

	guard, err = store.TryLock()
	if err != nil || guard == nil {
		t.Fatalf("TryLock after release = %v, %v", guard, err)
	}
	read, present, err := store.Read()
	if err != nil || !present {
		t.Fatalf("Read = %v, %v", present, err)
	}
	envelope, err := docfile.DecodeEnvelope(read)
	if err != nil || envelope.Revision != 3 {
		t.Fatalf("DecodeEnvelope = %+v, %v", envelope, err)
	}
	guard.Release()

	if err := os.WriteFile(store.Path(), []byte("broken"), 0o600); err != nil {
		t.Fatal(err)
	}
	guard, err = store.TryLock()
	if err != nil || guard == nil {
		t.Fatalf("TryLock = %v, %v", guard, err)
	}
	read, _, err = store.Read()
	guard.Release()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := docfile.DecodeEnvelope(read); err == nil {
		t.Fatal("a broken document decoded")
	}
	if on, _ := os.ReadFile(store.Path()); string(on) != "broken" {
		t.Fatalf("the broken document changed to %q", on)
	}
}

// rust: preferences/tests.rs::saving_clears_staged_writes_that_were_abandoned
func TestDocfileSavingClearsStagedWritesThatWereAbandoned(t *testing.T) {
	directory := t.TempDir()
	store := docfileNewStore(t, directory)
	docfileWrite(t, store, []byte(docfileValidDocument))

	abandoned := filepath.Join(directory, ".tmpAbandoned")
	if err := os.WriteFile(abandoned, []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	docfileAge(t, abandoned, 48*time.Hour)

	// A staged write from a moment ago may belong to something still running: the statistics document stages into this same directory under a lock of its own.
	inFlight := filepath.Join(directory, ".tmpInFlight")
	if err := os.WriteFile(inFlight, []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}

	// Age alone is not the rule: a file that is not a staged write keeps its place however old it is, and so does a directory named like one.
	unrelated := filepath.Join(directory, "old-export.json")
	if err := os.WriteFile(unrelated, []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	docfileAge(t, unrelated, 48*time.Hour)
	namedLikeATemporary := filepath.Join(directory, ".tmpDirectory")
	if err := os.Mkdir(namedLikeATemporary, 0o700); err != nil {
		t.Fatal(err)
	}
	docfileAge(t, namedLikeATemporary, 48*time.Hour)

	second := strings.Replace(docfileValidDocument, "\"revision\": 3", "\"revision\": 4", 1)
	docfileWrite(t, store, []byte(second))

	if _, err := os.Lstat(abandoned); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("the abandoned staged write is still there: %v", err)
	}
	if _, err := os.Lstat(inFlight); err != nil {
		t.Fatalf("a staged write from a moment ago was removed: %v", err)
	}
	if _, err := os.Lstat(unrelated); err != nil {
		t.Fatalf("an unrelated old file was removed: %v", err)
	}
	if info, err := os.Lstat(namedLikeATemporary); err != nil || !info.IsDir() {
		t.Fatalf("a directory named like a staged write was removed: %v", err)
	}
	// And the write itself did what it was asked.
	if on, _ := os.ReadFile(store.Path()); string(on) != second {
		t.Fatalf("document = %q", on)
	}
}

func TestDocfileSweepCountsAgeFromTheGivenTimeAndNeverAFutureOne(t *testing.T) {
	directory := t.TempDir()
	staged := filepath.Join(directory, ".tmpStaged")
	if err := os.WriteFile(staged, []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(staged)
	if err != nil {
		t.Fatal(err)
	}
	// A modification time ahead of the clock is no age at all.
	docfile.SweepStaleTemporaries(directory, info.ModTime().Add(-48*time.Hour))
	if _, err := os.Lstat(staged); err != nil {
		t.Fatalf("a staged write from the future was removed: %v", err)
	}
	docfile.SweepStaleTemporaries(directory, info.ModTime().Add(docfile.StaleTemporaryAge-time.Second))
	if _, err := os.Lstat(staged); err != nil {
		t.Fatalf("a staged write younger than a day was removed: %v", err)
	}
	docfile.SweepStaleTemporaries(directory, info.ModTime().Add(docfile.StaleTemporaryAge))
	if _, err := os.Lstat(staged); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("a staged write exactly a day old is still there: %v", err)
	}
	// A directory that is not there is not an error.
	docfile.SweepStaleTemporaries(filepath.Join(directory, "absent"), time.Now())
}

// 文件层的补充回归；完整的备份与恢复用例由 TestRecoverSuffixesABackupNameThatIsTaken 覆盖。
func TestDocfileBackupSuffixesANameThatIsTaken(t *testing.T) {
	directory := t.TempDir()
	store := docfileNewStore(t, directory)
	// A fixed time, so the taken-name branch does not depend on two synced writes finishing within one second.
	stamp := time.Unix(1_700_000_000, 0)
	var paths []string
	for _, contents := range []string{"first", "second", "third"} {
		path, err := store.WriteBackup([]byte(contents), stamp)
		if err != nil {
			t.Fatal(err)
		}
		if on, _ := os.ReadFile(path); string(on) != contents {
			t.Fatalf("%s holds %q, want %q", path, on, contents)
		}
		if filepath.Dir(path) != filepath.Clean(directory) {
			t.Fatalf("backup %s is not beside the document", path)
		}
		paths = append(paths, filepath.Base(path))
	}
	if paths[1] != paths[0]+"-1" || paths[2] != paths[0]+"-2" {
		t.Fatalf("backup names = %q", paths)
	}
	if got := len(docfileBackups(t, directory)); got != 3 {
		t.Fatalf("%d backups, want 3", got)
	}
}

func TestDocfileBackupNameIsTheUTCSecondOfTheRepair(t *testing.T) {
	tokyo := time.FixedZone("JST", 9*60*60)
	stamp := time.Unix(1_700_000_000, 999_000_000).In(tokyo)
	if got, want := docfile.BackupName(stamp), "preferences.json.corrupt-20231114-221320"; got != want {
		t.Fatalf("BackupName = %q, want %q", got, want)
	}
	if got, want := docfile.BackupName(time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)), "preferences.json.corrupt-20260102-030405"; got != want {
		t.Fatalf("BackupName = %q, want %q", got, want)
	}
}

// 文件层的补充回归；完整的运行时读取用例由 TestRuntimeReadingPreferencesWithoutWritingLeavesNoLockFile 覆盖。
func TestDocfileReadingWithoutWritingLeavesNoLockFile(t *testing.T) {
	root := t.TempDir()
	absent := filepath.Join(root, "absent")
	if _, present, err := docfileNewStore(t, absent).Read(); err != nil || present {
		t.Fatalf("Read of an absent directory = %v, %v", present, err)
	}
	if _, err := os.Lstat(absent); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("reading created the directory: %v", err)
	}

	directory := filepath.Join(root, "MSIME")
	store := docfileNewStore(t, directory)
	docfileWrite(t, store, []byte(docfileValidDocument))
	if err := os.Remove(store.LockPath()); err != nil {
		t.Fatal(err)
	}
	read, present, err := store.Read()
	if err != nil || !present || string(read) != docfileValidDocument {
		t.Fatalf("Read without the lock = %q, %v, %v", read, present, err)
	}
	if _, err := os.Lstat(store.LockPath()); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("reading created the lock file: %v", err)
	}
}

func TestDocfileLockCreatesTheDirectoryAndExcludesAnotherStore(t *testing.T) {
	directory := filepath.Join(t.TempDir(), "nested", "MSIME")
	store := docfileNewStore(t, directory)
	held := docfileLock(t, store)
	if !held.Locked() || held.File() == nil {
		t.Fatal("Lock returned a guard holding nothing")
	}
	if info, err := os.Lstat(store.LockPath()); err != nil || !info.Mode().IsRegular() {
		t.Fatalf("lock file: %v", err)
	}
	acquired := make(chan *docfile.Guard)
	go func() {
		guard, err := docfileNewStore(t, directory).Lock()
		if err != nil {
			t.Error(err)
		}
		acquired <- guard
	}()
	select {
	case <-acquired:
		t.Fatal("a second Lock did not wait for the holder")
	case <-time.After(100 * time.Millisecond):
	}
	held.Release()
	held.Release()
	select {
	case guard := <-acquired:
		guard.Release()
	case <-time.After(10 * time.Second):
		t.Fatal("a second Lock was not granted after the release")
	}
}

func TestDocfileReadExistingReportsAMissingDocument(t *testing.T) {
	store := docfileNewStore(t, t.TempDir())
	if _, err := store.ReadExisting(); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("ReadExisting of a missing document = %v", err)
	}
	if err := os.WriteFile(store.Path(), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	read, err := store.ReadExisting()
	if err != nil || read == nil || len(read) != 0 {
		t.Fatalf("ReadExisting of an empty document = %v, %v", read, err)
	}
	read, present, err := store.Read()
	if err != nil || !present || len(read) != 0 {
		t.Fatalf("Read of an empty document = %v, %v, %v", read, present, err)
	}
}

func TestDocfileWriteReplacesTheDocumentAndLeavesNoStagedFile(t *testing.T) {
	directory := t.TempDir()
	store := docfileNewStore(t, directory)
	docfileWrite(t, store, []byte("first"))
	docfileWrite(t, store, []byte(docfileValidDocument))
	if on, _ := os.ReadFile(store.Path()); string(on) != docfileValidDocument {
		t.Fatalf("document = %q", on)
	}
	entries, err := os.ReadDir(directory)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	if strings.Join(names, ",") != "preferences.json,preferences.lock" {
		t.Fatalf("directory holds %q", names)
	}
}

func TestDocfileEnvelopeDecodesLikePreferencesSnapshot(t *testing.T) {
	envelope, err := docfile.DecodeEnvelope([]byte(docfileValidDocument))
	if err != nil {
		t.Fatal(err)
	}
	if envelope.FormatVersion != docfile.FormatVersion || envelope.Revision != 3 {
		t.Fatalf("envelope = %+v", envelope)
	}
	if want := "{\n    \"learning\": false\n  }"; !bytes.Equal(envelope.Preferences, []byte(want)) {
		t.Fatalf("preferences = %q, want the raw bytes %q", envelope.Preferences, want)
	}

	// A newer format is read as it is; the store decides what to do with it.
	newer, err := docfile.DecodeEnvelope([]byte(`{"format_version":2,"revision":9,"preferences":{}}`))
	if err != nil || newer.FormatVersion != 2 || newer.Revision != 9 {
		t.Fatalf("newer format = %+v, %v", newer, err)
	}
	// Member order does not matter.
	if _, err := docfile.DecodeEnvelope([]byte(`{"preferences":{},"revision":0,"format_version":1}`)); err != nil {
		t.Fatal(err)
	}

	for name, document := range map[string]string{
		"unknown member":            `{"format_version":1,"revision":1,"preferences":{},"extra":true}`,
		"camel case":                `{"formatVersion":1}`,
		"missing format":            `{"revision":1,"preferences":{}}`,
		"missing revision":          `{"format_version":1,"preferences":{}}`,
		"missing preferences":       `{"format_version":1,"revision":1}`,
		"null format":               `{"format_version":null,"revision":1,"preferences":{}}`,
		"null revision":             `{"format_version":1,"revision":null,"preferences":{}}`,
		"null preferences":          `{"format_version":1,"revision":1,"preferences":null}`,
		"negative revision":         `{"format_version":1,"revision":-1,"preferences":{}}`,
		"fractional revision":       `{"format_version":1,"revision":1.5,"preferences":{}}`,
		"format beyond u32":         `{"format_version":4294967296,"revision":1,"preferences":{}}`,
		"string revision":           `{"format_version":1,"revision":"1","preferences":{}}`,
		"duplicate member":          `{"format_version":1,"format_version":1,"revision":1,"preferences":{}}`,
		"truncated":                 `{"format_version":1,"revision":4,"preferences":{"scheme":`,
		"empty":                     ``,
		"trailing bytes":            `{"format_version":1,"revision":1,"preferences":{}} x`,
		"preferences nested deeply": `{"format_version":1,"revision":1,"preferences":` + strings.Repeat("[", 127) + strings.Repeat("]", 127) + `}`,
	} {
		if _, err := docfile.DecodeEnvelope([]byte(document)); err == nil {
			t.Errorf("%s: %q decoded", name, document)
		}
	}
}
