// Package previewtest serves the theme and skin methods of the core (theme_catalog, resolve_theme, skin.catalog, skin_resource, skin_delete, skin_import, candidate_color_update, list_font_families, resolve_font_families) on a rusttest.Core, for the tests of the theme pages. Only _test.go files import it.
package previewtest

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"sync"

	"msime/settings-nsgo/internal/rust"
	"msime/settings-nsgo/internal/rust/rusttest"
	"msime/settings-nsgo/internal/widgets/candidatepreview"
)

// Themes is a theme catalog as theme_catalog lists it on a desktop, with native limited to iOS.
func Themes() candidatepreview.Themes {
	s := func(v string) *string { return &v }
	palette := func(surface, text, accent string) *candidatepreview.Palette {
		return &candidatepreview.Palette{Surface: s(surface), Text: s(text), Accent: s(accent)}
	}
	return candidatepreview.Themes{Default: "system", Themes: []candidatepreview.ThemeEntry{
		{ID: "system", Title: "跟随系统"},
		{ID: "native", Title: "原生", Platforms: []string{"ios"}},
		{ID: "shuishan", Title: "水杉", Appearance: "dark", Candidate: palette("#1F3A2B", "#E8F5EC", "#5FBF84")},
		{ID: "light", Title: "浅色", Appearance: "light", Candidate: palette("#FFFFFF", "#1A1A1A", "#1A73E8")},
		{ID: "paper", Title: "纸张", Appearance: "light", Candidate: palette("#F7F2E8", "#3A3226", "#A0522D")},
		{ID: "night", Title: "夜间", Appearance: "dark", Candidate: palette("#101418", "#E6E9ED", "#8AB4F8")},
		{ID: "ink", Title: "水墨", Appearance: "dark", Candidate: palette("#222222", "#F0F0F0", "#C0C0C0")},
		{ID: "custom", Title: "自定义"},
	}}
}

// Fake is the theme and skin side of a fake core.
type Fake struct {
	mu sync.Mutex
	// Packages are the installed skins, by the skins folder of the preferences directory.
	Packages []candidatepreview.Package
	// Images are the package images skin_resource serves, by "id/relative".
	Images map[string][]byte
	// Fonts is what list_font_families answers; FontsErr, when set, is its failure instead.
	Fonts    []string
	FontsErr error
	// InUse are packages skin_delete refuses with candidate_skin_in_use.
	InUse map[string]bool
	// Imported are the folders skin_import copied, by their names.
	Imported []string
	// BrokenSheets are packages whose toolbar stylesheet skin_toolbar_stylesheet cannot read.
	BrokenSheets map[string]bool
	themes       candidatepreview.Themes
	skinsDir     string
}

// SkinColor is the surface resolve_theme gives a drawn package: a colour made of its id, so a test can tell which package is drawn.
func SkinColor(id string) string {
	switch id {
	case "sample":
		return "#123456"
	case "dusk":
		return "#654321"
	}
	return "#ABCDEF"
}

// Serve registers the methods on core for the preferences directory prefsDir.
func Serve(core *rusttest.Core, prefsDir string) *Fake {
	f := &Fake{themes: Themes(), skinsDir: prefsDir + "/skins", Images: map[string][]byte{}, InUse: map[string]bool{}, BrokenSheets: map[string]bool{}}
	core.Handle(rust.Method{Name: "theme_catalog", Shape: "void", Ret: "envelope"}, func(json.RawMessage) (any, error) {
		return f.themes, nil
	})
	core.Handle(rust.Method{Name: "resolve_theme", Shape: "buf", Args: []rust.Arg{{Name: "request", Enc: rust.EncJSON}}, Ret: "envelope"},
		func(params json.RawMessage) (any, error) { return f.resolve(params) })
	core.Handle(rust.Method{Name: "skin.catalog", Shape: "multi", Args: []rust.Arg{{Name: "preferences_directory", Enc: rust.EncText}}, Ret: "envelope"},
		func(params json.RawMessage) (any, error) {
			var req struct {
				PreferencesDirectory string `json:"preferences_directory"`
			}
			if err := json.Unmarshal(params, &req); err != nil || req.PreferencesDirectory != prefsDir {
				return nil, rusttest.Failf(rust.CodeInvalidParams, nil)
			}
			f.mu.Lock()
			defer f.mu.Unlock()
			return candidatepreview.Catalog{Directory: f.skinsDir, Packages: append([]candidatepreview.Package{}, f.Packages...),
				Issues: []candidatepreview.Issue{}}, nil
		})
	core.Handle(rust.Method{Name: "skin_resource", Shape: "buf", Args: []rust.Arg{{Name: "request", Enc: rust.EncJSON}}, Ret: "envelope"},
		func(params json.RawMessage) (any, error) {
			var req struct{ Directory, ID, Relative, Kind, Encoding string }
			if err := json.Unmarshal(params, &req); err != nil || req.Directory != f.skinsDir || req.Kind != "image" || req.Encoding != "base64" {
				return nil, rusttest.Failf("storage", nil)
			}
			f.mu.Lock()
			data, ok := f.Images[req.ID+"/"+req.Relative]
			f.mu.Unlock()
			if !ok {
				return nil, rusttest.Failf("storage", nil)
			}
			return map[string]string{"contentType": "image/png", "bytesBase64": base64.StdEncoding.EncodeToString(data)}, nil
		})
	core.Handle(rust.Method{Name: "skin_toolbar_stylesheet", Shape: "buf", Args: []rust.Arg{{Name: "request", Enc: rust.EncJSON}}, Ret: "envelope"},
		func(params json.RawMessage) (any, error) {
			var req struct{ Directory, ID string }
			if err := json.Unmarshal(params, &req); err != nil || req.Directory != f.skinsDir {
				return nil, rusttest.Failf(rust.CodeInvalidParams, nil)
			}
			f.mu.Lock()
			defer f.mu.Unlock()
			if f.BrokenSheets[req.ID] {
				return nil, rusttest.Failf("storage", nil)
			}
			return ".status-bar { background: #102030; }", nil
		})
	core.Handle(rust.Method{Name: "skin_delete", Shape: "buf", Args: []rust.Arg{{Name: "request", Enc: rust.EncJSON}}, Ret: "envelope"},
		func(params json.RawMessage) (any, error) {
			var req struct {
				Directory            string `json:"directory"`
				PreferencesDirectory string `json:"preferences_directory"`
				ID                   string `json:"id"`
			}
			if err := json.Unmarshal(params, &req); err != nil || req.Directory != f.skinsDir || req.PreferencesDirectory != prefsDir {
				return nil, rusttest.Failf(rust.CodeInvalidParams, nil)
			}
			f.mu.Lock()
			defer f.mu.Unlock()
			if f.InUse[req.ID] {
				return nil, rusttest.Failf("candidate_skin_in_use", nil)
			}
			for i, p := range f.Packages {
				if p.ID == req.ID {
					f.Packages = append(f.Packages[:i:i], f.Packages[i+1:]...)
					return map[string]any{"synced": false, "directory": f.skinsDir, "packages": f.Packages, "issues": []any{}}, nil
				}
			}
			return nil, rusttest.Failf("candidate_skin_not_installed", nil)
		})
	core.HandleJob(rust.Method{Name: "skin_import", Shape: "buf", Args: []rust.Arg{{Name: "request", Enc: rust.EncJSON}}, Ret: "envelope"},
		func(_ *rusttest.Job, params json.RawMessage) (any, error) {
			var req struct{ Source, Directory string }
			if err := json.Unmarshal(params, &req); err != nil || req.Directory != f.skinsDir {
				return nil, rusttest.Failf(rust.CodeInvalidParams, nil)
			}
			f.mu.Lock()
			defer f.mu.Unlock()
			f.Imported = append(f.Imported, req.Source)
			return map[string]string{"id": "imported"}, nil
		})
	core.Handle(rust.Method{Name: "candidate_color_update", Shape: "buf", Args: []rust.Arg{{Name: "request", Enc: rust.EncJSON}}, Ret: "envelope"},
		func(params json.RawMessage) (any, error) {
			var req struct {
				Current *string `json:"current"`
				Value   *string `json:"value"`
			}
			if err := json.Unmarshal(params, &req); err != nil {
				return nil, rusttest.Failf(rust.CodeInvalidParams, nil)
			}
			if req.Value == nil {
				return map[string]any{"selected_text": nil, "reset_skins": false}, nil
			}
			current := "system"
			if req.Current != nil {
				current = *req.Current
			}
			if current == "custom" {
				return map[string]any{"selected_text": *req.Value, "global_theme": "custom", "reset_skins": false}, nil
			}
			base := current
			if base == "native" {
				base = "system"
			}
			return map[string]any{"selected_text": *req.Value, "global_theme": "custom", "base": base, "reset_skins": true}, nil
		})
	core.Handle(rust.Method{Name: "list_font_families", Shape: "void", Ret: "envelope"}, func(json.RawMessage) (any, error) {
		f.mu.Lock()
		defer f.mu.Unlock()
		if f.FontsErr != nil {
			return nil, f.FontsErr
		}
		return f.Fonts, nil
	})
	core.Handle(rust.Method{Name: "resolve_font_families", Shape: "buf", Args: []rust.Arg{{Name: "value", Enc: rust.EncJSON}}, Ret: "envelope"},
		func(params json.RawMessage) (any, error) {
			var names []string
			if err := json.Unmarshal(params, &names); err != nil {
				return nil, rusttest.Failf("font_family", nil)
			}
			return names, nil
		})
	return f
}

// SetPackages replaces the installed skins.
func (f *Fake) SetPackages(p ...candidatepreview.Package) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.Packages = p
}

// SetFonts sets list_font_families' answer.
func (f *Fake) SetFonts(fonts []string, err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.Fonts, f.FontsErr = fonts, err
}

// ImportedFolders are the sources skin_import was given.
func (f *Fake) ImportedFolders() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.Imported...)
}

// SkinsDir is the skin root the fake answers with.
func (f *Fake) SkinsDir() string { return f.skinsDir }

// resolve answers resolve_theme: a built-in theme's palette, the system theme's none, and for a custom theme the package its mode's slot names when it is installed in the scanned root and declares the layout and mode, drawn with SkinColor.
func (f *Fake) resolve(params json.RawMessage) (any, error) {
	var req candidatepreview.ResolveRequest
	if err := json.Unmarshal(params, &req); err != nil {
		return nil, rusttest.Failf(rust.CodeInvalidParams, nil)
	}
	mode := "light"
	if req.Dark {
		mode = "dark"
	}
	out := candidatepreview.Resolved{ID: req.GlobalTheme, Source: "builtin"}
	switch req.GlobalTheme {
	case "system", "native":
		out.Source = "system"
	case "custom":
		out.Source = "custom"
		id := candidatepreview.SkinFor(req.CustomTheme, req.Dark)
		f.mu.Lock()
		var pkg *candidatepreview.Package
		for _, p := range f.Packages {
			if p.ID == id {
				pkg = &p
				break
			}
		}
		f.mu.Unlock()
		if pkg != nil && req.SkinsDirectory == f.skinsDir && pkg.Supports(req.Layout, mode) && f.themes.DrawsIn(pkg.Base, req.Dark) {
			surface := SkinColor(id)
			out.Candidate = &candidatepreview.Palette{Surface: &surface}
			out.CandidateSkin = &id
			return out, nil
		}
		base := candidatepreview.CustomBaseOf(req.CustomTheme)
		out.Candidate = f.themes.Entry(base).Candidate
		return out, nil
	default:
		out.Candidate = f.themes.Entry(req.GlobalTheme).Candidate
	}
	return out, nil
}

// PNG is a w×h image, for package images a preview decodes.
func PNG(w, h int) []byte {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.Set(x, y, color.RGBA{R: uint8(x * 40), G: uint8(y * 40), B: 200, A: 255})
		}
	}
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return buf.Bytes()
}

// Package is an installed skin over base, drawn in the layouts and modes given.
func Package(id, name, base string, layouts, modes []string) candidatepreview.Package {
	return candidatepreview.Package{ID: id, Name: name, Version: "1.0", Base: base, Layouts: layouts, Themes: modes}
}
