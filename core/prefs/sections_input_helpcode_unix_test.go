//go:build unix

package prefs

import (
	"os"
	"testing"

	"msime/core/base/pathtrust"
)

// Port of helpcode.rs::rejects_symlinked_custom_tables.
func TestSectionsInputHelpcodeRejectsSymlinkedTables(t *testing.T) {
	resources := t.TempDir()
	outside := t.TempDir()
	directory := CustomHelpcodeDirectory(resources)
	sectionsInputTestMkdir(t, directory)
	external := pathtrust.Join(outside, "mine.txt")
	sectionsInputTestWrite(t, external, "你=ab\n")
	for _, extension := range []string{"txt", "TXT", "tXt"} {
		path := pathtrust.Join(directory, "mine."+extension)
		if err := os.Symlink(external, path); err != nil {
			t.Fatal(err)
		}
		if resolved, ok := CustomHelpcodePath(resources, "custom/mine"); ok {
			t.Fatalf("%s resolves to %s", extension, resolved)
		}
		if listed := ListCustomHelpcodeSchemas(resources); len(listed) != 0 {
			t.Fatalf("%s lists %+v", extension, listed)
		}
		if err := os.Remove(path); err != nil {
			t.Fatal(err)
		}
	}
}

// Port of helpcode.rs::rejects_a_symlinked_custom_directory.
func TestSectionsInputHelpcodeRejectsSymlinkedDirectory(t *testing.T) {
	resources := t.TempDir()
	outside := t.TempDir()
	directory := CustomHelpcodeDirectory(resources)
	sectionsInputTestMkdir(t, pathtrust.Join(resources, "helpcodes"))
	sectionsInputTestWrite(t, pathtrust.Join(outside, "mine.txt"), "你=ab\n")
	if err := os.Symlink(outside, directory); err != nil {
		t.Fatal(err)
	}
	if resolved, ok := CustomHelpcodePath(resources, "custom/mine"); ok {
		t.Fatalf("resolves to %s", resolved)
	}
}

// Port of helpcode.rs::does_not_list_tables_from_a_symlinked_custom_directory.
func TestSectionsInputHelpcodeDoesNotListSymlinkedDirectory(t *testing.T) {
	resources := t.TempDir()
	outside := t.TempDir()
	directory := CustomHelpcodeDirectory(resources)
	sectionsInputTestMkdir(t, pathtrust.Join(resources, "helpcodes"))
	sectionsInputTestWrite(t, pathtrust.Join(outside, "mine.txt"), "你=ab\n")
	if err := os.Symlink(outside, directory); err != nil {
		t.Fatal(err)
	}
	if listed := ListCustomHelpcodeSchemas(resources); len(listed) != 0 {
		t.Fatalf("%+v", listed)
	}
}

// An adopted table is a 0600 file, as Rust's tempfile creates it.
func TestSectionsInputHelpcodeAdoptedTableIsPrivate(t *testing.T) {
	resources := t.TempDir()
	state := t.TempDir()
	legacy := CustomHelpcodeDirectory(resources)
	sectionsInputTestMkdir(t, legacy)
	sectionsInputTestWrite(t, pathtrust.Join(legacy, "mine.txt"), "你=ab\n")
	if err := os.Chmod(pathtrust.Join(legacy, "mine.txt"), 0o644); err != nil {
		t.Fatal(err)
	}
	if adopted := AdoptCustomHelpcodes(state, []string{resources}); adopted != 1 {
		t.Fatalf("adopted %d", adopted)
	}
	info, err := os.Stat(pathtrust.Join(CustomHelpcodeDirectory(state), "mine.txt"))
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("%v %v", info, err)
	}
}
