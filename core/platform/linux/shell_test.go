//go:build linux && !android

package linux

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// the_openers_report_how_the_program_ended (crates/settings-host/src/linux_shell.rs:644-681) with the same stand-in programs, never xdg-open, and the creation half of open_directory_with on its own.

func TestShellTheOpenersReportHowTheProgramEnded(t *testing.T) {
	for _, c := range []struct {
		program, argument string
		timeout           time.Duration
		want              bool
	}{
		{"/bin/true", "x", 5 * time.Second, true},
		{"/bin/false", "x", 5 * time.Second, false},
		{"/bin/sleep", "5", 50 * time.Millisecond, false},
		{"/nonexistent/opener", "x", time.Second, false},
	} {
		if got := shellRunStatus(c.program, c.argument, c.timeout); got != c.want {
			t.Errorf("run_status %s %s: %v, want %v", c.program, c.argument, got, c.want)
		}
	}
	for _, c := range []struct {
		program, argument string
		check             time.Duration
		want              bool
	}{
		{"/bin/sleep", "1", 50 * time.Millisecond, true},
		{"/bin/false", "x", 5 * time.Second, false},
		{"/nonexistent/opener", "x", time.Second, false},
	} {
		if got := setupLaunch(c.program, []string{c.argument}, c.check); got != c.want {
			t.Errorf("launch %s %s: %v, want %v", c.program, c.argument, got, c.want)
		}
	}
}

func TestShellCreateDirectoryAndCheckRefusesRedirectedAndFilePaths(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	created := filepath.Join(root, "state & spaces", "skins")
	if err := ShellCreateDirectoryAndCheck(created); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Lstat(created); err != nil || !info.IsDir() {
		t.Fatalf("created %v, %v", info, err)
	}
	linked := filepath.Join(root, "linked")
	if err := os.Symlink(outside, linked); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(root, "file")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{filepath.Join(linked, "skins"), filepath.Join(file, "skins"), file, linked} {
		if err := ShellCreateDirectoryAndCheck(path); err == nil {
			t.Errorf("%s: created", path)
		}
		if err := ShellOpenDirectoryWith(path, func(string) bool { t.Errorf("%s: the opener ran", path); return true }); !errors.Is(err, ErrShellStorage) {
			t.Errorf("%s: %v", path, err)
		}
	}
	if _, err := os.Lstat(filepath.Join(outside, "skins")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("created through the link: %v", err)
	}
}
