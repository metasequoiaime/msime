package appearance

import (
	"encoding/json"
	"math"
	"slices"

	"msime/settings-nsgo/internal/hostenv"
	"msime/settings-nsgo/internal/prefs"
	"msime/settings-nsgo/internal/widgets/candidatepreview"
)

// Preference keys of the 候选窗口 page.
const (
	KeyLayout            = "candidate_layout"
	KeyCountMode         = "candidate_count_mode"
	KeyMaxWidth          = "candidate_max_width"
	KeyColumns           = "candidate_columns"
	KeyPageSize          = "candidate_page_size"
	KeyExpand            = "expand_candidates"
	KeyExpandButton      = "show_candidate_expand_button"
	KeyPageNumber        = "show_candidate_page_number"
	KeyAppLogo           = "show_app_logo"
	KeyFollowCursor      = "candidate_follow_cursor"
	KeyFontFamily        = "candidate_font_family"
	KeyEnglishFont       = "candidate_english_font"
	KeyFallbackFonts     = "candidate_fallback_fonts"
	KeyFontSize          = "candidate_font_size"
	KeyPreeditFontSize   = "candidate_preedit_font_size"
	KeyTranslationSize   = "candidate_translation_font_size"
	KeyScale             = "candidate_scale_percent"
	KeyOpacity           = "candidate_opacity_percent"
	KeyCornerRadius      = "candidate_corner_radius"
	KeyPadding           = "candidate_padding"
	KeyFitContent        = "candidate_window_fit_content"
	KeyFixedBadge        = "candidate_fixed_badge"
	KeyFixedBadgeStyle   = "candidate_fixed_badge_style"
	KeyAIBadgeStyle      = "candidate_ai_badge_style"
	KeyCandidatePreedit  = "candidate_preedit_style"
	KeyInlinePreedit     = "tsf_preedit_style"
	KeyShuangpinRaw      = "shuangpin_preedit_uses_raw"
	KeyShuangpinSplit    = "shuangpin_preedit_separated"
	KeyShowStatus        = "show_candidate_status"
	KeyGlobalTheme       = "global_theme"
	KeyCustomTheme       = "custom_theme"
	KeyColorMode         = "theme"
	KeyCandidateTheme    = "candidate_theme"
	KeyScheme            = "scheme"
	KeyQuanpinHelpcode   = "quanpin_helpcode"
	KeyShuangpinHelpcode = "shuangpin_helpcode"
)

// Defaults the core gives a document without the member.
const (
	DefaultFontFamily      = "Noto Sans SC"
	DefaultEnglishFont     = "Segoe UI"
	DefaultFontSize        = 18
	DefaultPreeditFontSize = 15
	DefaultPageSize        = 6
	DefaultMaxPageSize     = 9
	DefaultMaxWidth        = 420
	DefaultColumns         = 6
	DefaultScale           = 100
	DefaultOpacity         = 100
)

// DefaultFallbackFonts is the core's candidate_fallback_fonts.
var DefaultFallbackFonts = []string{"Noto Sans SC", "Microsoft YaHei"}

// maxFallbackFonts bounds the fallback chain, as the core does.
const maxFallbackFonts = 32

// number reads a JSON number of the document.
func number(v any) (float64, bool) {
	switch n := v.(type) {
	case json.Number:
		f, err := n.Float64()
		return f, err == nil
	case float64:
		return n, true
	case int:
		return float64(n), true
	}
	return 0, false
}

// Bounded is the integer at path when it lies in [lo, hi], else ok false (boundedInteger): an absent, fractional or out-of-range value reads as unset.
func Bounded(st *prefs.Store, path string, lo, hi int) (int, bool) {
	f, ok := number(st.Get(path))
	if !ok || f != math.Trunc(f) || f < float64(lo) || f > float64(hi) {
		return 0, false
	}
	return int(f), true
}

// BoundedOr is Bounded with a default.
func BoundedOr(st *prefs.Store, path string, lo, hi, def int) int {
	if v, ok := Bounded(st, path, lo, hi); ok {
		return v
	}
	return def
}

// Strings reads a list of strings, def when absent or not one.
func Strings(st *prefs.Store, path string, def []string) []string {
	raw, ok := st.Get(path).([]any)
	if !ok {
		return def
	}
	out := make([]string, 0, len(raw))
	for _, v := range raw {
		s, ok := v.(string)
		if !ok {
			return def
		}
		out = append(out, s)
	}
	return out
}

// strs turns a Go list into the document's form.
func strs(list []string) []any {
	out := make([]any, len(list))
	for i, s := range list {
		out[i] = s
	}
	return out
}

// FontSizes are the font sizes the selects offer, 12-32 as the core accepts.
func FontSizes() []int {
	out := make([]int, 0, 21)
	for s := 12; s <= 32; s++ {
		out = append(out, s)
	}
	return out
}

// PageSizes are the page sizes the slider offers: 3 to the host's maximum (max_candidate_page_size, 9 when unreported), widened to a stored size outside them rather than rewriting it (offeredCandidatePageSizes).
func PageSizes(current, max int) []int {
	if max <= 0 {
		max = DefaultMaxPageSize
	}
	var sizes []int
	for s := 3; s < 3+maxInt(1, max-2); s++ {
		sizes = append(sizes, s)
	}
	if !slices.Contains(sizes, current) {
		sizes = append([]int{current}, sizes...)
	}
	return sizes
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

// FontPreset is one 候选字体 preset: a style of Chinese face, named by the family each platform ships for it.
type FontPreset struct {
	ID       string
	families []presetFamily
	// unavailable are the hosts with no face of this style, where the preset is offered disabled.
	unavailable []string
}

type presetFamily struct {
	family    string
	platforms []string
}

var apple = []string{hostenv.PlatformMacOS, hostenv.PlatformIOS}

// FontPresets are the presets in order. No preference records the preset; it is read back from candidate_font_family.
var FontPresets = []FontPreset{
	// Only the default main font names 默认: its fallback list also carries Microsoft YaHei, which is 黑体's Windows face.
	{ID: "default", families: []presetFamily{{family: DefaultFontFamily}}},
	{ID: "song", families: []presetFamily{
		{"Songti SC", apple}, {"SimSun", []string{hostenv.PlatformWindows}}, {"Noto Serif CJK SC", []string{hostenv.PlatformLinux}}, {"Noto Serif SC", nil}}},
	{ID: "hei", families: []presetFamily{
		{"PingFang SC", apple}, {"Microsoft YaHei", []string{hostenv.PlatformWindows}}, {"Noto Sans CJK SC", []string{hostenv.PlatformLinux}}, {"Noto Sans SC", nil}}},
	{ID: "kai", families: []presetFamily{
		{"Kaiti SC", apple}, {"KaiTi", []string{hostenv.PlatformWindows}}, {"STKaiti", apple}, {"AR PL UKai CN", []string{hostenv.PlatformLinux}}}},
	// Windows ships no rounded Chinese face, so the preset is disabled there rather than quietly drawing 黑体.
	{ID: "yuan", families: []presetFamily{{"Yuanti SC", apple}, {"Noto Sans SC", nil}}, unavailable: []string{hostenv.PlatformWindows}},
}

// CustomPreset is the 自定义… choice beside the presets.
const CustomPreset = "custom"

func preset(id string) FontPreset {
	for _, p := range FontPresets {
		if p.ID == id {
			return p
		}
	}
	return FontPresets[0]
}

// ordered are the preset's families with the ones platform ships first.
func (p FontPreset) ordered(platform string) []string {
	var native, rest []string
	for _, f := range p.families {
		if platform != "" && slices.Contains(f.platforms, platform) {
			native = append(native, f.family)
		} else {
			rest = append(rest, f.family)
		}
	}
	return append(native, rest...)
}

// Available reports whether the preset can be chosen on platform.
func (p FontPreset) Available(platform string) bool {
	return platform == "" || !slices.Contains(p.unavailable, platform)
}

// Fonts are the three font preferences.
type Fonts struct {
	Family   string
	English  string // "" while unset
	Fallback []string
}

// FontsOf reads the font preferences with the core's defaults.
func FontsOf(st *prefs.Store) Fonts {
	f := Fonts{Family: prefs.String(st, KeyFontFamily, DefaultFontFamily)(), Fallback: Strings(st, KeyFallbackFonts, DefaultFallbackFonts)}
	if e, ok := st.Get(KeyEnglishFont).(string); ok {
		f.English = e
	}
	if f.Family == "" {
		f.Family = DefaultFontFamily
	}
	return f
}

// PresetPatch is what choosing preset id on platform writes (candidateFontPresetPatch): the first family the platform has becomes the main font and the preset's families lead the fallback chain, which is all the Windows renderer reads, followed by the user's own list without repeats. 默认 restores the core's defaults.
func PresetPatch(id, platform string, cur Fonts) map[string]any {
	if id == "default" {
		return map[string]any{KeyFontFamily: DefaultFontFamily, KeyFallbackFonts: strs(DefaultFallbackFonts)}
	}
	families := preset(id).ordered(platform)
	chain := slices.Clone(families)
	for _, f := range cur.Fallback {
		if !slices.Contains(families, f) {
			chain = append(chain, f)
		}
	}
	if len(chain) > maxFallbackFonts {
		chain = chain[:maxFallbackFonts]
	}
	return map[string]any{KeyFontFamily: families[0], KeyFallbackFonts: strs(chain)}
}

// MainFontPatch is what choosing family as the main font writes (candidateMainFontPatch). The Windows renderer reads no candidate_font_family, so there the family also leads the fallback chain, after taking the previous main family out.
func MainFontPatch(family string, windows bool, cur Fonts) map[string]any {
	if !windows {
		return map[string]any{KeyFontFamily: family}
	}
	chain := []string{family}
	for _, f := range cur.Fallback {
		if f != cur.Family && f != family {
			chain = append(chain, f)
		}
	}
	if len(chain) > maxFallbackFonts {
		chain = chain[:maxFallbackFonts]
	}
	return map[string]any{KeyFontFamily: family, KeyFallbackFonts: strs(chain)}
}

// CurrentPreset is the preset the font preferences show, "" for a font the user chose themselves (currentCandidateFontPreset). Where two presets share the main font, the one whose families lead the fallback chain on platform wins, and otherwise 默认 when it is the default font.
func CurrentPreset(cur Fonts, platform string) string {
	var matches []FontPreset
	for _, p := range FontPresets {
		for _, f := range p.families {
			if f.family == cur.Family {
				matches = append(matches, p)
				break
			}
		}
	}
	switch len(matches) {
	case 0:
		return ""
	case 1:
		return matches[0].ID
	}
	for _, p := range matches {
		families := p.ordered(platform)
		if p.ID == "default" {
			families = DefaultFallbackFonts
		}
		if families[0] != cur.Family || len(cur.Fallback) < len(families) {
			continue
		}
		if slices.Equal(cur.Fallback[:len(families)], families) {
			return p.ID
		}
	}
	if cur.Family == DefaultFontFamily {
		return "default"
	}
	return matches[0].ID
}

// GeometryField is one of the per-item geometry overrides (candidateGeometryFields).
type GeometryField struct {
	Key      string
	Max      int
	Followed int
}

// GeometryFields are the item geometry rows in order.
var GeometryFields = []GeometryField{
	{"candidate_padding_horizontal", 16, 4},
	{"candidate_padding_vertical", 16, 4},
	{"candidate_item_padding_horizontal", 16, 8},
	{"candidate_item_padding_vertical", 16, 6},
	{"candidate_item_corner_radius", 32, 6},
	{"candidate_item_spacing", 16, 0},
}

// GeometryValue is a geometry override, the old uniform padding standing in for an unset window padding axis.
func GeometryValue(st *prefs.Store, f GeometryField) (int, bool) {
	if v, ok := Bounded(st, f.Key, 0, f.Max); ok {
		return v, true
	}
	if f.Key == "candidate_padding_horizontal" || f.Key == "candidate_padding_vertical" {
		return Bounded(st, KeyPadding, 0, 16)
	}
	return 0, false
}

// GeometryPatch sets or clears (ok false) a geometry override (candidateGeometryPatch). The first edit of a window padding axis splits the old uniform padding into both axes, so resetting one axis does not fall back to it.
func GeometryPatch(st *prefs.Store, f GeometryField, value int, set bool) map[string]any {
	val := func(v int, ok bool) any {
		if ok {
			return v
		}
		return nil
	}
	if f.Key == "candidate_padding_horizontal" || f.Key == "candidate_padding_vertical" {
		other := GeometryFields[0]
		if f.Key == other.Key {
			other = GeometryFields[1]
		}
		ov, ook := GeometryValue(st, other)
		return map[string]any{KeyPadding: nil, other.Key: val(ov, ook), f.Key: val(value, set)}
	}
	return map[string]any{f.Key: val(value, set)}
}

// Helpcode reports whether the candidate window shows helper codes for the preferences: only 全拼 and 双拼 have them, and a missing object takes the core's per-scheme default (全拼 hides its codes, 双拼 shows them).
func Helpcode(st *prefs.Store) bool {
	scheme := prefs.String(st, KeyScheme, "quanpin")()
	key := KeyQuanpinHelpcode
	switch scheme {
	case "quanpin":
	case "shuangpin":
		key = KeyShuangpinHelpcode
	default:
		return false
	}
	obj, ok := st.Get(key).(map[string]any)
	if !ok {
		return scheme == "shuangpin"
	}
	enabled, ok := obj["enabled"].(bool)
	if !ok {
		enabled = true
	}
	shown, ok := obj["show_in_candidate_window"].(bool)
	if !ok {
		shown = true
	}
	return enabled && shown
}

// PreviewDark is the mode the candidate previews draw in (useCandidatePreviewTheme): the candidate window's own override, else the colour mode, else the system's.
func PreviewDark(st *prefs.Store, systemDark bool) bool {
	switch prefs.String(st, KeyCandidateTheme, "follow")() {
	case "dark":
		return true
	case "light":
		return false
	}
	switch prefs.String(st, KeyColorMode, "system")() {
	case "dark":
		return true
	case "light":
		return false
	}
	return systemDark
}

// WindowOf is the candidate window style the preferences set, with the font families given (already resolved for display).
func WindowOf(st *prefs.Store, families string) candidatepreview.Window {
	w := candidatepreview.Window{
		FontFamily:      families,
		FontSize:        float32(BoundedOr(st, KeyFontSize, 12, 32, DefaultFontSize)),
		PreeditFontSize: float32(BoundedOr(st, KeyPreeditFontSize, 12, 32, DefaultPreeditFontSize)),
		ScalePercent:    float32(BoundedOr(st, KeyScale, 50, 200, DefaultScale)),
		OpacityPercent:  float32(BoundedOr(st, KeyOpacity, 50, 100, DefaultOpacity)),
	}
	opt := func(path string, max int) *float32 {
		if v, ok := Bounded(st, path, 0, max); ok {
			f := float32(v)
			return &f
		}
		return nil
	}
	w.CornerRadius = opt(KeyCornerRadius, 32)
	if p := opt(KeyPadding, 16); p != nil {
		w.PaddingX, w.PaddingY = p, p
	}
	if v, ok := GeometryValue(st, GeometryFields[0]); ok {
		f := float32(v)
		w.PaddingX = &f
	}
	if v, ok := GeometryValue(st, GeometryFields[1]); ok {
		f := float32(v)
		w.PaddingY = &f
	}
	w.ItemPaddingX = opt("candidate_item_padding_horizontal", 16)
	w.ItemPaddingY = opt("candidate_item_padding_vertical", 16)
	w.ItemRadius = opt("candidate_item_corner_radius", 32)
	w.ItemSpacing = opt("candidate_item_spacing", 16)
	return w
}

// FontNames are the families the preview asks resolve_font_families to resolve, in the order useResolvedCandidateFonts does: the English font or the main font, the main font after a set English font, then the fallback chain.
func FontNames(f Fonts) []string {
	names := []string{f.Family}
	if f.English != "" {
		names = []string{f.English, f.Family}
	}
	return append(names, f.Fallback...)
}
