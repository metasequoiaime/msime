//go:build bridge

package candidatepreview_test

// The theme and skin methods against the real Rust core through crates/host-bridge (see internal/rust/bridge_test.go for how to build it): what previewtest's fake stands in for in the page tests.

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"msime/settings-nsgo/internal/hostenv"
	"msime/settings-nsgo/internal/rust"
	"msime/settings-nsgo/internal/widgets/candidatepreview"
)

const manifest = "schema_version = 1\nid = 'sample'\nname = 'Sample'\nversion = '1.0'\nbase = 'system'\n" +
	"[supports]\nlayouts = ['vertical', 'horizontal']\nthemes = ['light', 'dark']\n" +
	"[candidate_window]\nmin_width_dip = 10\n[candidate_window.decoration]\ntop_inset_dip = 0\nwidth_dip = 0\n" +
	"[candidate_window.light]\nbackground = '#102030'\n[candidate_window.dark]\nbackground = '#102030'\n"

// core is a client of the bridge with the app whose graph it posts to; off runs fn off the graph goroutine, which nsgotest runs on the test's, while the app keeps turning.
type bridged struct {
	c   *rust.Client
	app *nsgotest.App
}

func (b bridged) off(t *testing.T, fn func(ctx context.Context) error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- fn(ctx) }()
	var err error
	finished := false
	b.app.WaitUntil(15*time.Second, func() bool {
		select {
		case err = <-done:
			finished = true
		default:
		}
		return finished
	})
	if err != nil {
		t.Fatal(err)
	}
}

func client(t *testing.T) bridged {
	t.Helper()
	p := os.Getenv(hostenv.EnvBridge)
	if p == "" || !filepath.IsAbs(p) {
		t.Fatalf("%s must be the absolute path of msime-host-bridge", hostenv.EnvBridge)
	}
	// The first TempDir of a test registers the removal of all of them. Made before the bridge, that removal runs after the bridge is closed, which keeps writing into them until it exits.
	t.TempDir()
	tr, err := rust.OpenBridge(p)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = tr.Close() })
	var c *rust.Client
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		var err error
		c, err = rust.NewClient(context.Background(), tr, rust.Options{Graph: cx, PollWait: 200 * time.Millisecond})
		if err != nil {
			t.Fatal(err)
		}
		cx.Cleanup(func() { _ = c.Close() })
		return core.View{}
	})
	return bridged{c: c, app: app}
}

func TestTheThemeAndSkinMethodsMatchTheirDescription(t *testing.T) {
	b := client(t)
	var d rust.Describe
	b.off(t, func(ctx context.Context) error { return b.c.Call(ctx, "dispatch.describe", nil, &d) })
	req := []rust.Arg{{Name: "request", Enc: rust.EncJSON}}
	if err := rust.CheckMethods(d,
		rust.Spec{Name: "theme_catalog", Args: []rust.Arg{}},
		rust.Spec{Name: "resolve_theme", Args: req},
		rust.Spec{Name: "skin.catalog", Args: []rust.Arg{{Name: "preferences_directory", Enc: rust.EncText}}, Job: rust.JobNever},
		rust.Spec{Name: "skin_resource", Args: req},
		rust.Spec{Name: "skin_delete", Args: req},
		rust.Spec{Name: "skin_import", Args: req, Job: rust.JobAllowed},
		rust.Spec{Name: "skin_toolbar_stylesheet", Args: req},
		rust.Spec{Name: "candidate_color_update", Args: req},
		rust.Spec{Name: "list_font_families", Args: []rust.Arg{}},
		rust.Spec{Name: "resolve_font_families", Args: []rust.Arg{{Name: "value", Enc: rust.EncJSON}}},
		rust.Spec{Name: "app_theme_catalog", Args: []rust.Arg{}},
		rust.Spec{Name: "resolve_app_theme", Args: req},
	); err != nil {
		t.Fatal(err)
	}
}

func TestASkinInTheSkinsFolderIsListedAndResolved(t *testing.T) {
	b := client(t)
	prefsDir := t.TempDir()
	var cat candidatepreview.Catalog
	b.off(t, func(ctx context.Context) (err error) {
		cat, err = candidatepreview.LoadCatalog(ctx, b.c, prefsDir)
		return
	})
	if cat.Directory != filepath.Join(prefsDir, "skins") || len(cat.Packages) != 0 {
		t.Fatalf("an empty root: %+v", cat)
	}
	if err := os.MkdirAll(filepath.Join(prefsDir, "skins", "sample"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(prefsDir, "skins", "sample", "skin.toml"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	b.off(t, func(ctx context.Context) (err error) {
		cat, err = candidatepreview.LoadCatalog(ctx, b.c, prefsDir)
		return
	})
	if len(cat.Packages) != 1 || cat.Packages[0].ID != "sample" {
		t.Fatalf("catalog %+v (issues %+v)", cat, cat.Issues)
	}
	var themes candidatepreview.Themes
	b.off(t, func(ctx context.Context) (err error) { themes, err = candidatepreview.LoadThemes(ctx, b.c); return })
	if themes.Entry("custom").ID != "custom" || themes.Appearance("night") != "dark" {
		t.Fatalf("themes %+v", themes)
	}
	var drawn, plain candidatepreview.Drawn
	key := candidatepreview.KeyOf("custom", map[string]any{"base": "system", "candidate_skin": "sample"}, false, "vertical", 0)
	b.off(t, func(ctx context.Context) (err error) {
		drawn, err = candidatepreview.ResolveDrawn(ctx, b.c, prefsDir, key)
		return
	})
	if drawn.Resolved.Skin() != "sample" || drawn.Package == nil {
		t.Fatalf("drawn %+v", drawn.Resolved)
	}
	b.off(t, func(ctx context.Context) (err error) {
		plain, err = candidatepreview.ResolveDrawn(ctx, b.c, prefsDir, candidatepreview.KeyOf("night", nil, false, "vertical", 0))
		return
	})
	if plain.Resolved.Skin() != "" || plain.Resolved.Candidate == nil {
		t.Fatalf("night %+v", plain.Resolved)
	}
}

func TestTheSelectedTextRuleAndTheAppThemeResolve(t *testing.T) {
	b := client(t)
	var patch struct {
		SelectedText *string `json:"selected_text"`
		GlobalTheme  *string `json:"global_theme"`
		Base         *string `json:"base"`
		ResetSkins   bool    `json:"reset_skins"`
	}
	b.off(t, func(ctx context.Context) error {
		return b.c.Call(ctx, "candidate_color_update", map[string]any{"current": "night", "value": "#112233"}, &patch)
	})
	if patch.SelectedText == nil || *patch.SelectedText != "#112233" || patch.GlobalTheme == nil || *patch.GlobalTheme != "custom" ||
		patch.Base == nil || *patch.Base != "night" || !patch.ResetSkins {
		t.Errorf("candidate_color_update %+v", patch)
	}
	var app struct {
		Season string `json:"season"`
		Accent string `json:"accent"`
	}
	b.off(t, func(ctx context.Context) error {
		return b.c.Call(ctx, "resolve_app_theme", map[string]any{"app_theme": "qiushan", "month": 4, "dark": false}, &app)
	})
	if app.Season != "autumn" {
		t.Errorf("qiushan paints %q", app.Season)
	}
	if _, ok := candidatepreview.ParseColor(app.Accent); !ok {
		t.Errorf("accent %q", app.Accent)
	}
}
