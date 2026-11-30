package sync

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"uuid"

	"msime/core/account"
	"msime/core/base/serde"
	"msime/core/skin/editor"
)

const galleryID = "aaaabbbb-1234-4321-aaaa-123456789abc"
const oldGalleryID = "dddddddd-2222-4444-aaaa-000000000001"

const galleryManifest = `schema_version = 1
id = 'synthetic-skin'
name = 'Synthetic'
version = '1'
base = 'system'
preview = 'preview.png'
[supports]
themes = ['light']
layouts = ['horizontal']
[candidate_window]
min_width_dip = 0
`

const galleryPNG = "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR4nGNgYGBgAAAABQABpfZFQAAAAABJRU5ErkJggg=="

func TestInstallDownloadedPreservesExistingFolderAndRecordsOrigin(t *testing.T) {
	root := filepath.Join(t.TempDir(), "skins")
	manifest := filepath.Join(root, "synthetic-skin", "skin.toml")
	pack := account.CandidateSkinPackage{ID: galleryID, PackageID: "synthetic-skin", Manifest: galleryManifest, Files: map[string]string{"preview.png": galleryPNG}}
	if err := os.WriteFile(StatePath(root), []byte(`{"user_id":"synthetic","packages":{"synthetic-skin":{"cloud_id":"`+oldGalleryID+`","cloud_digest":"","local_digest":""}}}`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := InstallDownloaded(root, pack, false); err != nil {
		t.Fatal(err)
	}
	state := readGalleryTestState(t, root)
	if state.UserID != "synthetic" || len(state.Packages) != 0 || state.Installed[pack.PackageID] != galleryID {
		t.Fatalf("state after installation: %+v", state)
	}
	pack.ID = oldGalleryID
	for _, tc := range []struct {
		replace bool
		preview string
		want    string
	}{
		{false, galleryPNG, "candidate_skin_exists"},
		{true, "not-a-png", "candidate_skin_image_invalid"},
	} {
		pack.Files["preview.png"] = tc.preview
		var failure *editor.Failure
		if err := InstallDownloaded(root, pack, tc.replace); !errors.As(err, &failure) || failure.Code != tc.want {
			t.Fatalf("failed replacement: %v, want %s", err, tc.want)
		}
		if data, err := os.ReadFile(manifest); err != nil || string(data) != galleryManifest {
			t.Fatalf("failed replacement altered manifest: %v", err)
		}
		if got := readGalleryTestState(t, root).Installed[pack.PackageID]; got != galleryID {
			t.Fatalf("failed replacement changed origin: %s", got)
		}
	}
}

func TestUnpublishForgetsOnlySyncedRowAfterSuccessOrNotFound(t *testing.T) {
	root := filepath.Join(t.TempDir(), "skins")
	if err := os.MkdirAll(filepath.Join(root, "one"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(StatePath(root), []byte(`{"user_id":"synthetic","packages":{"one":{"cloud_id":"`+galleryID+`","cloud_digest":"","local_digest":""},"two":{"cloud_id":"`+oldGalleryID+`","cloud_digest":"","local_digest":""}},"installed":{"one":"`+galleryID+`"}}`), 0600); err != nil {
		t.Fatal(err)
	}
	id := uuid.MustParse(galleryID)
	if err := Unpublish(root, id, func() error { return account.Forbidden }); err != account.Forbidden {
		t.Fatalf("refused unpublish: %v", err)
	}
	if state := readGalleryTestState(t, root); len(state.Packages) != 2 {
		t.Fatalf("refused unpublish changed state: %+v", state)
	}
	if err := Unpublish(root, id, func() error { return account.NotFound }); err != nil {
		t.Fatal(err)
	}
	state := readGalleryTestState(t, root)
	if len(state.Packages) != 1 || state.Packages["two"].CloudID != oldGalleryID || state.Installed["one"] != galleryID {
		t.Fatalf("unpublish altered unrelated state: %+v", state)
	}
	if _, err := os.Stat(filepath.Join(root, "one")); err != nil {
		t.Fatalf("unpublish removed local folder: %v", err)
	}
}

func readGalleryTestState(t *testing.T, root string) publicationState {
	t.Helper()
	data, err := os.ReadFile(StatePath(root))
	if err != nil {
		t.Fatal(err)
	}
	var state publicationState
	if err := serde.Parse(data, &state); err != nil {
		t.Fatal(err)
	}
	return state
}
