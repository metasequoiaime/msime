//go:build bridge && linux

package runtimeopts

// 逐份读取已发布偏好和接近体积上限的皮肤目录，比较 Go 与 Rust 写入的 runtime-options.json，包括裁剪。Rust 经 settings.save_preferences 发布，Go 独立扫描同一目录后用 Sync 写回原始文档的副本。只有 Linux 设置宿主发布此文档。
//
//	rbuild sh scripts/go-core-linux-docker.sh --oracle host-bridge -- go test -tags bridge -race -run '^TestRuntimeOptionsBytes$' ./core/prefs/runtimeopts/
//
// With the tag and without MSIME_HOST_BRIDGE the test fails rather than skips.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"msime/core/base/sjson"
	"msime/core/internal/difftest"
	"msime/core/prefs"
	"msime/core/skin/catalog"
)

// bridgeReleases are the documents released versions wrote (crates/client-core/tests/fixtures/released-preferences, RELEASED_DOCUMENTS in preferences/tests.rs).
var bridgeReleases = [...]string{"android-v0.6.0", "harmony-v0.3.0-beta", "ios-v0.52.0", "linux-v0.14.0", "macos-v0.55.0", "windows7-v0.3.0"}

// bridgeShape is the skins directory and the preference change of one vector.
type bridgeShape struct {
	name string
	// skins writes the packages into the skins directory.
	skins func(t *testing.T, root string)
	// change edits the preferences submitted to the save.
	change func(p *prefs.Preferences)
	// tooLarge: the document the hosts would read is above the limit, so both sides refuse it.
	tooLarge bool
}

// bridgeManifest is write_skin of the skin tests (skin/linux_runtime_options/tests.rs:5-12).
func bridgeManifest(id, name, surface string) string {
	return fmt.Sprintf("schema_version = 1\nid = '%s'\nname = '%s'\nversion = '1.0'\nbase = 'paper'\n[supports]\nlayouts = ['vertical', 'horizontal']\nthemes = ['light', 'dark']\n[candidate_window]\nmin_width_dip = 10\n[candidate_window.decoration]\ntop_inset_dip = 0\nwidth_dip = 0\n[candidate.light]\nsurface = '%s'\nselected = '#ff69b4'\ntext = '#301020'\nnumber = '#605060'\naccent = '#ff1493'\nhover = '#ffe4ec'\n[candidate.dark]\nsurface = '#301020'\ntext = '#ffe4e1'\nborder = '#ff000080'\nnumber = '#c0a0b0'\naccent = '#ff69b4'\nhover = '#402030'\n", id, name, surface)
}

// bridgeStyled is write_rounded_skin's styled package (tests.rs:75-97): a row radius, a background image and the toolbar colours of both modes.
func bridgeStyled(manifest string) string {
	manifest = strings.Replace(manifest, "[candidate_window.decoration]\n", "item_corner_radius_dip = 4\n[candidate_window.background]\nimage = 'background.png'\nfit = 'cover'\nopacity = 0.5\n[candidate_window.decoration]\n", 1)
	for _, mode := range []string{"light", "dark"} {
		manifest += fmt.Sprintf("[toolbar.%s]\nbackground = '#141B33'\nborder = '#5B9BFF61'\nhandle = '#5B9BFF'\ndivider = '#5B9BFF47'\nicon = '#E3EAFF'\nhover = '#5B9BFF33'\n", mode)
	}
	return manifest
}

// bridgeDecorated declares a card radius and a decoration band with its own image on the left.
func bridgeDecorated(manifest string) string {
	return strings.Replace(manifest, "[candidate_window.decoration]\ntop_inset_dip = 0\nwidth_dip = 0\n", "corner_radius_dip = 6\n[candidate_window.decoration]\ntop_inset_dip = 12\nwidth_dip = 80\nimage = 'decoration.png'\nalign = 'left'\n", 1)
}

func bridgeWriteSkin(t *testing.T, root, id, manifest string, images ...string) {
	t.Helper()
	directory := filepath.Join(root, id)
	if err := os.MkdirAll(directory, 0o700); err != nil {
		t.Fatal(err)
	}
	runtimeoptsTestWrite(t, filepath.Join(directory, "skin.toml"), []byte(manifest))
	for _, image := range images {
		// Not a decodable image: the scan accepts what it cannot read (catalog.rs:1487-1508), as the Rust tests rely on.
		runtimeoptsTestWrite(t, filepath.Join(directory, image), []byte("png"))
	}
}

func bridgeShapes() []bridgeShape {
	return []bridgeShape{
		{
			// More packages than the host limit, the selected ones last by name.
			name: "plain40",
			skins: func(t *testing.T, root string) {
				for index := range 40 {
					id := fmt.Sprintf("skin%02d", index)
					bridgeWriteSkin(t, root, id, bridgeManifest(id, fmt.Sprintf("皮肤 %02d", index), "#fff0f5"))
				}
			},
			change: func(p *prefs.Preferences) {
				p.CustomTheme.CandidateSkin = new("skin39")
				p.CustomTheme.CandidateSkinDark = new("skin38")
			},
		},
		{
			// Every package styled: the drawn extras are trimmed before packages are dropped.
			name: "styled32",
			skins: func(t *testing.T, root string) {
				for index := range catalog.HostCatalogMaxPackages {
					id := fmt.Sprintf("skin%02d", index)
					bridgeWriteSkin(t, root, id, bridgeStyled(bridgeManifest(id, id+" 名字", "#fff0f5")), "background.png")
				}
			},
			change: func(p *prefs.Preferences) {
				p.CustomTheme.CandidateSkin = new("skin00")
			},
		},
		{
			// Decorated and styled packages with long names, the selected dark one in the middle.
			name: "decorated",
			skins: func(t *testing.T, root string) {
				for index := range 24 {
					id := fmt.Sprintf("deco%02d", index)
					manifest := bridgeManifest(id, strings.Repeat("长", 10+index%16), fmt.Sprintf("rgba(%d, 16, 32, 0.%d)", 10*index, index%10))
					images := []string{"decoration.png"}
					if index%2 == 0 {
						manifest = bridgeStyled(manifest)
						images = append(images, "background.png")
					}
					bridgeWriteSkin(t, root, id, bridgeDecorated(manifest), images...)
				}
			},
			change: func(p *prefs.Preferences) {
				p.CustomTheme.CandidateSkinDark = new("deco11")
			},
		},
		{
			// Nothing strips a long prompt from the host copy, so the hosts could not read the document.
			name: "oversized",
			skins: func(t *testing.T, root string) {
				for _, id := range []string{"bamboo", "sakura", "sumi"} {
					bridgeWriteSkin(t, root, id, bridgeManifest(id, id, "#fff0f5"))
				}
			},
			change: func(p *prefs.Preferences) {
				p.VoiceInput.PolishPromptCustom1 = strings.Repeat("润色", 4000)
			},
			tooLarge: true,
		},
	}
}

func TestRuntimeOptionsBytes(t *testing.T) {
	bridge := os.Getenv("MSIME_HOST_BRIDGE")
	if bridge == "" || !filepath.IsAbs(bridge) {
		t.Fatal("MSIME_HOST_BRIDGE must be the absolute path of a msime-host-bridge built for Linux")
	}
	var covered bridgeCoverage
	for _, release := range bridgeReleases {
		document := runtimeoptsTestRead(t, filepath.Join("..", "..", "..", "crates/client-core/tests/fixtures/released-preferences", release+".json"))
		for _, shape := range bridgeShapes() {
			t.Run(release+"/"+shape.name, func(t *testing.T) {
				bridgeVector(t, bridge, document, shape, &covered)
			})
		}
	}
	// The vectors are there to reach every trimming step; a change of the preferences' size could move them off it.
	t.Logf("vectors that dropped packages %d, trimmed drawn extras %d, published a decoration %d, were refused %d", covered.dropped, covered.extrasTrimmed, covered.decorated, covered.refused)
	if covered.dropped == 0 || covered.extrasTrimmed == 0 || covered.decorated == 0 || covered.refused == 0 {
		t.Fatalf("the vectors no longer cover the trimming: %+v", covered)
	}
}

// bridgeCoverage counts the vectors that reached each trimming step.
type bridgeCoverage struct {
	// dropped: whole packages were dropped. extrasTrimmed: a published package lost its drawn extras. decorated: a published package carries a decoration. refused: the document was too large.
	dropped, extrasTrimmed, decorated, refused int
}

// bridgeVector runs one vector: the same state, Rust's save against Go's sync.
func bridgeVector(t *testing.T, bridge string, released []byte, shape bridgeShape, covered *bridgeCoverage) {
	sandbox := t.TempDir()
	state := filepath.Join(sandbox, "state")
	config := filepath.Join(sandbox, "config")
	for _, directory := range []string{filepath.Join(sandbox, "home"), filepath.Join(sandbox, "tmp"), state, config} {
		if err := os.Mkdir(directory, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	store := prefs.NewPreferencesStore(state)
	runtimeoptsTestWrite(t, store.Path(), released)
	skins := filepath.Join(state, "skins")
	shape.skins(t, skins)
	options := filepath.Join(config, "runtime-options.json")
	initial := []byte("{\n  \"api_version\": 1,\n  \"resources\": \"/resources\",\n  \"preferences\": {}\n}")
	runtimeoptsTestWrite(t, options, initial)
	goOptions := filepath.Join(config, "go-runtime-options.json")
	runtimeoptsTestWrite(t, goOptions, initial)

	// The settings host publishes saves of its own preferences directory (MSIME_CLIENT_STATE_DIR) into MSIME_IBUS_OPTIONS, with the catalog of <state>/skins (linux_runtime.rs:68-99, linux_shell.rs:151-198).
	env := difftest.IsolatedEnv(os.Environ(),
		"HOME="+filepath.Join(sandbox, "home"),
		"TMPDIR="+filepath.Join(sandbox, "tmp"),
		"MSIME_CLIENT_STATE_DIR="+state,
		"MSIME_IBUS_OPTIONS="+options,
	)
	client, err := difftest.StartClient(difftest.Backend{Path: bridge}, env, sandbox)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := client.Close(); err != nil {
			t.Errorf("bridge: %v\n%s", err, client.Stderr())
		}
	})
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	loaded, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	submitted := loaded.Preferences
	shape.change(&submitted)
	params, err := sjson.Marshal(map[string]any{
		"directory":         state,
		"expected_revision": loaded.Revision,
		"snapshot":          map[string]any{"format_version": 1, "revision": loaded.Revision, "preferences": submitted},
	})
	if err != nil {
		t.Fatal(err)
	}
	answer, err := client.Call(ctx, "settings.save_preferences", params)
	if err != nil {
		t.Fatalf("%v\n%s", err, client.Stderr())
	}
	rustBytes := runtimeoptsTestRead(t, options)

	// Go 和 Rust 各自扫描同一份合成皮肤目录。
	skinCatalog, err := ScanCatalog(ctx, skins)
	if err != nil {
		t.Fatal(err)
	}
	bridgeCheckCatalogTypes(t, ctx, client, skins, skinCatalog)

	if shape.tooLarge {
		if !bytes.Contains(answer, []byte(`"error":"runtime_options_too_large"`)) {
			t.Fatalf("Rust answered %s", answer)
		}
		if _, err := Sync(goOptions, &Catalog{Root: skins, Skins: skinCatalog}, submitted); !errors.Is(err, ErrTooLarge) {
			t.Fatalf("Go answered %v", err)
		}
		if !bytes.Equal(rustBytes, initial) || !bytes.Equal(runtimeoptsTestRead(t, goOptions), initial) {
			t.Fatal("a refused save changed a runtime options document")
		}
		covered.refused++
		return
	}
	if !bytes.HasPrefix(answer, []byte(`{"ok":true`)) {
		t.Fatalf("Rust answered %s", answer)
	}
	saved, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Sync(goOptions, &Catalog{Root: skins, Skins: skinCatalog}, saved.Preferences); err != nil {
		t.Fatal(err)
	}
	goBytes := runtimeoptsTestRead(t, goOptions)
	if !bytes.Equal(goBytes, rustBytes) {
		t.Fatalf("Go wrote %d bytes, Rust %d; first difference at byte %d\nGo:   %s\nRust: %s", len(goBytes), len(rustBytes), bridgeFirstDifference(goBytes, rustBytes), bridgeAround(goBytes, rustBytes), bridgeAround(rustBytes, goBytes))
	}
	if len(rustBytes) > CatalogBudget {
		t.Fatalf("%d bytes", len(rustBytes))
	}
	bridgeCount(t, skinCatalog, goBytes, covered)
}

// bridgeCount records which trimming steps the published document went through.
func bridgeCount(t *testing.T, scanned *catalog.SkinCatalog, written []byte, covered *bridgeCoverage) {
	t.Helper()
	packages, _ := runtimeoptsTestAt(runtimeoptsTestValue(t, written), catalogKey, "packages").([]any)
	if len(packages) < min(len(scanned.Packages), catalog.HostCatalogMaxPackages) {
		covered.dropped++
	}
	styled := map[string]bool{}
	for _, p := range scanned.Packages {
		if p.Background != nil {
			styled[p.ID] = true
		}
	}
	for _, entry := range packages {
		id, _ := member(entry, "id").(string)
		if _, has := member(entry, "background_image").(string); styled[id] && !has {
			covered.extrasTrimmed++
			break
		}
	}
	for _, entry := range packages {
		if _, has := member(entry, "decoration_image").(string); has {
			covered.decorated++
			break
		}
	}
}

// bridgeCheckCatalogTypes checks that the decoded catalog, written back, holds what Rust answered: the Go types keep every member serde wrote.
func bridgeCheckCatalogTypes(t *testing.T, ctx context.Context, client *difftest.Client, root string, decoded *catalog.SkinCatalog) {
	t.Helper()
	params, err := sjson.Marshal(root)
	if err != nil {
		t.Fatal(err)
	}
	answer, err := client.Call(ctx, "skin_catalog", params)
	if err != nil {
		t.Fatal(err)
	}
	// The bridge protocol is read with encoding/json; nothing read here is written to disk.
	var envelope struct {
		Value json.RawMessage `json:"value"`
	}
	if err := json.Unmarshal(answer, &envelope); err != nil {
		t.Fatal(err)
	}
	written, err := sjson.Marshal(decoded)
	if err != nil {
		t.Fatal(err)
	}
	runtimeoptsTestEqual(t, runtimeoptsTestValue(t, written), runtimeoptsTestValue(t, envelope.Value), "catalog written back")
	if len(decoded.Issues) != 0 {
		t.Fatalf("the scan refused packages: %+v", decoded.Issues)
	}
}

func bridgeFirstDifference(a, b []byte) int {
	for index := range min(len(a), len(b)) {
		if a[index] != b[index] {
			return index
		}
	}
	return min(len(a), len(b))
}

// bridgeAround is the text of a around the first difference from b.
func bridgeAround(a, b []byte) string {
	at := bridgeFirstDifference(a, b)
	return string(a[max(0, at-200):min(len(a), at+200)])
}
