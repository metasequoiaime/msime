package sync

import (
	"bytes"
	"context"
	"encoding/base64"
	"image"
	"image/jpeg"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"uuid"

	"msime/core/account"
	"msime/core/skin/editor"
)

type reconcileLibrary struct {
	galleryPublisher
	packs       map[string]account.CandidateSkinPackage
	publishErr  error
	detail      account.CandidateSkinItem
	cancelOnGet bool
	sent        account.CandidateSkinContent
}

func (library *reconcileLibrary) Publish(ctx context.Context, id uuid.UUID, content account.CandidateSkinContent, visibility account.CandidateSkinVisibility, category *string) (account.CandidateSkinItem, error) {
	library.sent = content
	item, _ := library.galleryPublisher.Publish(ctx, id, content, visibility, category)
	if visibility != "private" || category != nil {
		return item, account.Invalid
	}
	return item, library.publishErr
}

func (library *reconcileLibrary) Replace(ctx context.Context, id uuid.UUID, content account.CandidateSkinContent) (account.CandidateSkinItem, error) {
	library.sent = content
	return library.galleryPublisher.Replace(ctx, id, content)
}

func (library *reconcileLibrary) Detail(_ context.Context, id uuid.UUID) (account.CandidateSkinItem, error) {
	library.calls = append(library.calls, "detail:"+id.String())
	return library.detail, nil
}

func (library *reconcileLibrary) Download(_ context.Context, id uuid.UUID) (account.CandidateSkinPackage, error) {
	library.calls = append(library.calls, "get:"+id.String())
	if library.cancelOnGet {
		library.loginValid = false
	}
	pack, ok := library.packs[id.String()]
	if !ok {
		return account.CandidateSkinPackage{}, account.NotFound
	}
	return pack, nil
}

func (library *reconcileLibrary) Unpublish(_ context.Context, id uuid.UUID) error {
	library.calls = append(library.calls, "delete:"+id.String())
	return account.NotFound
}

func fixturePackage(packageID, cloudID string) account.CandidateSkinPackage {
	manifest := strings.Replace(galleryManifest, "'synthetic-skin'", "'"+packageID+"'", 1)
	return account.CandidateSkinPackage{ID: cloudID, PackageID: packageID, Manifest: manifest, Files: map[string]string{"preview.png": galleryPNG}}
}

func installFixture(t *testing.T, root string, pack account.CandidateSkinPackage) {
	t.Helper()
	draft := editor.Draft{ID: pack.PackageID, Manifest: pack.Manifest, Files: pack.Files}
	if _, err := draft.Install(root, true); err != nil {
		t.Fatal(err)
	}
}

func withFixtureLibrary(library *reconcileLibrary) func() (syncLibrary, error) {
	library.loginValid = true
	return func() (syncLibrary, error) { return library, nil }
}

func fixtureDigest(t *testing.T, name, description string, pack account.CandidateSkinPackage) string {
	t.Helper()
	digest, err := candidateRequestDigest(name, description, pack.Manifest, pack.Files)
	if err != nil {
		t.Fatal(err)
	}
	return digest
}

func TestReconcileCopiesChangesAndPreservesPublicAndForeignPackages(t *testing.T) {
	root := filepath.Join(t.TempDir(), "skins")
	cloudGone := fixturePackage("cloud-gone", "11111111-1111-4111-8111-111111111111")
	localGone := fixturePackage("local-gone", "22222222-2222-4222-8222-222222222222")
	public := fixturePackage("public-kept", "33333333-3333-4333-8333-333333333333")
	foreign := fixturePackage("foreign", "44444444-4444-4444-8444-444444444444")
	cloudChanged := fixturePackage("cloud-changed", "55555555-5555-4555-8555-555555555555")
	localChanged := fixturePackage("local-changed", "66666666-6666-4666-8666-666666666666")
	for _, pack := range []account.CandidateSkinPackage{cloudGone, foreign, cloudChanged, localChanged} {
		installFixture(t, root, pack)
	}
	if err := os.WriteFile(filepath.Join(root, localChanged.PackageID, "skin.toml"), []byte(localChanged.Manifest+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	rows := []account.CandidateSkinLibraryEntry{
		{ID: localGone.ID, PackageID: localGone.PackageID, RequestSHA256: "same", Visibility: "private"},
		{ID: public.ID, PackageID: public.PackageID, RequestSHA256: "same", Visibility: "public"},
		{ID: cloudChanged.ID, PackageID: cloudChanged.PackageID, RequestSHA256: "cloud-change", Visibility: "private"},
		{ID: localChanged.ID, PackageID: localChanged.PackageID, RequestSHA256: "also-changed", Visibility: "private"},
	}
	if err := updatePublications(StatePath(root), func(state *publicationState) error {
		state.bindUser("synthetic")
		for _, pack := range []account.CandidateSkinPackage{cloudGone, localGone, public, cloudChanged, localChanged} {
			state.Packages[pack.PackageID] = syncedPublication{CloudID: pack.ID, CloudDigest: "same", LocalDigest: fixtureDigest(t, "", "", pack)}
		}
		state.Installed[foreign.PackageID] = foreign.ID
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	cloudChanged.Manifest = strings.Replace(cloudChanged.Manifest, "version = '1'", "version = '2'", 1)
	library := &reconcileLibrary{
		galleryPublisher: galleryPublisher{rows: rows},
		packs:            map[string]account.CandidateSkinPackage{cloudChanged.ID: cloudChanged},
		detail:           account.CandidateSkinItem{Name: "Existing title", Description: "Existing description"},
	}
	report, err := reconcile(context.Background(), root, NativeDrafts{}, withFixtureLibrary(library))
	if err != nil || !slices.Equal(report.Uploaded, []string{localChanged.PackageID}) ||
		!slices.Equal(report.Downloaded, []string{cloudChanged.PackageID}) ||
		!slices.Equal(report.DeletedLocal, []string{cloudGone.PackageID}) ||
		!slices.Equal(report.DeletedCloud, []string{localGone.PackageID}) ||
		!slices.Equal(report.Skipped, []SyncSkip{{PackageID: public.PackageID, Code: publicationKept}}) || report.Stopped != nil {
		t.Fatalf("report: %+v, %v", report, err)
	}
	if !slices.Equal(library.calls, []string{"list", "get:" + cloudChanged.ID, "detail:" + localChanged.ID, "replace", "delete:" + localGone.ID}) {
		t.Fatalf("requests: %v", library.calls)
	}
	if library.sent.Name != library.detail.Name || library.sent.Description != library.detail.Description ||
		library.sent.Manifest != localChanged.Manifest+"\n" {
		t.Fatalf("replace lost the listing or local content: %+v", library.sent)
	}
	state := readGalleryTestState(t, root)
	if len(state.Packages) != 3 || state.Installed[foreign.PackageID] != foreign.ID ||
		state.Packages[cloudChanged.PackageID].LocalDigest != fixtureDigest(t, "", "", cloudChanged) ||
		state.Packages[cloudChanged.PackageID].CloudDigest != "cloud-change" {
		t.Fatalf("recorded the wrong digests or associations: %+v", state)
	}
	if _, err := os.Stat(filepath.Join(root, cloudGone.PackageID)); !os.IsNotExist(err) {
		t.Fatalf("cloud deletion left local package: %v", err)
	}
	if actual, err := os.ReadFile(filepath.Join(root, cloudChanged.PackageID, "skin.toml")); err != nil || string(actual) != cloudChanged.Manifest {
		t.Fatalf("download did not install cloud content: %v", err)
	}
}

func TestReconcileStopsOnlyUploadsAndCanAdoptUnrecordedMatchingRow(t *testing.T) {
	for _, stopped := range []struct {
		failure account.Error
		code    string
	}{{account.RateLimited, account.RateLimited.Code()}, {account.Conflict, libraryLimit}} {
		t.Run(stopped.code, func(t *testing.T) {
			root := filepath.Join(t.TempDir(), "skins")
			for _, id := range []string{"a-create", "b-no-create"} {
				installFixture(t, root, fixturePackage(id, ""))
			}
			match := fixturePackage("c-match", galleryID)
			installFixture(t, root, match)
			pull := fixturePackage("d-pull", oldGalleryID)
			library := &reconcileLibrary{
				galleryPublisher: galleryPublisher{rows: []account.CandidateSkinLibraryEntry{
					{ID: match.ID, PackageID: match.PackageID, RequestSHA256: fixtureDigest(t, "Published", "", match)},
					{ID: pull.ID, PackageID: pull.PackageID, RequestSHA256: "changed"},
					{ID: "11111111-1111-4111-8111-111111111111", PackageID: match.PackageID, RequestSHA256: "older"},
				}},
				packs:      map[string]account.CandidateSkinPackage{pull.ID: pull},
				publishErr: stopped.failure,
				detail:     account.CandidateSkinItem{Name: "Published"},
			}
			report, err := reconcile(context.Background(), root, NativeDrafts{}, withFixtureLibrary(library))
			if err != nil || report.Stopped == nil || *report.Stopped != stopped.code ||
				len(report.Uploaded) != 0 || !slices.Equal(report.Downloaded, []string{pull.PackageID}) || len(report.Skipped) != 0 {
				t.Fatalf("report: %+v, %v", report, err)
			}
			if !slices.Equal(library.calls, []string{"list", "create", "detail:" + match.ID, "get:" + pull.ID}) {
				t.Fatalf("requests: %v", library.calls)
			}
			if got := readGalleryTestState(t, root).Packages[match.PackageID]; got.CloudID != match.ID {
				t.Fatalf("matching package did not adopt newest row: %+v", got)
			}
		})
	}
}

func TestReconcileProtectsMissingRootAndChangedLogin(t *testing.T) {
	root := filepath.Join(t.TempDir(), "skins")
	pack := fixturePackage("synthetic-skin", galleryID)
	if err := updatePublications(StatePath(root), func(state *publicationState) error {
		state.bindUser("synthetic")
		state.Packages[pack.PackageID] = syncedPublication{CloudID: pack.ID, CloudDigest: "same"}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	library := &reconcileLibrary{
		galleryPublisher: galleryPublisher{rows: []account.CandidateSkinLibraryEntry{
			{ID: pack.ID, PackageID: pack.PackageID, RequestSHA256: "same", Visibility: "private"},
		}},
		packs: map[string]account.CandidateSkinPackage{pack.ID: pack},
	}
	if _, err := reconcile(context.Background(), root, NativeDrafts{}, withFixtureLibrary(library)); err != account.Storage ||
		!slices.Equal(library.calls, []string{"list"}) {
		t.Fatalf("missing root: requests=%v err=%v", library.calls, err)
	}
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	library.rows[0].RequestSHA256 = "new"
	library.cancelOnGet = true
	if _, err := reconcile(context.Background(), root, NativeDrafts{}, withFixtureLibrary(library)); err != account.Cancelled {
		t.Fatalf("changed login: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, pack.PackageID)); !os.IsNotExist(err) {
		t.Fatalf("package installed after switching login: %v", err)
	}
	if got := readGalleryTestState(t, root).Packages[pack.PackageID].CloudDigest; got != "same" {
		t.Fatalf("old login changed digest to %q", got)
	}
}

func TestReconcileFallbackOnlyInstallsCurrentDraft(t *testing.T) {
	root := filepath.Join(t.TempDir(), "skins")
	installFixture(t, root, fixturePackage("a-create", ""))
	pack := fixturePackage("b-jpeg", galleryID)
	var jpg bytes.Buffer
	if err := jpeg.Encode(&jpg, image.NewGray(image.Rect(0, 0, 1, 1)), nil); err != nil {
		t.Fatal(err)
	}
	// 应用标记中的字节触发 Go 的保守扫描次数检查，完整 JPEG 仍然有效。
	scans := bytes.Repeat([]byte{0xff, 0xda}, 33)
	data := append([]byte{0xff, 0xd8, 0xff, 0xef, 0, byte(len(scans) + 2)}, scans...)
	data = append(data, jpg.Bytes()[2:]...)
	pack.Manifest = strings.ReplaceAll(pack.Manifest, "preview.png", "preview.jpg")
	pack.Files = map[string]string{"preview.jpg": base64.StdEncoding.EncodeToString(data)}
	pull := fixturePackage("c-png", oldGalleryID)
	library := &reconcileLibrary{
		galleryPublisher: galleryPublisher{rows: []account.CandidateSkinLibraryEntry{
			{ID: pack.ID, PackageID: pack.PackageID, RequestSHA256: "jpeg"},
			{ID: pull.ID, PackageID: pull.PackageID, RequestSHA256: "png"},
		}},
		packs: map[string]account.CandidateSkinPackage{pack.ID: pack, pull.ID: pull},
	}
	var drafts []string
	native := NativeDrafts{Install: func(draft editor.Draft) error {
		if draft.Files["preview.jpg"] != pack.Files["preview.jpg"] || draft.Manifest != pack.Manifest {
			t.Fatal("fallback lost the downloaded draft")
		}
		drafts = append(drafts, draft.ID)
		target := filepath.Join(root, draft.ID)
		if err := os.Mkdir(target, 0700); err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(target, "skin.toml"), []byte(draft.Manifest), 0600); err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(target, "preview.jpg"), data, 0600)
	}}
	report, err := reconcile(context.Background(), root, native, withFixtureLibrary(library))
	if err != nil || !slices.Equal(drafts, []string{pack.PackageID}) ||
		!slices.Equal(report.Uploaded, []string{"a-create"}) ||
		!slices.Equal(report.Downloaded, []string{pack.PackageID, pull.PackageID}) ||
		!slices.Equal(library.calls, []string{"list", "create", "get:" + pack.ID, "get:" + pull.ID}) {
		t.Fatalf("fallback replayed work or stopped the run: report=%+v native=%v requests=%v err=%v", report, drafts, library.calls, err)
	}
	state := readGalleryTestState(t, root)
	if len(state.Packages) != 3 || state.Packages[pack.PackageID].LocalDigest != fixtureDigest(t, "", "", pack) {
		t.Fatalf("fallback did not record the bytes it installed: %+v", state)
	}

	// 下一次对账中的旧格式 JPEG 走只读检查，已经同步的三个包无需再次传输。
	library.rows = nil
	library.calls = nil
	for id, entry := range state.Packages {
		library.rows = append(library.rows, account.CandidateSkinLibraryEntry{ID: entry.CloudID, PackageID: id, RequestSHA256: entry.CloudDigest})
	}
	var checked []string
	native.Check = func(draft editor.Draft) error {
		if draft.Manifest != pack.Manifest || draft.Files["preview.jpg"] != pack.Files["preview.jpg"] {
			t.Fatal("fallback check lost the installed draft")
		}
		checked = append(checked, draft.ID)
		return nil
	}
	report, err = reconcile(context.Background(), root, native, withFixtureLibrary(library))
	if err != nil || !slices.Equal(checked, []string{pack.PackageID}) || !slices.Equal(library.calls, []string{"list"}) ||
		!slices.Equal(drafts, []string{pack.PackageID}) || len(report.Skipped) != 0 {
		t.Fatalf("unchanged JPEG needed more than a check: report=%+v checked=%v requests=%v err=%v", report, checked, library.calls, err)
	}
}
