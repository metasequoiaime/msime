package edition

import (
	"errors"
	"io"
	"io/fs"
	"strings"
	"unicode/utf8"

	"msime/core/base/pathtrust"
	"msime/core/base/storage"
)

// StateRecordFile is the file in a state directory recording which edition it belongs to; its content is the edition id (edition.rs:451-454, inventory entry edition-state-record).
//
// Editions are fully isolated and one state directory belongs to one edition, while the platforms' preference C ABI and the settings app's preference store only get that directory: when the preferences file is missing or needs repair, this record tells which edition's default preferences to use. full writes no record, so full's state directory is what it was before editions existed.
const StateRecordFile = "edition"

// stateRecordLimit is how many bytes of a state record or a package marker are read; edition ids are far shorter (edition.rs:505).
const stateRecordLimit = 256

// RecordedIn returns the edition recorded in stateRoot (StateRecordFile, edition.rs:456-467). No record, one that cannot be read, or an id outside the table give nil, which callers treat as full: the record only decides defaults, and full's defaults never let a scheme exceed the edition the HostOptions document records.
func RecordedIn(stateRoot string) *Edition {
	path := pathtrust.Join(stateRoot, StateRecordFile)
	if storage.RejectSymlink(path) != nil {
		return nil
	}
	file, err := storage.OpenPrivateFileIn(path)
	if err != nil {
		return nil
	}
	defer file.Close()
	contents, err := io.ReadAll(io.LimitReader(file, stateRecordLimit))
	// read_to_string fails on bytes that are not UTF-8.
	if err != nil || !utf8.Valid(contents) {
		return nil
	}
	// str::trim and strings.TrimSpace strip the same Unicode White_Space set.
	return ByID(strings.TrimSpace(string(contents)))
}

// RecordIn records stateRoot as belonging to this edition (edition.rs:469-501): an edition other than full writes StateRecordFile as its id and a newline, full removes a record that may be left. Preparing a host (prepare_host_configuration_for_edition) calls it, and stateRoot must already exist. A record that already names this edition is not rewritten. The record is replaced through a synced temporary file in stateRoot, as storage::write_private_file_at does on Unix (inventory entry edition-state-record).
func (e *Edition) RecordIn(stateRoot string) error {
	path := pathtrust.Join(stateRoot, StateRecordFile)
	if err := storage.RejectSymlink(path); err != nil {
		return err
	}
	if e.IsFull() {
		if err := storage.RemovePrivateFile(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		return nil
	}
	if recorded := RecordedIn(stateRoot); recorded != nil && recorded.ID == e.ID {
		return nil
	}
	directory, err := storage.OpenPrivateDirectory(stateRoot)
	if err != nil {
		return err
	}
	defer directory.Close()
	return directory.WriteFile(StateRecordFile, []byte(e.ID+"\n"))
}
