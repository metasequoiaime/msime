//go:build bridge

package screenkeyboard_test

// The screen keyboard, key layout and iPad pages' methods against the real Rust core through crates/host-bridge (see internal/rust/bridge_test.go for how to build it): their parameter names and encodings, and the answers the fakes of the page tests stand in for.

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"msime/settings-nsgo/internal/hostenv"
	"msime/settings-nsgo/internal/pages/screenkeyboard"
	"msime/settings-nsgo/internal/rust"
	"msime/settings-nsgo/internal/widgets/keyboardpreview"
)

type bridged struct {
	c   *rust.Client
	app *nsgotest.App
}

// off runs fn off the graph goroutine, which nsgotest runs on the test's, while the app keeps turning.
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
		c, err = rust.NewClient(context.Background(), tr, rust.Options{Graph: cx, PollWait: 200 * time.Millisecond})
		if err != nil {
			t.Fatal(err)
		}
		cx.Cleanup(func() { _ = c.Close() })
		return core.View{}
	})
	return bridged{c: c, app: app}
}

func TestTheKeyboardPagesMethodsMatchTheirDescription(t *testing.T) {
	b := client(t)
	var d rust.Describe
	b.off(t, func(ctx context.Context) error { return b.c.Call(ctx, "dispatch.describe", nil, &d) })
	req := []rust.Arg{{Name: "request", Enc: rust.EncJSON}}
	if err := rust.CheckMethods(d,
		rust.Spec{Name: "default_preferences", Args: []rust.Arg{}, Job: rust.JobNever},
		rust.Spec{Name: "theme_catalog", Args: []rust.Arg{}},
		rust.Spec{Name: "plugins", Args: req, Job: rust.JobNever},
		rust.Spec{Name: "text_trackpad_options", Args: []rust.Arg{}},
		rust.Spec{Name: "touch_quick_symbols", Args: []rust.Arg{{Name: "value", Enc: rust.EncJSON}}},
	); err != nil {
		t.Fatal(err)
	}
}

func TestResetFindsEveryMemberItPutsBackInTheDefaults(t *testing.T) {
	b := client(t)
	var defaults map[string]json.RawMessage
	b.off(t, func(ctx context.Context) error { return b.c.Call(ctx, "default_preferences", nil, &defaults) })
	for _, k := range screenkeyboard.ResetKeys {
		if _, ok := defaults[k]; !ok {
			t.Errorf("default_preferences has no %s", k)
		}
	}
	var toolbar map[string]bool
	if err := json.Unmarshal(defaults[screenkeyboard.KeyToolbar], &toolbar); err != nil {
		t.Fatal(err)
	}
	for _, btn := range screenkeyboard.ToolbarButtons {
		if on, ok := toolbar[btn.Key]; !ok || on != btn.On {
			t.Errorf("touch_toolbar.%s defaults to %v (%v), the page shows %v", btn.Key, on, ok, btn.On)
		}
	}
}

func TestTheTrackpadOptionsAndQuickSymbolsComeFromTheCore(t *testing.T) {
	b := client(t)
	var options screenkeyboard.Trackpad
	b.off(t, func(ctx context.Context) error { return b.c.Call(ctx, "text_trackpad_options", nil, &options) })
	if options.Horizontal.Minimum >= options.Horizontal.Maximum || options.Defaults["horizontal_dp"] == nil {
		t.Fatalf("trackpad options %+v", options)
	}
	var normalized []string
	b.off(t, func(ctx context.Context) error {
		return b.c.Call(ctx, "touch_quick_symbols", map[string]any{"symbols": []string{"！", " ", "👍🏽", "！", "ab"}}, &normalized)
	})
	if !slices.Equal(normalized, []string{"！", "👍🏽"}) {
		t.Errorf("normalized %q", normalized)
	}
	b.off(t, func(ctx context.Context) error {
		return b.c.Call(ctx, "touch_quick_symbols", map[string]any{"symbols": []string{}}, &normalized)
	})
	if len(normalized) == 0 {
		t.Error("an empty list has no shared default")
	}
}

func TestTheThemeCatalogPaintsTheBuiltInKeyboards(t *testing.T) {
	b := client(t)
	var themes keyboardpreview.Themes
	b.off(t, func(ctx context.Context) (err error) { themes, err = keyboardpreview.LoadThemes(ctx, b.c); return })
	light, night := themes.Palette("light", nil, "macos", false), themes.Palette("night", nil, "macos", false)
	if light == night || light.Background == 0 || night.Action == 0 {
		t.Errorf("light %+v night %+v", light, night)
	}
}

func TestThePluginCatalogListsTheBuiltInKeySoundPacks(t *testing.T) {
	// The repository's built-in packs, which the installers bundle as sound_packs.
	sounds, err := filepath.Abs(filepath.Join("..", "..", "..", "..", "..", "resources", "sound-packs"))
	if err != nil {
		t.Fatal(err)
	}
	b := client(t)
	var catalog struct {
		Packages []screenkeyboard.SoundPack `json:"packages"`
	}
	b.off(t, func(ctx context.Context) error {
		return b.c.Call(ctx, "plugins", map[string]any{"state_root": t.TempDir(), "sound_packs": sounds, "action": map[string]any{"operation": "catalog"}}, &catalog)
	})
	found := false
	for _, p := range catalog.Packages {
		found = found || (p.ID == screenkeyboard.DefaultSoundPack && p.Kind == "sound")
	}
	if !found {
		t.Errorf("the catalog has no default sound pack: %+v", catalog.Packages)
	}
}
