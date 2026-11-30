//go:build linux && !android

package linux

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// The ports of spd_say_is_found_only_in_absolute_directories_and_only_when_executable and only_english_is_read_and_only_with_spd_say (crates/settings-host/src/linux_dictionary.rs:101-129). Nothing here runs spd-say.

func TestReadAloudSpdSayIsFoundOnlyInAbsoluteDirectoriesAndOnlyWhenExecutable(t *testing.T) {
	root := t.TempDir()
	bin := filepath.Join(root, "bin")
	if err := os.Mkdir(bin, 0o700); err != nil {
		t.Fatal(err)
	}
	path := strings.Join([]string{"relative", root, bin}, ":")
	if got, ok := ReadAloudProgramOnPath(path); ok {
		t.Errorf("found %s before there is one", got)
	}
	program := filepath.Join(bin, ReadAloudProgram)
	if err := os.WriteFile(program, []byte("#!/bin/sh\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(program, 0o644); err != nil {
		t.Fatal(err)
	}
	if got, ok := ReadAloudProgramOnPath(path); ok {
		t.Errorf("found %s, which is not executable", got)
	}
	if err := os.Chmod(program, 0o755); err != nil {
		t.Fatal(err)
	}
	if got, ok := ReadAloudProgramOnPath(path); !ok || got != program {
		t.Errorf("found %q %v, want %s", got, ok, program)
	}
	if got, ok := ReadAloudProgramOnPath(""); ok {
		t.Errorf("an unset PATH found %s", got)
	}
}

func TestReadAloudOnlyEnglishIsReadAndOnlyWithSpdSay(t *testing.T) {
	if args, code := ReadAloudSpeech("面试", true); code != ReadAloudNotEnglish || args != nil {
		t.Errorf("面试: %v %q", args, code)
	}
	if args, code := ReadAloudSpeech("interview", false); code != ReadAloudUnavailable || args != nil {
		t.Errorf("without spd-say: %v %q", args, code)
	}
	if args, code := ReadAloudSpeech("  interview ", true); code != "" || !reflect.DeepEqual(args, []string{"-l", "en", "interview"}) {
		t.Errorf("interview: %v %q", args, code)
	}
}
