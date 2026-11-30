//go:build unix

package resources_test

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"msime/core/base/pathtrust/pathtrusttest"
	"msime/core/resources"
)

// resources.rs:1106-1121: a symbolic link standing in for an on-demand file keeps the full set, and verification then fails.
func TestResourceSetASymlinkedOnDemandFileStillFailsVerification(t *testing.T) {
	directory := t.TempDir()
	resourcesWriteCore(t, directory)
	target := filepath.Join(t.TempDir(), "msime-japanese.dat")
	resourcesWrite(t, target, []byte("japanese"))
	if err := os.Symlink(target, filepath.Join(directory, "msime-japanese.dat")); err != nil {
		t.Fatal(err)
	}
	spec := resourcesDesktopSpecification()
	shipped := spec.AsShippedIn(directory, resources.OnDemandJapaneseArtifacts[:])
	if !slices.Equal(resourcesNames(shipped), resourcesNames(spec)) {
		t.Fatalf("shipped %v", resourcesNames(shipped))
	}
	err := resourcesVerify(directory, shipped)
	var existing *resources.ExistingGenerationError
	if !errors.As(err, &existing) || existing.Detail != "msime-japanese.dat in "+directory+" is a symlink, not a file" {
		t.Fatalf("verify: %v", err)
	}
}

// resources.rs:1288-1303.
func TestResourceStoreVerifyRejectsASymlinkedAncestor(t *testing.T) {
	outside := t.TempDir()
	outsideRoot := filepath.Join(outside, "resources")
	if err := os.Mkdir(outsideRoot, 0o700); err != nil {
		t.Fatal(err)
	}
	resourcesWrite(t, filepath.Join(outsideRoot, "msime-pinyin.db"), []byte("fixture"))
	linked := filepath.Join(t.TempDir(), "linked")
	if err := pathtrusttest.UntrustedSymlink(outside, linked); err != nil {
		t.Fatal(err)
	}
	directory := filepath.Join(linked, "resources")
	var ioError *resources.IOError
	if err := resourcesVerify(directory, resourcesSpecification()); !errors.As(err, &ioError) {
		t.Fatalf("verify: %v", err)
	}
}

// resources.rs:1305-1319.
func TestVerifiedMarkerDescriptionRejectsASymlinkedDirectory(t *testing.T) {
	outside := t.TempDir()
	resourcesWrite(t, filepath.Join(outside, "msime-pinyin.db"), []byte("fixture"))
	linked := filepath.Join(t.TempDir(), "resources")
	if err := pathtrusttest.UntrustedSymlink(outside, linked); err != nil {
		t.Fatal(err)
	}
	marker, err := resources.DescribeVerifiedMarker(linked, resourcesSpecification())
	var ioError *resources.IOError
	if !errors.As(err, &ioError) || marker != nil {
		t.Fatalf("describe: %+v, %v", marker, err)
	}
}

// The symbolic-link half of marker_misses_unpinned_entries_and_symlinked_artifacts (resources.rs:1525-1537).
func TestVerifiedMarkerMissesASymlinkedArtifact(t *testing.T) {
	directory := t.TempDir()
	spec := resourcesSpecification()
	target := filepath.Join(t.TempDir(), "target.db")
	resourcesWrite(t, target, []byte("fixture"))
	if err := os.Symlink(target, filepath.Join(directory, "msime-pinyin.db")); err != nil {
		t.Fatal(err)
	}
	if marker := resourcesDescribe(t, directory, spec); marker != nil {
		t.Fatalf("described %+v", marker)
	}
}

// The read half of the symbolic-link part of an_unusable_marker_falls_back_to_hashing (resources.rs:1565-1583).
func TestVerifiedMarkerASymlinkedMarkerIsACacheMiss(t *testing.T) {
	directory := t.TempDir()
	resourceDirectory := filepath.Join(directory, "resources")
	if err := os.Mkdir(resourceDirectory, 0o700); err != nil {
		t.Fatal(err)
	}
	resourcesWrite(t, filepath.Join(resourceDirectory, "msime-pinyin.db"), []byte("fixture"))
	marker := resourcesDescribe(t, resourceDirectory, resourcesSpecification())
	outside := filepath.Join(directory, "outside-marker.json")
	resourcesWriteMarker(t, outside, marker)
	path := filepath.Join(directory, "verified-resources.json")
	if err := os.Symlink(outside, path); err != nil {
		t.Fatal(err)
	}
	if read := resources.ReadVerifiedMarker(path); read != nil {
		t.Fatalf("read %+v through a symbolic link", read)
	}
	if read := resources.ReadVerifiedMarker(outside); !read.Equal(marker) {
		t.Fatalf("the real marker read as %+v", read)
	}
}

// resources.rs:1615-1636.
func TestVerifiedMarkerReadIgnoresASymlinkedParent(t *testing.T) {
	root := t.TempDir()
	resourceDirectory := filepath.Join(root, "resources")
	if err := os.Mkdir(resourceDirectory, 0o700); err != nil {
		t.Fatal(err)
	}
	resourcesWrite(t, filepath.Join(resourceDirectory, "msime-pinyin.db"), []byte("fixture"))
	marker := resourcesDescribe(t, resourceDirectory, resourcesSpecification())
	outside := t.TempDir()
	resourcesWriteMarker(t, filepath.Join(outside, "verified-resources.json"), marker)
	linked := filepath.Join(root, "linked")
	if err := pathtrusttest.UntrustedSymlink(outside, linked); err != nil {
		t.Fatal(err)
	}
	if read := resources.ReadVerifiedMarker(filepath.Join(linked, "verified-resources.json")); read != nil {
		t.Fatalf("read %+v below a symbolic link", read)
	}
}
