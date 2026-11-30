package keyboard

import (
	"msime/settings-nsgo/internal/prefs"
	"msime/settings-nsgo/internal/widgets/candidatepreview"
)

// Current is the custom theme's keyboard design, the default design when it has none.
func Current(st *prefs.Store) Design {
	custom, _ := st.Get("custom_theme").(map[string]any)
	if d, ok := FromValue(custom["keyboard"]); ok {
		return d
	}
	return Default()
}

// Selected reports whether the keyboard wears the custom design: the custom theme is selected and has a design.
func Selected(st *prefs.Store) bool {
	if prefs.String(st, "global_theme", candidatepreview.ThemeSystem)() != candidatepreview.ThemeCustom {
		return false
	}
	custom, _ := st.Get("custom_theme").(map[string]any)
	_, ok := FromValue(custom["keyboard"])
	return ok
}

// Use makes d the keyboard's design and selects the custom theme (updateCustomKeyboard): switching from another theme draws it over the theme that was on screen and without candidate skins.
func Use(st *prefs.Store, d Design) {
	current := prefs.String(st, "global_theme", candidatepreview.ThemeSystem)()
	custom := candidatepreview.CloneCustom(st.Get("custom_theme"))
	if current != candidatepreview.ThemeCustom {
		custom[candidatepreview.CustomBase] = candidatepreview.ThemeBase(current, custom)
		custom[candidatepreview.CustomCandidateSkin] = nil
		custom[candidatepreview.CustomCandidateSkinDk] = nil
	}
	custom["keyboard"] = d.Value()
	st.SetMany(map[string]any{"global_theme": candidatepreview.ThemeCustom, "custom_theme": custom})
}

// Keep stores d as the custom theme's design without selecting it (onCustomThemeChange({keyboard})): the keyboard wears it when the custom theme is in use.
func Keep(st *prefs.Store, d Design) {
	custom := candidatepreview.CloneCustom(st.Get("custom_theme"))
	custom["keyboard"] = d.Value()
	st.Set("custom_theme", custom)
}
