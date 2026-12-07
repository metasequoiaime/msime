package msime

import (
	"bytes"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// embedRustCrates are the crates whose include_str! calls the embed set follows.
var embedRustCrates = []string{
	"crates/client-core",
	"crates/client-providers",
	"crates/host-api",
}

// embedResourceLockPatterns are the //go:embed patterns of ResourceLocks, repeated here so the test can compare them with the files on disk.
var embedResourceLockPatterns = []string{
	"resources/*.lock.json",
	"resources/editions/*.lock.json",
	"resources/grammar-models.catalog.json",
}

// embedPlatformVersionFiles are the files PlatformVersions embeds.
var embedPlatformVersionFiles = []string{
	"platforms/macos/version.txt",
	"platforms/windows/version.txt",
	"platforms/linux/version.txt",
	"platforms/android/version.txt",
	"platforms/ios/version.txt",
}

// embedIncludePlain matches include_str!("<path>") and include_bytes!("<path>"), with the literal path relative to the source file, across line breaks.
var embedIncludePlain = regexp.MustCompile(`include_(?:str|bytes)!\(\s*"([^"]+)"`)

// embedIncludeManifest matches include_str!(concat!(env!("CARGO_MANIFEST_DIR"), "<path>")), with the path relative to the crate root.
var embedIncludeManifest = regexp.MustCompile(`include_(?:str|bytes)!\(\s*concat!\(\s*env!\(\s*"CARGO_MANIFEST_DIR"\s*\)\s*,\s*"([^"]+)"`)

// embedRustIncludes returns the repository-relative paths of every file the Rust sources of embedRustCrates include, sorted and without duplicates.
func embedRustIncludes(t *testing.T) []string {
	t.Helper()
	var found []string
	for _, crate := range embedRustCrates {
		err := filepath.WalkDir(filepath.FromSlash(crate), func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				if d.Name() == "target" {
					return filepath.SkipDir
				}
				return nil
			}
			if !strings.HasSuffix(p, ".rs") {
				return nil
			}
			src, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			dir := path.Dir(filepath.ToSlash(p))
			for _, m := range embedIncludePlain.FindAllSubmatch(src, -1) {
				found = append(found, path.Join(dir, string(m[1])))
			}
			for _, m := range embedIncludeManifest.FindAllSubmatch(src, -1) {
				found = append(found, path.Join(crate, string(m[1])))
			}
			return nil
		})
		if err != nil {
			t.Fatalf("scan %s: %v", crate, err)
		}
	}
	for _, p := range found {
		if strings.HasPrefix(p, "../") {
			t.Fatalf("include path %s leaves the repository", p)
		}
	}
	slices.Sort(found)
	return slices.Compact(found)
}

// embedIsTracked reports whether the embed set must carry an included path: resource locks and catalogs at any depth under resources/, and the edition contract.
func embedIsTracked(p string) bool {
	if p == "shared/contracts/editions.json" {
		return true
	}
	return strings.HasPrefix(p, "resources/") && (strings.HasSuffix(p, ".lock.json") || strings.HasSuffix(p, ".catalog.json"))
}

func embedReadDisk(t *testing.T, p string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.FromSlash(p))
	if err != nil {
		t.Fatalf("read %s from disk: %v", p, err)
	}
	return data
}

func embedFiles(t *testing.T, fsys fs.FS) []string {
	t.Helper()
	var files []string
	err := fs.WalkDir(fsys, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() {
			files = append(files, p)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk embedded files: %v", err)
	}
	slices.Sort(files)
	return files
}

func TestEmbedEditionsJSONMatchesDisk(t *testing.T) {
	if len(EditionsJSON) == 0 {
		t.Fatal("EditionsJSON is empty")
	}
	if !bytes.Equal(EditionsJSON, embedReadDisk(t, "shared/contracts/editions.json")) {
		t.Fatal("EditionsJSON differs from shared/contracts/editions.json on disk")
	}
}

func TestEmbedGoogleCallbackMatchesOriginalPage(t *testing.T) {
	if GoogleCallbackTemplate == "" || !bytes.Equal([]byte(GoogleCallbackTemplate), embedReadDisk(t, "crates/client-services/src/account/google_callback.html")) {
		t.Fatal("embedded Google callback page differs from the original template")
	}
}

func TestEmbedResourceLocksMatchDisk(t *testing.T) {
	var onDisk []string
	for _, pattern := range embedResourceLockPatterns {
		matches, err := filepath.Glob(filepath.FromSlash(pattern))
		if err != nil {
			t.Fatalf("glob %s: %v", pattern, err)
		}
		if len(matches) == 0 {
			t.Fatalf("pattern %s matches no file on disk", pattern)
		}
		for _, m := range matches {
			onDisk = append(onDisk, filepath.ToSlash(m))
		}
	}
	slices.Sort(onDisk)
	embedded := embedFiles(t, ResourceLocks)
	if !slices.Equal(embedded, onDisk) {
		t.Fatalf("ResourceLocks holds %v, the embed patterns match %v on disk", embedded, onDisk)
	}
	for _, p := range embedded {
		data, err := fs.ReadFile(ResourceLocks, p)
		if err != nil {
			t.Fatalf("read embedded %s: %v", p, err)
		}
		if !bytes.Equal(data, embedReadDisk(t, p)) {
			t.Errorf("embedded %s differs from the file on disk", p)
		}
	}
}

func TestEmbedPlatformVersionsMatchDisk(t *testing.T) {
	want := slices.Clone(embedPlatformVersionFiles)
	slices.Sort(want)
	if got := embedFiles(t, PlatformVersions); !slices.Equal(got, want) {
		t.Fatalf("PlatformVersions holds %v, want %v", got, want)
	}
	for _, p := range want {
		data, err := fs.ReadFile(PlatformVersions, p)
		if err != nil {
			t.Fatalf("read embedded %s: %v", p, err)
		}
		if len(bytes.TrimSpace(data)) == 0 {
			t.Errorf("embedded %s is empty", p)
		}
		if !bytes.Equal(data, embedReadDisk(t, p)) {
			t.Errorf("embedded %s differs from the file on disk", p)
		}
	}
}

func TestEmbedCoversRustIncludes(t *testing.T) {
	includes := embedRustIncludes(t)
	// Guard against a scan that silently finds nothing: these are includes the crates are known to have (crates/client-core/src/edition.rs:19, crates/client-providers/src/resource_packs.rs:26 and :40, crates/client-core/src/edition.rs:270, crates/host-api/src/dispatch/ext/support.rs:22-28).
	known := []string{
		"shared/contracts/editions.json",
		"resources/desktop-dictionary.lock.json",
		"resources/grammar-models.catalog.json",
		"resources/editions/japanese.lock.json",
	}
	known = append(known, embedPlatformVersionFiles...)
	for _, p := range known {
		if _, ok := slices.BinarySearch(includes, p); !ok {
			t.Errorf("the scan of %v did not find the known include %s", embedRustCrates, p)
		}
	}
	tracked := 0
	for _, p := range includes {
		if !embedIsTracked(p) {
			continue
		}
		tracked++
		if p == "shared/contracts/editions.json" {
			continue
		}
		if _, err := fs.Stat(ResourceLocks, p); err != nil {
			t.Errorf("Rust includes %s but ResourceLocks does not embed it; add it to the //go:embed patterns in embed.go", p)
		}
	}
	if tracked == 0 {
		t.Fatal("the scan found no lock, catalog or editions.json include")
	}
}

func TestEmbedTrackedPathFilter(t *testing.T) {
	cases := map[string]bool{
		"shared/contracts/editions.json":          true,
		"resources/desktop-dictionary.lock.json":  true,
		"resources/editions/wubi.lock.json":       true,
		"resources/grammar-models.catalog.json":   true,
		"resources/future/new-model.lock.json":    true,
		"resources/keyboard-skin-presets.json":    false,
		"resources/local-asr-models.json":         false,
		"shared/contracts/ai-endpoint/cases.json": false,
		"platforms/macos/version.txt":             false,
	}
	for p, want := range cases {
		if got := embedIsTracked(p); got != want {
			t.Errorf("embedIsTracked(%q) = %v, want %v", p, got, want)
		}
	}
}
