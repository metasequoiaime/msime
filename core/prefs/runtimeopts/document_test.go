package runtimeopts

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"msime/core/skin/catalog"
)

// The tests of crates/client-services/src/skin/linux_runtime_options/tests.rs, with the catalogs scan lists for the manifests they write (see runtimeoptsTestSummary).

// documentTestSkin is write_skin of the skin tests (tests.rs:5-12), which declares more colours than the file tests' one.
func documentTestSkin(id, name, surface string) catalog.SkinSummary {
	return runtimeoptsTestSummary(id, name,
		catalog.CandidatePalette{Surface: new(surface), Selected: new("#ff69b4"), Text: new("#301020"), Number: new("#605060"), Accent: new("#ff1493"), Hover: new("#ffe4ec")},
		catalog.CandidatePalette{Surface: new("#301020"), Text: new("#ffe4e1"), Border: new("#ff000080"), Number: new("#c0a0b0"), Accent: new("#ff69b4"), Hover: new("#402030")},
	)
}

// documentTestRoundedSkin is write_rounded_skin (tests.rs:75-97): a package with a 4 DIP row radius, and when styled a background image and a whole set of toolbar colours, which scan normalizes.
func documentTestRoundedSkin(id string, styled bool) catalog.SkinSummary {
	summary := documentTestSkin(id, id+" 名字", "#fff0f5")
	summary.ItemCornerRadiusDip = new(4.0)
	if !styled {
		return summary
	}
	summary.Background = &catalog.SkinBackground{Image: "background.png", Fit: catalog.BackgroundFitCover, Opacity: 0.5}
	toolbar := catalog.ToolbarPalette{Background: new("#141B33"), Border: new("#5B9BFF61"), Handle: new("#5B9BFF"), Divider: new("#5B9BFF47"), Icon: new("#E3EAFF"), Hover: new("#5B9BFF33")}
	summary.Toolbar = catalog.SkinToolbar{Light: toolbar, Dark: toolbar}
	return summary
}

// documentTestSurface is surface (tests.rs:23-31): the published light surface of id, nil when it is not listed.
func documentTestSurface(document map[string]any, id string) any {
	for _, entry := range runtimeoptsTestAt(document, catalogKey, "packages").([]any) {
		if member(entry, "id") == id {
			return runtimeoptsTestAt(entry, "candidate", "light", "surface")
		}
	}
	return nil
}

func documentTestRepublish(t *testing.T, document map[string]any, root string, skins *catalog.SkinCatalog) ([]byte, bool) {
	t.Helper()
	bytes, changed, err := RepublishSkinCatalog(document, root, skins)
	if err != nil {
		t.Fatal(err)
	}
	return bytes, changed
}

func TestRuntimeOptionsARepublishWritesOnlyWhenWhatTheHostsDrawChanged(t *testing.T) {
	// 对照 Rust：skin/linux_runtime_options/tests.rs::a_republish_writes_only_when_what_the_hosts_draw_changed
	skins := filepath.Join(t.TempDir(), "skins")
	document := runtimeoptsTestValue(t, []byte(`{"api_version": 1, "resources": "/resources", "preferences": {}}`)).(map[string]any)

	first, changed := documentTestRepublish(t, document, skins, runtimeoptsTestCatalog(documentTestSkin("sakura", "樱花", "#fff0f5")))
	if !changed {
		t.Fatal("a new skin was not published")
	}
	runtimeoptsTestEqual(t, runtimeoptsTestValue(t, first), any(document), "bytes")
	runtimeoptsTestEqual(t, document["resources"], "/resources", "resources")
	runtimeoptsTestEqual(t, documentTestSurface(document, "sakura"), "#FFF0F5", "surface")

	// Nothing changed: nothing is written, so the hosts watching the file do not reload.
	if _, changed := documentTestRepublish(t, document, skins, runtimeoptsTestCatalog(documentTestSkin("sakura", "樱花", "#fff0f5"))); changed {
		t.Fatal("an unchanged catalog was republished")
	}

	// The package replaced under the same id with other colours: the entry changed, and so does the document the hosts compare.
	replaced, changed := documentTestRepublish(t, document, skins, runtimeoptsTestCatalog(documentTestSkin("sakura", "樱花", "#e0ffe0")))
	if !changed {
		t.Fatal("a replaced skin with new colours was not republished")
	}
	runtimeoptsTestEqual(t, documentTestSurface(document, "sakura"), "#E0FFE0", "surface")
	runtimeoptsTestEqual(t, runtimeoptsTestValue(t, replaced), any(document), "bytes")

	// Replaced again with the same contents: the folder changed, the entry the hosts draw did not, so nothing is written.
	if _, changed := documentTestRepublish(t, document, skins, runtimeoptsTestCatalog(documentTestSkin("sakura", "樱花", "#e0ffe0"))); changed {
		t.Fatal("an identical replacement was republished")
	}

	// Deleted: the shorter catalog is published.
	if _, changed := documentTestRepublish(t, document, skins, runtimeoptsTestCatalog()); !changed {
		t.Fatal("a deleted skin was not unpublished")
	}
	runtimeoptsTestEqual(t, document[catalogKey], map[string]any{"packages": []any{}}, "catalog")
}

func documentTestHasDrawnExtras(entry any) bool {
	for _, key := range catalog.HostCatalogDrawnExtras {
		if _, has := entry.(map[string]any)[key]; has {
			return true
		}
	}
	return false
}

// Switching skins from the Fcitx5 theme menu does not rewrite the runtime options, so every package publishes its background and toolbar colours; when they do not fit, those of unselected packages go first from the end, then whole packages, so no skin disappears from the menu because of them.
func TestRuntimeOptionsDrawnExtrasAreTrimmedBeforeAnySkinIsDropped(t *testing.T) {
	// 对照 Rust：skin/linux_runtime_options/tests.rs::drawn_extras_are_trimmed_before_any_skin_is_dropped
	directory := t.TempDir()
	plainRoot := filepath.Join(directory, "plain")
	styledRoot := filepath.Join(directory, "styled")
	plain := runtimeoptsTestCatalog()
	styled := runtimeoptsTestCatalog()
	published := func(root string, skins *catalog.SkinCatalog) []any {
		document := runtimeoptsTestValue(t, []byte(`{"api_version": 1, "preferences": {"custom_theme": {"candidate_skin": "skin00"}}}`)).(map[string]any)
		bytes, err := WithSkinCatalog(document, root, skins)
		if err != nil {
			t.Fatal(err)
		}
		if len(bytes) > CatalogBudget {
			t.Fatal(len(bytes))
		}
		return runtimeoptsTestAt(document, catalogKey, "packages").([]any)
	}
	trimmedWithoutDropping := false
	for index := range catalog.HostCatalogMaxPackages {
		id := fmt.Sprintf("skin%02d", index)
		plain.Packages = append(plain.Packages, documentTestRoundedSkin(id, false))
		styled.Packages = append(styled.Packages, documentTestRoundedSkin(id, true))
		installed := index + 1
		plainPackages := published(plainRoot, plain)
		styledPackages := published(styledRoot, styled)
		var selected any
		var others []bool
		for _, entry := range styledPackages {
			if member(entry, "id") == "skin00" {
				selected = entry
			} else {
				others = append(others, documentTestHasDrawnExtras(entry))
			}
		}
		// The selected package always stays whole: it is what the screen draws.
		if member(selected, "background_image") == nil || member(selected, "background_fit") != "cover" {
			t.Fatalf("%d: %v", installed, selected)
		}
		if _, has := runtimeoptsTestAt(selected, "toolbar", "light").(map[string]any)["handle"]; has {
			t.Fatalf("%d: the toolbar carries its handle", installed)
		}
		// Trimmed from the end: packages that still carry them come before the ones already trimmed.
		for i := 1; i < len(others); i++ {
			if !others[i-1] && others[i] {
				t.Fatalf("%d: %v", installed, others)
			}
		}
		allTrimmed := !slices.Contains(others, true)
		anyTrimmed := slices.Contains(others, false)
		if len(styledPackages) < installed {
			// A whole package was dropped, so every unselected package's extras were gone already.
			if !allTrimmed {
				t.Fatalf("%d: %v", installed, others)
			}
		} else if anyTrimmed {
			trimmedWithoutDropping = true
		}
		// Trimmed, a styled catalog holds at most one package fewer than a plain one (the selected package's few hundred bytes more).
		if len(styledPackages)+1 < len(plainPackages) {
			t.Fatalf("%d: %d < %d", installed, len(styledPackages), len(plainPackages))
		}
		if installed <= 3 && anyTrimmed {
			t.Fatalf("%d: %v", installed, others)
		}
		for _, entry := range styledPackages {
			if member(entry, "item_corner_radius_dip") != 4.0 {
				t.Fatalf("%v", entry)
			}
		}
	}
	if !trimmedWithoutDropping {
		t.Fatal("no catalog was trimmed without dropping a package")
	}
}

func TestRuntimeOptionsTheSkinCatalogStaysWithinWhatTheHostsRead(t *testing.T) {
	// 对照 Rust：skin/linux_runtime_options/tests.rs::the_skin_catalog_stays_within_what_the_hosts_read
	skins := filepath.Join(t.TempDir(), "skins")
	installed := runtimeoptsTestCatalog()
	for index := range 40 {
		installed.Packages = append(installed.Packages, documentTestSkin(fmt.Sprintf("skin%02d", index), fmt.Sprintf("皮肤 %02d", index), "#fff0f5"))
	}
	// The last packages by name: beyond the package limit and the first dropped when trimming, unless both protect the selected skins. The dark slot likewise.
	document := runtimeoptsTestValue(t, []byte(`{"api_version": 1, "preferences": {"custom_theme": {"candidate_skin": "skin39", "candidate_skin_dark": "skin38"}}}`)).(map[string]any)
	bytes, err := WithSkinCatalog(document, skins, installed)
	if err != nil {
		t.Fatal(err)
	}
	if len(bytes) > CatalogBudget {
		t.Fatal(len(bytes))
	}
	packages := runtimeoptsTestAt(document, catalogKey, "packages").([]any)
	if len(packages) == 0 || len(packages) >= 32 {
		t.Fatal(len(packages))
	}
	for _, id := range []string{"skin39", "skin38"} {
		found := false
		for _, entry := range packages {
			found = found || member(entry, "id") == id
		}
		if !found {
			t.Fatalf("%s was dropped", id)
		}
	}
	runtimeoptsTestEqual(t, runtimeoptsTestValue(t, bytes), any(document), "bytes")

	// A document that already has no room for the catalog is not grown by it.
	crowded := map[string]any{"preferences": map[string]any{}, "padding": strings.Repeat("x", CatalogBudget)}
	if _, err := WithSkinCatalog(crowded, skins, installed); err != nil {
		t.Fatal(err)
	}
	if _, has := crowded[catalogKey]; has {
		t.Fatal("a crowded document got a catalog")
	}

	// A document still above the hosts' limit without the catalog is refused, so the caller writes nothing.
	oversized := map[string]any{"preferences": map[string]any{}, "padding": strings.Repeat("x", Limit)}
	if _, _, err := RepublishSkinCatalog(oversized, skins, installed); !errors.Is(err, ErrTooLarge) {
		t.Fatal(err)
	}
}
