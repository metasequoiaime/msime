package edition

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// editionTestResetPackages clears the once-per-process package lookups and points them at executable, restoring the real executable and clearing them again when the test ends.
func editionTestResetPackages(t *testing.T, executable func() (string, error)) {
	t.Helper()
	reset := func(executable func() (string, error)) {
		packageState.mu.Lock()
		defer packageState.mu.Unlock()
		packageState.executable = executable
		packageState.macos = nil
		packageState.windows = nil
		packageState.linux = nil
	}
	reset(executable)
	t.Cleanup(func() { reset(os.Executable) })
}

func editionTestExecutableAt(path string) func() (string, error) {
	return func() (string, error) { return path, nil }
}

func editionTestWrite(t *testing.T, path, contents string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(contents), 0o600); err != nil {
		t.Fatal(err)
	}
}

// edition.rs:1224
func TestEditionATestProcessWithoutAMarkerBesideItRunsAsLinuxFull(t *testing.T) {
	editionTestResetPackages(t, os.Executable)
	edition, err := OfLinuxPackage()
	if err != nil || !edition.IsFull() {
		t.Fatalf("edition %v, err %v", edition, err)
	}
	identity, err := LinuxPackageIdentity()
	if err != nil || identity.ClientDirectory != "msime-client" {
		t.Fatalf("identity %v, err %v", identity, err)
	}
}

// edition.rs:1233
func TestEditionATestProcessWithoutAMarkerBesideItRunsAsWindowsFull(t *testing.T) {
	editionTestResetPackages(t, os.Executable)
	edition, err := OfWindowsPackage()
	if err != nil || !edition.IsFull() {
		t.Fatalf("edition %v, err %v", edition, err)
	}
	identity, err := WindowsPackageIdentity()
	if err != nil || identity.StateDirectory != "MSIME-Client" {
		t.Fatalf("identity %v, err %v", identity, err)
	}
}

// edition.rs:1242
func TestEditionATestProcessIsNotInsideAMacosBundleAndRunsAsFull(t *testing.T) {
	editionTestResetPackages(t, os.Executable)
	edition, err := OfMacosBundle()
	if err != nil || !edition.IsFull() {
		t.Fatalf("edition %v, err %v", edition, err)
	}
}

// edition.rs:1247
func TestEditionAPackageWithoutAMarkerIsFullAndABadMarkerIsAnError(t *testing.T) {
	marker := filepath.Join(t.TempDir(), PackageMarkerFile)
	if edition, err := DeclaredByPackage(marker); err != nil || !edition.IsFull() {
		t.Fatalf("missing marker: %v %v", edition, err)
	}
	editionTestWrite(t, marker, `{"edition":"wubi"}`)
	if edition, err := DeclaredByPackage(marker); err != nil || edition.ID != "wubi" {
		t.Fatalf("wubi marker: %v %v", edition, err)
	}
	for _, bad := range []string{
		`{"edition":"klingon"}`,
		`{"edition":3}`,
		`{"edition":"wubi","extra":1}`,
		`wubi`,
		`{}`,
		`{"edition":null}`,
		`{"edition":"wubi","edition":"full"}`,
		`{"edition":"wubi"} {}`,
		"{\"edition\":\"wubi\xff\"}",
	} {
		editionTestWrite(t, marker, bad)
		if edition, err := DeclaredByPackage(marker); err == nil || !errors.Is(err, ErrInvalidPackageMarker) {
			t.Errorf("%q: %v %v", bad, edition, err)
		}
	}
	// A directory in the marker's place is not a missing marker.
	directory := filepath.Join(t.TempDir(), PackageMarkerFile)
	if err := os.Mkdir(directory, 0o700); err != nil {
		t.Fatal(err)
	}
	if edition, err := DeclaredByPackage(directory); err == nil {
		t.Fatalf("directory marker: %v", edition)
	}
}

// edition.rs:1266 (#10816): a Windows packaging script once wrote the Server directory's edition.json as UTF-8 with a BOM; the declaration itself was right and must not be taken for a broken one.
func TestEditionAPackageMarkerWithAUTF8BOMIsStillRead(t *testing.T) {
	marker := filepath.Join(t.TempDir(), PackageMarkerFile)
	editionTestWrite(t, marker, "\xEF\xBB\xBF{\"edition\": \"wubi\"}\n")
	if edition, err := DeclaredByPackage(marker); err != nil || edition.ID != "wubi" {
		t.Fatalf("BOM marker: %v %v", edition, err)
	}
	// Only one leading BOM is skipped; a broken declaration is still an error.
	editionTestWrite(t, marker, "\xEF\xBB\xBF{\"edition\": \"klingon\"}\n")
	if _, err := DeclaredByPackage(marker); err == nil {
		t.Fatal("klingon after a BOM was accepted")
	}
	editionTestWrite(t, marker, "\xEF\xBB\xBF\xEF\xBB\xBF{\"edition\": \"wubi\"}\n")
	if _, err := DeclaredByPackage(marker); err == nil {
		t.Fatal("two BOMs were accepted")
	}
}

// Only STATE_RECORD_LIMIT bytes of a marker are read (edition.rs:373), so a longer declaration is cut and invalid.
func TestEditionAPackageMarkerIsReadUpToTheLimit(t *testing.T) {
	marker := filepath.Join(t.TempDir(), PackageMarkerFile)
	padding := make([]byte, stateRecordLimit)
	for i := range padding {
		padding[i] = ' '
	}
	editionTestWrite(t, marker, string(padding[:stateRecordLimit-len(`{"edition":"wubi"}`)])+`{"edition":"wubi"}`)
	if edition, err := DeclaredByPackage(marker); err != nil || edition.ID != "wubi" {
		t.Fatalf("marker at the limit: %v %v", edition, err)
	}
	editionTestWrite(t, marker, string(padding)+`{"edition":"wubi"}`)
	if _, err := DeclaredByPackage(marker); err == nil {
		t.Fatal("a marker past the limit was accepted")
	}
}

// OfMacosBundle reads Contents/Resources/edition.json of the bundle the executable lives in (edition.rs:388-397).
func TestEditionAMacosBundleDeclaresItsEdition(t *testing.T) {
	contents := filepath.Join(t.TempDir(), "水杉五笔.app", "Contents")
	executable := filepath.Join(contents, "MacOS", "msime-mcp")
	editionTestWrite(t, executable, "")
	editionTestWrite(t, filepath.Join(contents, "Resources", PackageMarkerFile), `{"edition":"wubi"}`)
	editionTestResetPackages(t, editionTestExecutableAt(executable))
	if edition, err := OfMacosBundle(); err != nil || edition.ID != "wubi" {
		t.Fatalf("bundle: %v %v", edition, err)
	}
	// The result is kept for the process: a later change of the marker is not seen.
	editionTestWrite(t, filepath.Join(contents, "Resources", PackageMarkerFile), `{"edition":"klingon"}`)
	if edition, err := OfMacosBundle(); err != nil || edition.ID != "wubi" {
		t.Fatalf("cached bundle: %v %v", edition, err)
	}
	editionTestResetPackages(t, editionTestExecutableAt(executable))
	if edition, err := OfMacosBundle(); err == nil || err.Error() != "the package declares an edition this build does not know" {
		t.Fatalf("broken bundle: %v %v", edition, err)
	}
}

// An executable that cannot be located is an error, not full (edition.rs:388-389,435-436).
func TestEditionAnExecutableThatCannotBeLocatedIsAnError(t *testing.T) {
	editionTestResetPackages(t, func() (string, error) { return "", errors.New("no executable") })
	if _, err := OfMacosBundle(); err == nil || err.Error() != "cannot locate the running executable" {
		t.Fatalf("macOS: %v", err)
	}
	if _, err := OfWindowsPackage(); err == nil || err.Error() != "cannot locate the running executable" {
		t.Fatalf("Windows: %v", err)
	}
	if _, err := LinuxPackageIdentity(); err == nil || err.Error() != "cannot locate the running executable" {
		t.Fatalf("Linux: %v", err)
	}
	if identity := LinuxPackageIdentityOrFull(); identity != Full().Linux() {
		t.Fatalf("fallback identity %+v", identity)
	}
}

// The Windows Server directory and the Linux prefix's bin directory carry the declaration beside the executable (edition.rs:434-442); the two lookups are cached separately.
func TestEditionAPackageDeclaresItsEditionBesideTheExecutable(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "opt", "msime-linux-wubi", "bin")
	executable := filepath.Join(bin, "msime-mcp")
	editionTestWrite(t, executable, "")
	editionTestWrite(t, filepath.Join(bin, PackageMarkerFile), `{"edition":"wubi"}`)
	editionTestResetPackages(t, editionTestExecutableAt(executable))
	if identity, err := LinuxPackageIdentity(); err != nil || identity.ClientDirectory != "msime-client-wubi" {
		t.Fatalf("Linux: %v %v", identity, err)
	}
	if identity := LinuxPackageIdentityOrFull(); identity.Package != "msime-linux-wubi" {
		t.Fatalf("Linux or full: %+v", identity)
	}
	editionTestWrite(t, filepath.Join(bin, PackageMarkerFile), `{"edition":"pinyin"}`)
	if identity, err := WindowsPackageIdentity(); err != nil || identity.StateDirectory != "MSIME-Client-pinyin" {
		t.Fatalf("Windows: %v %v", identity, err)
	}
	if edition, err := OfLinuxPackage(); err != nil || edition.ID != "wubi" {
		t.Fatalf("cached Linux: %v %v", edition, err)
	}
	editionTestResetPackages(t, editionTestExecutableAt(executable))
	editionTestWrite(t, filepath.Join(bin, PackageMarkerFile), `{"edition":"klingon"}`)
	if _, err := OfWindowsPackage(); err == nil || err.Error() != "the package declares an edition this build does not know" {
		t.Fatalf("broken Windows: %v", err)
	}
	if identity := LinuxPackageIdentityOrFull(); identity != Full().Linux() {
		t.Fatalf("broken Linux falls back to %+v", identity)
	}
}
