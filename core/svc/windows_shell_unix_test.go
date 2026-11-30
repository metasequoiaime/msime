//go:build unix

package svc

import (
	"os"
	"path/filepath"
	"testing"

	platformwindows "msime/core/platform/windows"
)

// links_to_the_document_or_its_directory_are_refused (windows_shell.rs:729-752), on Unix as the Rust test is (#[cfg(unix)]): creating a link on Windows takes a privilege a test cannot count on.
func TestWindowsShellLinksToDocumentOrDirectoryAreRefused(t *testing.T) {
	root := windowsShellScratch(t)
	local := filepath.Join(root, "Local")
	real := filepath.Join(root, "real")
	options := filepath.Join(real, platformwindows.ShellOptionsFile)
	windowsShellWrite(t, options, map[string]any{})
	link := filepath.Join(root, "link")
	if err := os.Symlink(real, link); err != nil {
		t.Fatal(err)
	}
	fileLink := filepath.Join(root, "file-link.json")
	if err := os.Symlink(options, fileLink); err != nil {
		t.Fatal(err)
	}
	fixture := windowsShellNewFixture(local)
	for _, path := range []string{filepath.Join(link, platformwindows.ShellOptionsFile), fileLink} {
		_, err := windowsShellHostPaths(windowsShellParamsOf(path, nil), fixture.env())
		if err == nil || err.Error() != "Cannot read prepared HostOptions JSON" {
			t.Fatalf("%s: %v", path, err)
		}
	}
	// The real document resolves, so the refusals above are the links'.
	if _, err := windowsShellHostPaths(windowsShellParamsOf(options, nil), fixture.env()); err != nil {
		t.Fatal(err)
	}
}
