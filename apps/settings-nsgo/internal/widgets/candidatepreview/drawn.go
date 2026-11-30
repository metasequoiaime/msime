package candidatepreview

import (
	"context"
	"encoding/json"

	"github.com/nsgo-dev/nsgo/core"

	"msime/settings-nsgo/internal/rust"
)

// Key is what resolving a theme for a preview depends on. It is comparable, so a preview resolves again only when one of these changes, not on every change of the preferences.
type Key struct {
	GlobalTheme string
	// Custom is custom_theme as JSON, "" when absent.
	Custom string
	Dark   bool
	Layout string
	// Skins is the skin catalog's revision: a rescan reads the package again.
	Skins int
}

// KeyOf builds a Key.
func KeyOf(globalTheme string, custom map[string]any, dark bool, layout string, skins int) Key {
	k := Key{GlobalTheme: globalTheme, Dark: dark, Layout: layout, Skins: skins}
	if k.GlobalTheme == "" {
		k.GlobalTheme = ThemeSystem
	}
	if k.Layout != "horizontal" {
		k.Layout = "vertical"
	}
	if len(custom) > 0 {
		if b, err := json.Marshal(custom); err == nil {
			k.Custom = string(b)
		}
	}
	return k
}

// Drawn is a resolved theme ready to draw: resolve_theme's answer, its candidate colours completed with the host's, and the drawn package with its art.
type Drawn struct {
	Resolved Resolved
	Colors   Colors
	// Package is the drawn skin package, nil for none; Art its images.
	Package *Package
	Art     *Art
	// Directory is the skin root the package was read from.
	Directory string
}

// ResolveDrawn resolves k: the skin root is scanned only when the custom theme names a skin for the mode, resolve_theme decides what is drawn, and the drawn package's images are read. It reads the disk: call it off the graph goroutine.
func ResolveDrawn(ctx context.Context, c *rust.Client, preferencesDirectory string, k Key) (Drawn, error) {
	req := ResolveRequest{GlobalTheme: k.GlobalTheme, Dark: k.Dark, Layout: k.Layout}
	if k.Custom != "" {
		if err := json.Unmarshal([]byte(k.Custom), &req.CustomTheme); err != nil {
			return Drawn{}, err
		}
	}
	var catalog *Catalog
	if k.GlobalTheme == ThemeCustom && SkinFor(req.CustomTheme, k.Dark) != "" && preferencesDirectory != "" {
		cat, err := LoadCatalog(ctx, c, preferencesDirectory)
		if err != nil {
			return Drawn{}, err
		}
		catalog = &cat
		req.SkinsDirectory = cat.Directory
	}
	r, err := Resolve(ctx, c, req)
	if err != nil {
		return Drawn{}, err
	}
	d := Drawn{Resolved: r, Colors: Fill(r.Candidate, k.Dark)}
	if id := r.Skin(); id != "" && catalog != nil {
		if p, ok := catalog.Find(id); ok {
			art := LoadArt(ctx, c, catalog.Directory, p, k.Dark)
			d.Package, d.Art, d.Directory = &p, &art, catalog.Directory
		}
	}
	return d, nil
}

// NewDrawn resolves key for a preview whenever it changes, keeping the last answer while the next loads. A theme that cannot be resolved draws the host's own colours.
func NewDrawn(cx *core.Scope, c *rust.Client, preferencesDirectory string, key func() Key) *core.Resource[Drawn] {
	memo := core.NewMemo(cx, key)
	return core.NewResource(cx, func() (Key, bool) { return memo.Get(), c != nil }, func(ctx context.Context, k Key, _ core.ResourceInfo) (Drawn, error) {
		return ResolveDrawn(ctx, c, preferencesDirectory, k)
	})
}

// DrawnOr is the resource's drawn theme, or the host's own colours for dark while none resolved.
func DrawnOr(r *core.Resource[Drawn], dark bool) Drawn {
	if d, ok := r.Get(); ok && r.Err() == nil {
		return d
	}
	return Drawn{Colors: Fill(nil, dark)}
}
