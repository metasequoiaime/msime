package edition

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func editionTestRecorded(stateRoot string) string {
	if edition := RecordedIn(stateRoot); edition != nil {
		return edition.ID
	}
	return "<none>"
}

// The record round trip of crates/client-core/src/preferences/tests.rs:9100-9150 and crates/host-api/src/tests.rs:14946-14951: a non-full edition writes its id and a newline, full removes the record (twice is fine), an unknown record reads as nothing.
func TestEditionTheStateRecordRoundTrips(t *testing.T) {
	stateRoot := t.TempDir()
	path := filepath.Join(stateRoot, StateRecordFile)
	if got := editionTestRecorded(stateRoot); got != "<none>" {
		t.Fatalf("empty state root records %s", got)
	}
	wubi := editionTestByID(t, "wubi")
	if err := wubi.RecordIn(stateRoot); err != nil {
		t.Fatal(err)
	}
	contents, err := os.ReadFile(path)
	if err != nil || string(contents) != "wubi\n" {
		t.Fatalf("record %q, err %v", contents, err)
	}
	if runtime.GOOS != "windows" {
		info, err := os.Stat(path)
		if err != nil || info.Mode().Perm() != 0o600 {
			t.Fatalf("record mode %v, err %v", info, err)
		}
	}
	if got := editionTestRecorded(stateRoot); got != "wubi" {
		t.Fatalf("recorded %s", got)
	}

	if err := Full().RecordIn(stateRoot); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(path); !os.IsNotExist(err) {
		t.Fatalf("full left the record: %v", err)
	}
	if err := Full().RecordIn(stateRoot); err != nil {
		t.Fatalf("full without a record: %v", err)
	}

	editionTestWrite(t, path, "future\n")
	if got := editionTestRecorded(stateRoot); got != "<none>" {
		t.Fatalf("unknown record read as %s", got)
	}
	// Surrounding whitespace is trimmed as str::trim does.
	editionTestWrite(t, path, " \tpinyin\r\n")
	if got := editionTestRecorded(stateRoot); got != "pinyin" {
		t.Fatalf("padded record read as %s", got)
	}
	editionTestWrite(t, path, "wubi\xff\n")
	if got := editionTestRecorded(stateRoot); got != "<none>" {
		t.Fatalf("non-UTF-8 record read as %s", got)
	}
	// Only STATE_RECORD_LIMIT bytes are read.
	padding := make([]byte, stateRecordLimit)
	for i := range padding {
		padding[i] = ' '
	}
	editionTestWrite(t, path, string(padding)+"wubi")
	if got := editionTestRecorded(stateRoot); got != "<none>" {
		t.Fatalf("record past the limit read as %s", got)
	}
	// Another edition's record is replaced.
	if err := wubi.RecordIn(stateRoot); err != nil {
		t.Fatal(err)
	}
	if contents, err := os.ReadFile(path); err != nil || string(contents) != "wubi\n" {
		t.Fatalf("replaced record %q, err %v", contents, err)
	}
}

// A record that already names the edition is not rewritten (edition.rs:479-481).
func TestEditionAStateRecordOfTheSameEditionIsNotRewritten(t *testing.T) {
	stateRoot := t.TempDir()
	path := filepath.Join(stateRoot, StateRecordFile)
	editionTestWrite(t, path, "wubi")
	before, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := editionTestByID(t, "wubi").RecordIn(stateRoot); err != nil {
		t.Fatal(err)
	}
	after, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if contents, _ := os.ReadFile(path); string(contents) != "wubi" || !os.SameFile(before, after) {
		t.Fatalf("record rewritten to %q", contents)
	}
}

// The state root must exist for a record to be written (edition.rs:469); full's removal treats its absence as no record (edition.rs:473-477).
func TestEditionRecordingNeedsAnExistingStateRoot(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "missing")
	if err := editionTestByID(t, "wubi").RecordIn(missing); err == nil {
		t.Fatal("recorded into a missing state root")
	}
	if _, err := os.Lstat(missing); !os.IsNotExist(err) {
		t.Fatalf("the state root was created: %v", err)
	}
	// full has nothing to remove there: the missing parent is NotFound like a missing record.
	if err := Full().RecordIn(missing); err != nil {
		t.Fatalf("full on a missing state root: %v", err)
	}
}
