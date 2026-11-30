package sync

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"uuid"

	"msime/core/account"
)

type galleryPublisher struct {
	calls      []string
	rows       []account.CandidateSkinLibraryEntry
	loginValid bool
}

func (*galleryPublisher) UserID() string { return "synthetic" }

func (g *galleryPublisher) WithCurrentLogin(operation func() error) error {
	if !g.loginValid {
		return account.Cancelled
	}
	return operation()
}

func (g *galleryPublisher) List(context.Context) ([]account.CandidateSkinLibraryEntry, error) {
	g.calls = append(g.calls, "list")
	return g.rows, nil
}

func (g *galleryPublisher) Publish(_ context.Context, id uuid.UUID, _ account.CandidateSkinContent, visibility account.CandidateSkinVisibility, category *string) (account.CandidateSkinItem, error) {
	g.calls = append(g.calls, "create")
	return account.CandidateSkinItem{ID: id.String(), Visibility: visibility, Category: category}, nil
}

func (g *galleryPublisher) Replace(_ context.Context, id uuid.UUID, _ account.CandidateSkinContent) (account.CandidateSkinItem, error) {
	g.calls = append(g.calls, "replace")
	return account.CandidateSkinItem{ID: id.String(), Visibility: "private"}, nil
}

func (g *galleryPublisher) SetVisibility(_ context.Context, id uuid.UUID, visibility account.CandidateSkinVisibility) (account.CandidateSkinItem, error) {
	g.calls = append(g.calls, "visibility")
	return account.CandidateSkinItem{ID: id.String(), Visibility: visibility}, nil
}

func (g *galleryPublisher) SetCategory(_ context.Context, id uuid.UUID, category string) (account.CandidateSkinItem, error) {
	g.calls = append(g.calls, "category")
	return account.CandidateSkinItem{ID: id.String(), Visibility: "public", Category: &category}, nil
}

func TestPublishSkinUpdatesExistingRowAndPersistsDigests(t *testing.T) {
	root := filepath.Join(t.TempDir(), "skins")
	directory := filepath.Join(root, "synthetic-skin")
	if err := os.MkdirAll(directory, 0700); err != nil {
		t.Fatal(err)
	}
	manifest := galleryManifest + "\n[license]\nassets = 'CC-BY-4.0'\n"
	if err := os.WriteFile(filepath.Join(directory, "skin.toml"), []byte(manifest), 0600); err != nil {
		t.Fatal(err)
	}
	pack := account.CandidateSkinPackage{ID: galleryID, PackageID: "synthetic-skin", Manifest: manifest, Files: map[string]string{"preview.png": galleryPNG}}
	if err := InstallDownloaded(root, pack, true); err != nil {
		t.Fatal(err)
	}
	gallery := &galleryPublisher{
		loginValid: true,
		rows:       []account.CandidateSkinLibraryEntry{{ID: oldGalleryID, PackageID: pack.PackageID}},
	}
	category := "minimal"
	request := PublishRequest{PackageID: pack.PackageID, ID: uuid.MustParse(galleryID), Name: "Synthetic", Description: "example", Visibility: "public", Category: &category}
	item, err := publishSkin(context.Background(), root, request, func() (candidatePublisher, error) { return gallery, nil })
	if err != nil || item.ID != oldGalleryID || !slices.Equal(gallery.calls, []string{"list", "replace", "visibility", "category"}) {
		t.Fatalf("operation order or row: id=%s actions=%v err=%v", item.ID, gallery.calls, err)
	}
	state := readGalleryTestState(t, root)
	saved := state.Packages[request.PackageID]
	if state.UserID != "synthetic" || len(state.Installed) != 0 || saved.CloudID != oldGalleryID ||
		saved.LocalDigest != "b3a81bd112a7927ddb69e6f637440603765c457853b548091f2df17913a0e3ea" || saved.CloudDigest != "5781f9e00f3e31796792ed04e7d0ba5f660ed90dc16717152f05771771bf2125" {
		t.Fatalf("publish state: %+v", state)
	}
	gallery.loginValid = false
	request.Name = "Changed"
	if _, err := publishSkin(context.Background(), root, request, func() (candidatePublisher, error) { return gallery, nil }); err != account.Cancelled {
		t.Fatalf("publish after login changed: %v", err)
	}
	if got := readGalleryTestState(t, root).Packages[request.PackageID]; got != saved {
		t.Fatalf("old login wrote new sync state: %+v", got)
	}
}
