package screenkeyboard

import (
	"encoding/json"
	"os"
	"slices"
	"strings"
	"unicode"

	"msime/settings-nsgo/internal/caps"
	"msime/settings-nsgo/internal/hostenv"
)

// Preference members the page edits, as client-core's Preferences names them.
const (
	KeyHeight          = "touch_keyboard_height_adjustment"
	KeyKeySpacing      = "touch_key_spacing_tenths"
	KeyRowSpacing      = "touch_row_spacing_tenths"
	KeyVoiceShortcut   = "touch_voice_shortcut"
	KeyToolbar         = "touch_toolbar"
	KeyShuangpinHints  = "touch_shuangpin_key_hints"
	KeyQuanpinShift    = "touch_quanpin_shift"
	KeyOneHanded       = "touch_one_handed_side_panel"
	KeySplit           = "touch_keyboard_split"
	KeySplitPortrait   = "touch_keyboard_split_portrait"
	KeySplitThreshold  = "touch_keyboard_split_threshold"
	KeySplitGap        = "touch_keyboard_split_gap"
	KeyNineKeySwipe    = "touch_nine_key_swipe_digits"
	KeyQuickSymbols    = "touch_quick_punctuation_symbols"
	KeyTrackpad        = "android_text_trackpad"
	KeySoundPack       = "plugins.key_sound.pack"
	KeyScreenTheme     = "screen_keyboard_theme"
	DefaultSoundPack   = "default"
	OneHandedNumberPad = "number_pad"
	OneHandedOff       = "off"
)

// PanelSurface is the desktop surface route of the screen keyboard panel.
const PanelSurface = "keyboard"

// ResetKeys are what 恢复默认 puts back to client-core's defaults (useTouchKeyboardSettingsReset deletes them from the draft): the geometry, the voice entry and the touch toolbar. The React page also deleted harmony_toolbar; HarmonyOS is no target of this app, the page never shows that toolbar, and client-core leaves its default out of default_preferences, so it could only be reset by deleting the member, which prefs.Store does not do: it is left as it is.
var ResetKeys = []string{KeyKeySpacing, KeyRowSpacing, KeyHeight, KeyVoiceShortcut, KeyToolbar}

// ToolbarButtons are the touch keyboard toolbar's switchable buttons in its order, after the voice entry (touchToolbarOptions), with client-core's defaults.
var ToolbarButtons = []struct {
	Key string
	On  bool
}{
	{"layout", true}, {"emoji", true}, {"skin", true}, {"clipboard", false}, {"ai", false}, {"character_set", false},
	{"fullwidth", false}, {"punctuation", false},
}

// Split keyboard ranges and defaults, as Android's SplitKeyboardPolicy and client-core validate them (touchSplitKeyboardLimits).
const (
	SplitThresholdMin, SplitThresholdMax, SplitThresholdStep, SplitThresholdDefault = 480, 1000, 20, 600
	SplitGapMin, SplitGapMax, SplitGapStep, SplitGapDefault                         = 10, 40, 5, 25
)

// voiceShown reports whether the host's touch keyboard has the toolbar voice button touch_voice_shortcut shows. macOS has no touch toolbar; the iOS toolbar has no voice button and never reads touch_voice_shortcut (KeyboardLayoutPreference.mirrorGeometry), so neither offers the switch.
func voiceShown(platform string) bool {
	return platform != hostenv.PlatformMacOS && platform != hostenv.PlatformIOS
}

// baseSchemes are what a host reporting no input_schemes offers (baseInputSchemes).
var baseSchemes = []string{"quanpin", "shuangpin", "wubi", "japanese", "korean"}

// Schemes are the input schemes the host's edition offers (supportedInputSchemes).
func Schemes(c caps.Caps) []string {
	var reported []string
	if raw, ok := c.Host["input_schemes"]; ok && json.Unmarshal(raw, &reported) == nil {
		return reported
	}
	return baseSchemes
}

func offers(c caps.Caps, any ...string) bool {
	list := Schemes(c)
	for _, s := range any {
		if slices.Contains(list, s) {
			return true
		}
	}
	return false
}

// OffersKeyLayout reports whether the edition has any keyboard the key layout page styles: a 26-key, 14/18-key or 9-key Chinese keyboard (touchKeyLayoutGroups, Android TouchKeyStyle.Groups).
func OffersKeyLayout(c caps.Caps) bool {
	return offers(c, "quanpin", "shuangpin", "wubi", "cantonese", "stroke")
}

// resetSubjects names what 恢复默认 resets on this page (touchKeyboardResetSubjects): only the controls it shows, as 「高度、间距和工具栏按钮」, or fallback when it shows none of them.
func resetSubjects(subjects []string, separator string, join func(head, last string) string, fallback string) string {
	switch len(subjects) {
	case 0:
		return fallback
	case 1:
		return subjects[0]
	}
	return join(strings.Join(subjects[:len(subjects)-1], separator), subjects[len(subjects)-1])
}

// graphemes splits text into user-perceived characters as Swift's String does for the quick symbols field: a base with its combining marks, variation selectors, emoji modifiers and tags, characters joined by a zero-width joiner, and regional indicators in pairs. client-core then keeps only single graphemes, so a rare script this does not join is dropped there rather than saved wrongly.
func graphemes(text string) []string {
	runes := []rune(text)
	var out []string
	for i := 0; i < len(runes); {
		j := i + 1
		if regional(runes[i]) && j < len(runes) && regional(runes[j]) {
			j++
		}
		for j < len(runes) {
			r := runes[j]
			if extends(r) {
				j++
				continue
			}
			if r == 0x200D && j+1 < len(runes) {
				j += 2
				continue
			}
			break
		}
		out = append(out, string(runes[i:j]))
		i = j
	}
	return out
}

func regional(r rune) bool { return r >= 0x1F1E6 && r <= 0x1F1FF }

func extends(r rune) bool {
	return unicode.Is(unicode.Mn, r) || unicode.Is(unicode.Me, r) || unicode.Is(unicode.Mc, r) ||
		(r >= 0xFE00 && r <= 0xFE0F) || (r >= 0x1F3FB && r <= 0x1F3FF) || (r >= 0xE0020 && r <= 0xE007F) || r == 0x20E3
}

// soundPacksDirectory is the bundled sound pack root the host options document names, "" without one.
func soundPacksDirectory(env hostenv.Env) string {
	if env.HostOptions == "" {
		return ""
	}
	raw, err := os.ReadFile(env.HostOptions)
	if err != nil {
		return ""
	}
	var doc struct {
		SoundPacks string `json:"sound_packs"`
	}
	if json.Unmarshal(raw, &doc) != nil {
		return ""
	}
	return doc.SoundPacks
}

// Trackpad is text_trackpad_options' answer: the defaults and the two distance ranges.
type Trackpad struct {
	Defaults   map[string]any `json:"defaults"`
	Horizontal Range          `json:"horizontal_dp"`
	Vertical   Range          `json:"vertical_dp"`
}

// Range is an inclusive integer range.
type Range struct {
	Minimum int `json:"minimum"`
	Maximum int `json:"maximum"`
}

// valid reports whether the options can drive the sliders.
func (t Trackpad) valid() bool {
	return t.Defaults != nil && t.Horizontal.Minimum < t.Horizontal.Maximum && t.Vertical.Minimum < t.Vertical.Maximum
}

// SoundPack is a package of the plugin catalog as the 音效 row reads it.
type SoundPack struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Kind string `json:"kind"`
	Mode string `json:"mode"`
}

// keySoundPacks are the catalog's key sound packs in its order: kind sound and played per key, a pack without a mode counting as one (touchKeySoundPacks).
func keySoundPacks(all []SoundPack) []SoundPack {
	var out []SoundPack
	for _, p := range all {
		if p.Kind == "sound" && p.Mode != "sequence" {
			out = append(out, p)
		}
	}
	return out
}

// number reads a decoded JSON number, however it was decoded.
func number(v any) (float64, bool) {
	switch n := v.(type) {
	case float64:
		return n, true
	case json.Number:
		f, err := n.Float64()
		return f, err == nil
	}
	return 0, false
}
