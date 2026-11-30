package candidatepreview

import (
	"maps"
	"strings"
)

// Members of the preferences' custom_theme object the theme pages change. Every other member (the keyboard design, colours the pages do not show) is kept as it is.
const (
	CustomBase            = "base"
	CustomCandidateSkin   = "candidate_skin"
	CustomCandidateSkinDk = "candidate_skin_dark"
	CustomCandidateColors = "candidate_colors"
)

// CloneCustom copies a custom_theme value for editing: a nil or malformed one starts empty, and the nested candidate_colors object is copied too so the store's value is never changed in place.
func CloneCustom(v any) map[string]any {
	m, _ := v.(map[string]any)
	out := maps.Clone(m)
	if out == nil {
		out = map[string]any{}
	}
	if colors, ok := out[CustomCandidateColors].(map[string]any); ok {
		out[CustomCandidateColors] = maps.Clone(colors)
	}
	return out
}

// str is a member that is a non-empty string, "" otherwise (null and absent alike, as the TypeScript `||` reads them).
func str(m map[string]any, key string) string {
	s, _ := m[key].(string)
	return s
}

// CustomBaseOf is the custom theme's base, system when unset.
func CustomBaseOf(custom map[string]any) string {
	if b := str(custom, CustomBase); b != "" {
		return b
	}
	return ThemeSystem
}

// SkinFor is the skin package the custom theme draws in the dark or light mode (CustomTheme::candidate_skin_for): the dark slot first in dark mode, else the light slot; "" for none.
func SkinFor(custom map[string]any, dark bool) string {
	light := str(custom, CustomCandidateSkin)
	if dark {
		if d := str(custom, CustomCandidateSkinDk); d != "" {
			return d
		}
	}
	return light
}

// Slot is the custom theme slot a package over base goes in (theme::skin_appearance): "light" or "dark" for a base of one fixed appearance, "" for the system base, which goes in both.
func (t Themes) Slot(base string) string { return t.Appearance(base) }

// SlotOf answers which slot an installed package goes in; known is false for a package not in the catalog.
type SlotOf func(id string) (slot string, known bool)

// ApplySkin puts package id (manifest base base) in the slot it belongs to and returns the new custom_theme (applyCandidateSkin): a dark skin goes in candidate_skin_dark, a light one in candidate_skin, a system-based one in both, and base becomes the package's base.
//
// Writing the dark slot clears a dark skin an older document kept in candidate_skin. Writing the light slot while the dark slot is empty first moves a previous candidate_skin there when it is known to be dark or system-based; an unknown one is overwritten rather than moved, so a package this device does not have never lands in the dark slot.
func (t Themes) ApplySkin(custom map[string]any, id, base string, slotOf SlotOf) map[string]any {
	slot := t.Slot(base)
	next := CloneCustom(custom)
	next[CustomBase] = base
	if slot != "light" {
		next[CustomCandidateSkinDk] = id
	}
	if previous := str(custom, CustomCandidateSkin); slot == "dark" && previous != "" {
		if s, known := slotOf(previous); known && s == "dark" {
			next[CustomCandidateSkin] = nil
		}
	}
	if slot != "dark" {
		previous := str(custom, CustomCandidateSkin)
		if slot == "light" && str(custom, CustomCandidateSkinDk) == "" && previous != "" {
			if s, known := slotOf(previous); known && (s == "dark" || s == "") {
				next[CustomCandidateSkinDk] = previous
			}
		}
		next[CustomCandidateSkin] = id
	}
	return next
}

// RemoveSkin stops using package id: the slots holding it are cleared and the other is left (removeCandidateSkin). Taking off the last skin returns the base to system, since applying a skin wrote the package's base and a dark base left alone would draw the light mode dark.
func RemoveSkin(custom map[string]any, id string) map[string]any {
	next := CloneCustom(custom)
	if str(custom, CustomCandidateSkin) != id && str(custom, CustomCandidateSkinDk) != id {
		return next
	}
	if str(next, CustomCandidateSkin) == id {
		next[CustomCandidateSkin] = nil
	}
	if str(next, CustomCandidateSkinDk) == id {
		next[CustomCandidateSkinDk] = nil
	}
	if str(next, CustomCandidateSkin) == "" && str(next, CustomCandidateSkinDk) == "" {
		next[CustomBase] = ThemeSystem
	}
	return next
}

// ThemeBase is the base a custom theme is drawn over when a colour is picked while current is selected (customThemeBase): the theme on screen stays underneath, a selected custom theme keeps its base, and native, which cannot be a base, gives system.
func ThemeBase(current string, custom map[string]any) string {
	switch current {
	case ThemeCustom:
		return CustomBaseOf(custom)
	case ThemeNative, "":
		return ThemeSystem
	}
	return current
}

// ColorUpdate is a candidate colour change of the custom theme: the global theme and custom_theme to save.
type ColorUpdate struct {
	GlobalTheme string
	Custom      map[string]any
}

// UpdateColor sets or clears (value "") one slot of custom_theme.candidate_colors (updateCandidateColor). Choosing a colour selects the custom theme; switching to it from another theme draws it over the theme that was on screen and without skins. Clearing a slot changes nothing else.
func UpdateColor(globalTheme string, custom map[string]any, slot, value string) ColorUpdate {
	next := CloneCustom(custom)
	colors, _ := next[CustomCandidateColors].(map[string]any)
	if colors == nil {
		colors = map[string]any{}
	}
	if value == "" {
		colors[slot] = nil
	} else {
		colors[slot] = strings.ToLower(value)
	}
	next[CustomCandidateColors] = colors
	if globalTheme == "" {
		globalTheme = ThemeSystem
	}
	if value == "" {
		return ColorUpdate{GlobalTheme: globalTheme, Custom: next}
	}
	if globalTheme != ThemeCustom {
		next[CustomBase] = ThemeBase(globalTheme, custom)
		next[CustomCandidateSkin] = nil
		next[CustomCandidateSkinDk] = nil
	}
	return ColorUpdate{GlobalTheme: ThemeCustom, Custom: next}
}

// Selection is what the theme pages show about the skins in use (candidateSkinSelection).
type Selection struct {
	// InUse are the packages in the custom theme's slots, light slot first; empty unless the custom theme is selected.
	InUse []string
	// Shown is the package the carousel brings forward: the one the preview mode draws, else another in use that is installed; "" for none.
	Shown string
	// Light and Dark name what each mode draws: a package's name, its id when it is not installed, or "" when the mode draws no skin. Configured is false when no slot holds a skin.
	Light, Dark string
	Configured  bool
}

// Select works out the selection for the theme the preferences hold, the installed packages and the mode the previews show.
func (t Themes) Select(globalTheme string, custom map[string]any, packages []Package, previewDark bool) Selection {
	var s Selection
	if globalTheme != ThemeCustom {
		return s
	}
	for _, id := range []string{str(custom, CustomCandidateSkin), str(custom, CustomCandidateSkinDk)} {
		if id != "" {
			s.InUse = append(s.InUse, id)
		}
	}
	installed := func(id string) (Package, bool) {
		for _, p := range packages {
			if p.ID == id {
				return p, true
			}
		}
		return Package{}, false
	}
	for _, id := range append([]string{SkinFor(custom, previewDark)}, s.InUse...) {
		if _, ok := installed(id); ok && id != "" {
			s.Shown = id
			break
		}
	}
	drawn := func(dark bool) string {
		id := SkinFor(custom, dark)
		if id == "" {
			return ""
		}
		p, ok := installed(id)
		if !ok {
			return id
		}
		if t.DrawsIn(p.Base, dark) {
			return p.Name
		}
		return ""
	}
	if len(s.InUse) > 0 {
		s.Configured = true
		s.Light, s.Dark = drawn(false), drawn(true)
	}
	return s
}
