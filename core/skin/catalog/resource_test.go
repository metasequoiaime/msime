package catalog

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// resourceTestManifest stands for a manifest catalog::load accepts; resourceTestCheck accepts exactly the packages that hold it, in place of the Rust loader.
const resourceTestManifest = "valid"

func resourceTestCheck(root, id string) bool {
	data, err := os.ReadFile(filepath.Join(root, id, "skin.toml"))
	return err == nil && string(data) == resourceTestManifest
}

// resourceTestPackage is resource_package of the Rust tests: an installed package "sample" with an images directory.
func resourceTestPackage(t *testing.T, root string) string {
	t.Helper()
	skin := filepath.Join(root, "sample")
	if err := os.MkdirAll(filepath.Join(skin, "images"), 0o700); err != nil {
		t.Fatal(err)
	}
	resourceTestWrite(t, filepath.Join(skin, "skin.toml"), []byte(resourceTestManifest))
	return skin
}

func resourceTestWrite(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
}

// TestResourceReaderPreservesBytesAndAssignsSupportedContentTypes is resource_reader_preserves_bytes_and_assigns_supported_content_types (crates/client-services/src/skin/catalog/tests.rs:825-851).
func TestResourceReaderPreservesBytesAndAssignsSupportedContentTypes(t *testing.T) {
	root := t.TempDir()
	skin := resourceTestPackage(t, root)
	for _, c := range [][2]string{
		{"css", "text/css; charset=utf-8"},
		{"PNG", "image/png"},
		{"apng", "image/png"},
		{"jpg", "image/jpeg"},
		{"jpeg", "image/jpeg"},
		{"gif", "image/gif"},
		{"webp", "image/webp"},
		{"svg", "image/svg+xml"},
		{"ico", "image/x-icon"},
		{"bmp", "image/bmp"},
		{"avif", "image/avif"},
		{"woff", "font/woff"},
		{"woff2", "font/woff2"},
		{"ttf", "font/ttf"},
		{"otf", "font/otf"},
	} {
		relative := "images/sample." + c[0]
		resourceTestWrite(t, filepath.Join(skin, relative), []byte{0, 1, 255})
		got, err := ReadResource(root, "sample", relative, resourceTestCheck)
		if err != nil || got.ContentType != c[1] || !bytes.Equal(got.Bytes, []byte{0, 1, 255}) {
			t.Errorf("%s: %+v, %v", relative, got, err)
		}
	}
	// The text after the last dot decides, the whole name when it has none.
	if got, ok := ResourceContentType("css"); !ok || got != "text/css; charset=utf-8" {
		t.Errorf("css without a dot: %q %v", got, ok)
	}
}

// TestResourceStylesheetReaderAcceptsOnlyPackageLocalUTF8CSS is stylesheet_reader_accepts_only_package_local_utf8_css (tests.rs:853-881).
func TestResourceStylesheetReaderAcceptsOnlyPackageLocalUTF8CSS(t *testing.T) {
	root := t.TempDir()
	skin := resourceTestPackage(t, root)
	resourceTestWrite(t, filepath.Join(skin, "styles", "imported.css"), []byte("\xEF\xBB\xBF.imported {}"))
	resourceTestWrite(t, filepath.Join(skin, "styles", "broken.css"), []byte{0xff, 0xfe})
	resourceTestWrite(t, filepath.Join(skin, "styles", "image.png"), []byte("not-an-image-decoder-test"))
	resourceTestWrite(t, filepath.Join(skin, "styles", "twice.css"), []byte("\xEF\xBB\xBF\xEF\xBB\xBF.twice {}"))
	resourceTestWrite(t, filepath.Join(skin, "styles", "empty.css"), nil)
	for relative, want := range map[string]string{
		"styles/imported.css": ".imported {}",
		"styles/twice.css":    "\ufeff.twice {}",
		"styles/empty.css":    "",
	} {
		if got, err := ReadStylesheet(root, "sample", relative, resourceTestCheck); err != nil || got != want {
			t.Errorf("%s: %q, %v", relative, got, err)
		}
	}
	for relative, want := range map[string]error{
		"styles/broken.css": ErrResourceInvalidEncoding,
		"styles/image.png":  ErrResourceUnsupportedType,
		"../outside.css":    ErrResourceInvalidPath,
	} {
		if _, err := ReadStylesheet(root, "sample", relative, resourceTestCheck); !errors.Is(err, want) {
			t.Errorf("%s: %v, want %v", relative, err, want)
		}
	}
}

// TestResourceReaderRejectsPathsURLsAndNonAssetTypes is resource_reader_rejects_paths_urls_and_non_asset_types (tests.rs:883-922), with the id and length bounds.
func TestResourceReaderRejectsPathsURLsAndNonAssetTypes(t *testing.T) {
	root := t.TempDir()
	resourceTestPackage(t, root)
	long := string(bytes.Repeat([]byte("a"), 253)) + ".png"
	for _, relative := range []string{"", "../sample.png", "/sample.png", "C:/sample.png", `images\sample.png`, "images//sample.png", "./sample.png", "%2e%2e/sample.png", "https://example.invalid/a.png", "sample.png?x=1", "images/", long} {
		if _, err := ReadResource(root, "sample", relative, resourceTestCheck); !errors.Is(err, ErrResourceInvalidPath) {
			t.Errorf("%q: %v", relative, err)
		}
	}
	for _, id := range []string{"../sample", "", "Sample", "-sample", string(bytes.Repeat([]byte("a"), 65))} {
		if _, err := ReadResource(root, id, "sample.png", resourceTestCheck); !errors.Is(err, ErrResourceInvalidPath) {
			t.Errorf("id %q: %v", id, err)
		}
	}
	for _, relative := range []string{"skin.toml", "code.js", "page.html", "settings.json", "program.exe", "unknown"} {
		if _, err := ReadResource(root, "sample", relative, resourceTestCheck); !errors.Is(err, ErrResourceUnsupportedType) {
			t.Errorf("%q: %v", relative, err)
		}
	}
}

// TestResourceReaderRequiresCurrentValidManifest is resource_reader_requires_current_valid_manifest (tests.rs:924-940): the package check runs on every read.
func TestResourceReaderRequiresCurrentValidManifest(t *testing.T) {
	root := t.TempDir()
	skin := resourceTestPackage(t, root)
	resourceTestWrite(t, filepath.Join(skin, "sample.png"), []byte("synthetic"))
	if _, err := ReadResource(root, "sample", "sample.png", resourceTestCheck); err != nil {
		t.Fatal(err)
	}
	resourceTestWrite(t, filepath.Join(skin, "skin.toml"), []byte("invalid"))
	if _, err := ReadResource(root, "sample", "sample.png", resourceTestCheck); !errors.Is(err, ErrResourceInvalidPackage) {
		t.Errorf("invalid manifest: %v", err)
	}
	if _, err := ReadResource(root, "absent", "sample.png", resourceTestCheck); !errors.Is(err, ErrResourceInvalidPackage) {
		t.Errorf("absent package: %v", err)
	}
	// A package folder that is a file is no package, and the check is not asked.
	resourceTestWrite(t, filepath.Join(root, "file"), []byte("x"))
	asked := false
	if _, err := ReadResource(root, "file", "sample.png", func(string, string) bool { asked = true; return true }); !errors.Is(err, ErrResourceInvalidPackage) || asked {
		t.Errorf("file package: %v, asked %v", err, asked)
	}
}

// TestResourceReaderRejectsMissingDirectoryAndOversizedAssets is resource_reader_rejects_missing_directory_and_oversized_assets (tests.rs:942-966).
func TestResourceReaderRejectsMissingDirectoryAndOversizedAssets(t *testing.T) {
	root := t.TempDir()
	skin := resourceTestPackage(t, root)
	if _, err := ReadResource(root, "sample", "absent.png", resourceTestCheck); !errors.Is(err, ErrResourceUnavailable) {
		t.Errorf("absent: %v", err)
	}
	if err := os.Mkdir(filepath.Join(skin, "directory.png"), 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadResource(root, "sample", "directory.png", resourceTestCheck); !errors.Is(err, ErrResourceUnavailable) {
		t.Errorf("directory: %v", err)
	}
	large := filepath.Join(skin, "large.png")
	resourceTestWrite(t, large, nil)
	if err := os.Truncate(large, MaxResourceBytes); err != nil {
		t.Fatal(err)
	}
	if got, err := ReadResource(root, "sample", "large.png", resourceTestCheck); err != nil || len(got.Bytes) != MaxResourceBytes {
		t.Errorf("at the limit: %d, %v", len(got.Bytes), err)
	}
	if err := os.Truncate(large, MaxResourceBytes+1); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadResource(root, "sample", "large.png", resourceTestCheck); !errors.Is(err, ErrResourceTooLarge) {
		t.Errorf("above the limit: %v", err)
	}
}
