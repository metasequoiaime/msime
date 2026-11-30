package resources_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"msime/core/resources"
)

// The verify half of publishes_complete_generation_and_verifies_cached_bytes (resources.rs:1238-1255): a published directory verifies, and damaged bytes are an integrity failure.
func TestResourceStoreVerifiesBytesAndRejectsDamage(t *testing.T) {
	directory := t.TempDir()
	spec := resourcesSpecification()
	resourcesWrite(t, filepath.Join(directory, "msime-pinyin.db"), []byte("fixture"))
	if err := resourcesVerify(directory, spec); err != nil {
		t.Fatal(err)
	}
	resourcesWrite(t, filepath.Join(directory, "msime-pinyin.db"), []byte("damaged"))
	if err := resourcesVerify(directory, spec); !errors.Is(err, resources.ErrIntegrity) {
		t.Fatalf("damaged: %v", err)
	}
}

// The verify half of rejects_truncated_oversized_and_wrong_digest_without_publishing (resources.rs:1256-1269).
func TestResourceStoreRejectsTruncatedOversizedAndWrongDigest(t *testing.T) {
	for _, data := range []string{"short", "fixture-extra", "invalid", ""} {
		directory := t.TempDir()
		resourcesWrite(t, filepath.Join(directory, "msime-pinyin.db"), []byte(data))
		if err := resourcesVerify(directory, resourcesSpecification()); !errors.Is(err, resources.ErrIntegrity) {
			t.Fatalf("%q: %v", data, err)
		}
	}
}

// A file larger than the copy buffer is hashed across reads, and a file one byte past its pinned size fails.
func TestResourceStoreVerifiesAcrossBufferBoundaries(t *testing.T) {
	data := make([]byte, 3*64*1024+17)
	for i := range data {
		data[i] = byte(i * 7)
	}
	spec := resourcesSpecification()
	spec.Artifacts[0] = resourcesFixtureArtifact("msime-pinyin.db", data)
	directory := t.TempDir()
	resourcesWrite(t, filepath.Join(directory, "msime-pinyin.db"), data)
	if err := resourcesVerify(directory, spec); err != nil {
		t.Fatal(err)
	}
	resourcesWrite(t, filepath.Join(directory, "msime-pinyin.db"), append(data, 0))
	if err := resourcesVerify(directory, spec); !errors.Is(err, resources.ErrIntegrity) {
		t.Fatalf("one byte more: %v", err)
	}
}

// resources.rs:1401-1416, with the files written directly instead of installed.
func TestResourceStoreVerificationAdmitsTheEngineHelpcodeDirectoryOnly(t *testing.T) {
	directory := t.TempDir()
	spec := resourcesSpecification()
	resourcesWrite(t, filepath.Join(directory, "msime-pinyin.db"), []byte("fixture"))
	helpcodes := filepath.Join(directory, "helpcodes")
	if err := os.Mkdir(helpcodes, 0o700); err != nil {
		t.Fatal(err)
	}
	resourcesWrite(t, filepath.Join(helpcodes, "helpcode.txt"), []byte("a=aa"))
	if err := resourcesVerify(directory, spec); err != nil {
		t.Fatal(err)
	}
	// A file by that name, or any other extra directory, is still not in the pinned set.
	if err := os.RemoveAll(helpcodes); err != nil {
		t.Fatal(err)
	}
	resourcesWrite(t, helpcodes, nil)
	err := resourcesVerify(directory, spec)
	var existing *resources.ExistingGenerationError
	if !errors.As(err, &existing) || existing.Detail != "helpcodes in "+directory+" is not in the pinned resource set" {
		t.Fatalf("helpcodes file: %v", err)
	}
	if err := os.Remove(helpcodes); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(directory, "extra"), 0o700); err != nil {
		t.Fatal(err)
	}
	err = resourcesVerify(directory, spec)
	if !errors.As(err, &existing) || existing.Detail != "extra in "+directory+" is a directory, not a file" {
		t.Fatalf("extra directory: %v", err)
	}
	if err.Error() != "existing resource generation has unexpected files: extra in "+directory+" is a directory, not a file" {
		t.Fatalf("message %q", err.Error())
	}
}

func TestResourceStoreVerifyReportsTheDirectoryShape(t *testing.T) {
	parent := t.TempDir()
	spec := resourcesSpecification()

	missing := filepath.Join(parent, "missing")
	var ioError *resources.IOError
	if err := resourcesVerify(missing, spec); !errors.As(err, &ioError) {
		t.Fatalf("missing directory: %v", err)
	}

	file := filepath.Join(parent, "file")
	resourcesWrite(t, file, []byte("fixture"))
	var existing *resources.ExistingGenerationError
	if err := resourcesVerify(file, spec); !errors.As(err, &existing) || existing.Detail != file+" is not a directory (file)" {
		t.Fatalf("file: %v", err)
	}

	empty := filepath.Join(parent, "empty")
	if err := os.Mkdir(empty, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := resourcesVerify(empty, spec); !errors.As(err, &existing) || existing.Detail != empty+" holds 0 of the 1 pinned resources, missing: msime-pinyin.db" {
		t.Fatalf("empty: %v", err)
	}

	resourcesWrite(t, filepath.Join(empty, "unexpected.db"), nil)
	if err := resourcesVerify(empty, spec); !errors.As(err, &existing) || existing.Detail != "unexpected.db in "+empty+" is not in the pinned resource set" {
		t.Fatalf("unexpected file: %v", err)
	}

	invalid := resourcesSpecification()
	invalid.SourceCommit = ""
	if err := resourcesVerify(empty, invalid); !errors.Is(err, resources.ErrInvalidManifest) {
		t.Fatalf("invalid specification: %v", err)
	}
}
