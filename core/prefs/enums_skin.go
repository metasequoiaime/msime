package prefs

import (
	"bytes"
	"encoding/base64"
	"math"
	"strings"
	"unicode"

	"msime/core/base/sjson"
	"msime/core/base/text"
	"msime/core/theme"
)

// ---- TouchSkinKeyShape and TouchSkinKeyMaterial ----

// TouchSkinKeyShape is a keyboard skin's key shape (preferences.rs:681-688). It has no Rust Default; the zero value is Rounded.
type TouchSkinKeyShape uint8

const (
	TouchSkinKeyRounded TouchSkinKeyShape = iota
	TouchSkinKeyCapsule
	TouchSkinKeyTicket
	TouchSkinKeyPebble
)

var enumsTouchSkinKeyShapeCodec = enumsCodec{rust: "TouchSkinKeyShape", names: []string{"rounded", "capsule", "ticket", "pebble"}}

func (s TouchSkinKeyShape) String() string { return enumsTouchSkinKeyShapeCodec.name(uint8(s)) }

func ParseTouchSkinKeyShape(s string) (TouchSkinKeyShape, bool) {
	v, ok := enumsTouchSkinKeyShapeCodec.parse(s)
	return TouchSkinKeyShape(v), ok
}

func (s TouchSkinKeyShape) MarshalText() ([]byte, error) {
	return enumsTouchSkinKeyShapeCodec.marshalText(uint8(s))
}

func (s *TouchSkinKeyShape) UnmarshalJSON(data []byte) error {
	return enumsDecodeStrict(&enumsTouchSkinKeyShapeCodec, data, s)
}

// TouchSkinKeyMaterial is a keyboard skin's key material (preferences.rs:690-697). It has no Rust Default; the zero value is Flat.
type TouchSkinKeyMaterial uint8

const (
	TouchSkinKeyFlat TouchSkinKeyMaterial = iota
	TouchSkinKeyRaised
	TouchSkinKeyGlass
	TouchSkinKeyPaper
)

var enumsTouchSkinKeyMaterialCodec = enumsCodec{rust: "TouchSkinKeyMaterial", names: []string{"flat", "raised", "glass", "paper"}}

func (m TouchSkinKeyMaterial) String() string { return enumsTouchSkinKeyMaterialCodec.name(uint8(m)) }

func ParseTouchSkinKeyMaterial(s string) (TouchSkinKeyMaterial, bool) {
	v, ok := enumsTouchSkinKeyMaterialCodec.parse(s)
	return TouchSkinKeyMaterial(v), ok
}

func (m TouchSkinKeyMaterial) MarshalText() ([]byte, error) {
	return enumsTouchSkinKeyMaterialCodec.marshalText(uint8(m))
}

func (m *TouchSkinKeyMaterial) UnmarshalJSON(data []byte) error {
	return enumsDecodeStrict(&enumsTouchSkinKeyMaterialCodec, data, m)
}

// ---- TouchKeyboardSkinDesign ----

// TouchKeyboardSkinDesign is the Apple-compatible keyboard editor design, the keyboard half of the custom theme (preferences.rs:699-843), #[serde(default, rename_all = "camelCase")]. Every Option is written, None as null.
type TouchKeyboardSkinDesign struct {
	Background         uint32                `json:"background"`
	KeyBackground      uint32                `json:"keyBackground"`
	KeyForeground      uint32                `json:"keyForeground"`
	Accent             uint32                `json:"accent"`
	ActionBackground   uint32                `json:"actionBackground"`
	CornerRadius       float64               `json:"cornerRadius"`
	BorderWidth        float64               `json:"borderWidth"`
	Shadow             float64               `json:"shadow"`
	Pattern            uint8                 `json:"pattern"`
	Monospaced         bool                  `json:"monospaced"`
	KeyShape           *TouchSkinKeyShape    `json:"keyShape"`
	KeyMaterial        *TouchSkinKeyMaterial `json:"keyMaterial"`
	KeyOpacity         *float64              `json:"keyOpacity"`
	GradientEnd        *uint32               `json:"gradientEnd"`
	GradientHorizontal *bool                 `json:"gradientHorizontal"`
	PatternOpacity     *float64              `json:"patternOpacity"`
	CustomBorderColor  *uint32               `json:"customBorderColor"`
	// Photo is the base64 image, matching Swift JSONEncoder's Data representation.
	Photo         *string  `json:"photo"`
	PhotoShade    *float64 `json:"photoShade"`
	PhotoPosition *float64 `json:"photoPosition"`
}

// The bounds of a skin photo: the base64 text and the decoded image.
const (
	enumsSkinPhotoMaxBase64Bytes = 682_668
	enumsSkinPhotoMaxBytes       = 512_000
)

// DefaultTouchKeyboardSkinDesign is TouchKeyboardSkinDesign::default.
func DefaultTouchKeyboardSkinDesign() TouchKeyboardSkinDesign {
	return TouchKeyboardSkinDesign{
		Background:       0xE8F0EB,
		KeyBackground:    0xFFFFFF,
		KeyForeground:    0x17251D,
		Accent:           0x185C47,
		ActionBackground: 0x185C47,
		CornerRadius:     8.0,
	}
}

// MintMorningTouchKeyboardSkinDesign is TouchKeyboardSkinDesign::mint_morning, 薄荷晨光: the curated community design that still leads every host's skin templates.
func MintMorningTouchKeyboardSkinDesign() TouchKeyboardSkinDesign {
	design := DefaultTouchKeyboardSkinDesign()
	design.Background = 0xD8F0E4
	design.KeyBackground = 0xFAFFF9
	design.KeyForeground = 0x173D30
	design.Accent = 0x245A43
	design.ActionBackground = 0x245A43
	design.CornerRadius = 14.0
	design.BorderWidth = 0.5
	design.Shadow = 0.08
	gradientEnd := uint32(0xEEF6DD)
	design.GradientEnd = &gradientEnd
	border := uint32(0xB6D8C5)
	design.CustomBorderColor = &border
	return design
}

// Validate is TouchKeyboardSkinDesign::validate: colours within 24 bits, numbers finite and within range, the pattern 0-3, and a photo, when set, at most 682668 base64 bytes that decode (standard alphabet, canonical padding) to at most 512000 bytes of JPEG, PNG, GIF or WebP.
func (d TouchKeyboardSkinDesign) Validate() bool {
	colors := []uint32{d.Background, d.KeyBackground, d.KeyForeground, d.Accent, d.ActionBackground}
	if d.GradientEnd != nil {
		colors = append(colors, *d.GradientEnd)
	}
	if d.CustomBorderColor != nil {
		colors = append(colors, *d.CustomBorderColor)
	}
	for _, color := range colors {
		if color > 0xFFFFFF {
			return false
		}
	}
	if !enumsWithin(d.CornerRadius, 0.0, 20.0) ||
		!enumsWithin(d.BorderWidth, 0.0, 2.0) ||
		!enumsWithin(d.Shadow, 0.0, 0.4) ||
		d.Pattern > 3 ||
		!enumsValidOptionalNumber(d.KeyOpacity, 0.25, 1.0) ||
		!enumsValidOptionalNumber(d.PatternOpacity, 0.0, 0.5) ||
		!enumsValidOptionalNumber(d.PhotoShade, 0.0, 0.8) ||
		!enumsValidOptionalNumber(d.PhotoPosition, 0.0, 1.0) {
		return false
	}
	if d.Photo == nil {
		return true
	}
	photo := *d.Photo
	if len(photo) > enumsSkinPhotoMaxBase64Bytes {
		return false
	}
	decoded, ok := enumsDecodeBase64(photo)
	return ok && len(decoded) <= enumsSkinPhotoMaxBytes && enumsSupportedSkinPhoto(decoded)
}

// Normalized is TouchKeyboardSkinDesign::normalized, applied when a named design is loaded from its library: colours masked to 24 bits, numbers clamped (a value that is not finite takes the fallback), an out-of-range pattern 0, and a photo dropped when the design then still fails Validate. The pointers of the result are new.
func (d TouchKeyboardSkinDesign) Normalized() TouchKeyboardSkinDesign {
	d.Background &= 0xFFFFFF
	d.KeyBackground &= 0xFFFFFF
	d.KeyForeground &= 0xFFFFFF
	d.Accent &= 0xFFFFFF
	d.ActionBackground &= 0xFFFFFF
	d.CornerRadius = enumsNormalizedNumber(d.CornerRadius, 0.0, 20.0, 8.0)
	d.BorderWidth = enumsNormalizedNumber(d.BorderWidth, 0.0, 2.0, 0.0)
	d.Shadow = enumsNormalizedNumber(d.Shadow, 0.0, 0.4, 0.0)
	if d.Pattern > 3 {
		d.Pattern = 0
	}
	d.KeyOpacity = enumsNormalizedOptional(d.KeyOpacity, 0.25, 1.0, 1.0)
	d.GradientEnd = enumsMaskedOptional(d.GradientEnd)
	d.PatternOpacity = enumsNormalizedOptional(d.PatternOpacity, 0.0, 0.5, 0.15)
	d.CustomBorderColor = enumsMaskedOptional(d.CustomBorderColor)
	d.PhotoShade = enumsNormalizedOptional(d.PhotoShade, 0.0, 0.8, 0.25)
	d.PhotoPosition = enumsNormalizedOptional(d.PhotoPosition, 0.0, 1.0, 0.5)
	if d.Photo != nil {
		photo := *d.Photo
		d.Photo = &photo
		if !d.Validate() {
			d.Photo = nil
		}
	}
	return d
}

// UnmarshalJSON starts from the default, as #[serde(default)] does.
func (d *TouchKeyboardSkinDesign) UnmarshalJSON(data []byte) error {
	type plain TouchKeyboardSkinDesign
	v := plain(DefaultTouchKeyboardSkinDesign())
	if err := sjson.Unmarshal(data, &v); err != nil {
		return err
	}
	*d = TouchKeyboardSkinDesign(v)
	return nil
}

// enumsWithin is value.is_finite() && (minimum..=maximum).contains(&value).
func enumsWithin(value, minimum, maximum float64) bool {
	return !math.IsInf(value, 0) && !math.IsNaN(value) && value >= minimum && value <= maximum
}

// enumsValidOptionalNumber is valid_optional_number (preferences.rs:853).
func enumsValidOptionalNumber(value *float64, minimum, maximum float64) bool {
	return value == nil || enumsWithin(*value, minimum, maximum)
}

// enumsNormalizedNumber is normalized_number (preferences.rs:845): f64::clamp for a finite value, which keeps -0.0 when the minimum is 0.0, and the fallback otherwise.
func enumsNormalizedNumber(value, minimum, maximum, fallback float64) float64 {
	if math.IsInf(value, 0) || math.IsNaN(value) {
		return fallback
	}
	if value < minimum {
		return minimum
	}
	if value > maximum {
		return maximum
	}
	return value
}

func enumsNormalizedOptional(value *float64, minimum, maximum, fallback float64) *float64 {
	if value == nil {
		return nil
	}
	normalized := enumsNormalizedNumber(*value, minimum, maximum, fallback)
	return &normalized
}

func enumsMaskedOptional(color *uint32) *uint32 {
	if color == nil {
		return nil
	}
	masked := *color & 0xFFFFFF
	return &masked
}

// enumsDecodeBase64 decodes as the base64 crate's STANDARD engine does: the standard alphabet with canonical padding and no trailing bits. Go's decoder skips \r and \n, which that engine rejects, so they are refused first.
func enumsDecodeBase64(value string) ([]byte, bool) {
	if strings.ContainsAny(value, "\r\n") {
		return nil, false
	}
	decoded, err := base64.StdEncoding.Strict().DecodeString(value)
	return decoded, err == nil
}

// enumsSupportedSkinPhoto is supported_skin_photo (preferences.rs:857): a JPEG, PNG, GIF or WebP signature.
func enumsSupportedSkinPhoto(image []byte) bool {
	return bytes.HasPrefix(image, []byte{0xFF, 0xD8, 0xFF}) ||
		bytes.HasPrefix(image, []byte("\x89PNG\r\n\x1A\n")) ||
		bytes.HasPrefix(image, []byte("GIF87a")) ||
		bytes.HasPrefix(image, []byte("GIF89a")) ||
		(len(image) >= 12 && bytes.HasPrefix(image, []byte("RIFF")) && string(image[8:12]) == "WEBP")
}

// ---- CustomTheme ----

// CustomTheme is what the custom global theme is made of (preferences.rs:865-884), #[serde(default)]. It is kept while another theme is selected, so switching back restores it. The zero value is the default.
type CustomTheme struct {
	// Base is System or a built-in theme (theme.GlobalTheme.IsBase); omitted when System.
	Base theme.GlobalTheme `json:"base,omitzero"`
	// CandidateSkin is the candidate skin package used in light mode, and in dark mode while CandidateSkinDark is nil.
	CandidateSkin     *string `json:"candidate_skin,omitzero"`
	CandidateSkinDark *string `json:"candidate_skin_dark,omitzero"`
	// CandidateColors are the candidate colour pickers, drawn over the package's colours; omitted when empty.
	CandidateColors CustomCandidateColors `json:"candidate_colors,omitzero"`
	// Keyboard is the keyboard editor design; nil draws the base theme's keyboard.
	Keyboard *TouchKeyboardSkinDesign `json:"keyboard,omitzero"`
}

// UnmarshalJSON starts from the zero value, the default, as #[serde(default)] does.
func (t *CustomTheme) UnmarshalJSON(data []byte) error {
	type plain CustomTheme
	var v plain
	if err := sjson.Unmarshal(data, &v); err != nil {
		return err
	}
	*t = CustomTheme(v)
	return nil
}

// CustomThemeError is the PreferencesError kind CustomTheme.Validate fails with; Error returns the Rust variant name, which the preferences error type maps from.
type CustomThemeError uint8

const (
	CustomThemeInvalidBase CustomThemeError = iota + 1
	CustomThemeInvalidKeyboardDesign
	CustomThemeInvalidCandidateTextColor
	CustomThemeInvalidCandidateNumberColor
	CustomThemeInvalidCandidateAccentColor
	CustomThemeInvalidCandidateSelectedColor
	CustomThemeInvalidCandidateSelectedTextColor
	CustomThemeInvalidCandidateHoverColor
	CustomThemeInvalidCandidateSurfaceColor
	CustomThemeInvalidCandidateBorderColor
	CustomThemeInvalidCandidateSkin
)

// Error is the PreferencesError variant name.
func (e CustomThemeError) Error() string {
	switch e {
	case CustomThemeInvalidBase:
		return "InvalidCustomThemeBase"
	case CustomThemeInvalidKeyboardDesign:
		return "InvalidTouchKeyboardSkinDesign"
	case CustomThemeInvalidCandidateTextColor:
		return "InvalidCandidateTextColor"
	case CustomThemeInvalidCandidateNumberColor:
		return "InvalidCandidateNumberColor"
	case CustomThemeInvalidCandidateAccentColor:
		return "InvalidCandidateAccentColor"
	case CustomThemeInvalidCandidateSelectedColor:
		return "InvalidCandidateSelectedColor"
	case CustomThemeInvalidCandidateSelectedTextColor:
		return "InvalidCandidateSelectedTextColor"
	case CustomThemeInvalidCandidateHoverColor:
		return "InvalidCandidateHoverColor"
	case CustomThemeInvalidCandidateSurfaceColor:
		return "InvalidCandidateSurfaceColor"
	case CustomThemeInvalidCandidateBorderColor:
		return "InvalidCandidateBorderColor"
	case CustomThemeInvalidCandidateSkin:
		return "InvalidCandidateSkin"
	}
	return "CustomThemeError"
}

// Validate is CustomTheme::validate, the checks Preferences validation applies to custom_theme, in the same order: the base, the keyboard design, the eight colours (each #RRGGBB when set), then both skin names (theme.IsSelectableID). It returns nil or a CustomThemeError.
func (t CustomTheme) Validate() error {
	if !t.Base.IsBase() {
		return CustomThemeInvalidBase
	}
	if t.Keyboard != nil && !t.Keyboard.Validate() {
		return CustomThemeInvalidKeyboardDesign
	}
	colors := &t.CandidateColors
	for _, check := range []struct {
		color *string
		err   CustomThemeError
	}{
		{colors.Text, CustomThemeInvalidCandidateTextColor},
		{colors.Number, CustomThemeInvalidCandidateNumberColor},
		{colors.Accent, CustomThemeInvalidCandidateAccentColor},
		{colors.Selected, CustomThemeInvalidCandidateSelectedColor},
		{colors.SelectedText, CustomThemeInvalidCandidateSelectedTextColor},
		{colors.Hover, CustomThemeInvalidCandidateHoverColor},
		{colors.Surface, CustomThemeInvalidCandidateSurfaceColor},
		{colors.Border, CustomThemeInvalidCandidateBorderColor},
	} {
		if check.color != nil && !text.IsHexColor(*check.color, []int{6}) {
			return check.err
		}
	}
	for _, skin := range []*string{t.CandidateSkin, t.CandidateSkinDark} {
		if skin != nil && !theme.IsSelectableID(*skin) {
			return CustomThemeInvalidCandidateSkin
		}
	}
	return nil
}

// CandidateSkinFor is CustomTheme::candidate_skin_for: in dark mode CandidateSkinDark, falling back to CandidateSkin; in light mode CandidateSkin. ok is false when there is none.
func (t CustomTheme) CandidateSkinFor(dark bool) (skin string, ok bool) {
	if dark && t.CandidateSkinDark != nil {
		return *t.CandidateSkinDark, true
	}
	if t.CandidateSkin != nil {
		return *t.CandidateSkin, true
	}
	return "", false
}

// ValidAndroidKeyboardSkinChoice is valid_android_keyboard_skin_choice (preferences.rs:891-899): an Android keyboard mode slot holds theme:<global theme id other than native> or design:<1-128 bytes without control characters>.
func ValidAndroidKeyboardSkinChoice(value string) bool {
	if id, ok := strings.CutPrefix(value, "theme:"); ok {
		global, known := theme.FromID(id)
		return known && global != theme.Native
	}
	id, ok := strings.CutPrefix(value, "design:")
	return ok && id != "" && len(id) <= 128 && !strings.ContainsFunc(id, unicode.IsControl)
}

// ---- CustomCandidateColors ----

// CustomCandidateColors are the eight candidate colour pickers, each #RRGGBB or unset (preferences.rs:973-1000), #[serde(default)], every unset one omitted. The zero value is the default.
type CustomCandidateColors struct {
	Text   *string `json:"text,omitzero"`
	Number *string `json:"number,omitzero"`
	Accent *string `json:"accent,omitzero"`
	// Selected is the highlighted row's background.
	Selected *string `json:"selected,omitzero"`
	// SelectedText is the highlighted row's text colour (#10740); it overrides every derived choice.
	SelectedText *string `json:"selected_text,omitzero"`
	Hover        *string `json:"hover,omitzero"`
	Surface      *string `json:"surface,omitzero"`
	Border       *string `json:"border,omitzero"`
}

// IsEmpty is CustomCandidateColors::is_empty: no picker set.
func (c CustomCandidateColors) IsEmpty() bool {
	return c.Text == nil && c.Number == nil && c.Accent == nil && c.Selected == nil &&
		c.SelectedText == nil && c.Hover == nil && c.Surface == nil && c.Border == nil
}

// IsZero is IsEmpty, the skip_serializing_if of CustomTheme::candidate_colors.
func (c CustomCandidateColors) IsZero() bool { return c.IsEmpty() }

// UnmarshalJSON starts from the zero value, the default, as #[serde(default)] does.
func (c *CustomCandidateColors) UnmarshalJSON(data []byte) error {
	type plain CustomCandidateColors
	var v plain
	if err := sjson.Unmarshal(data, &v); err != nil {
		return err
	}
	*c = CustomCandidateColors(v)
	return nil
}

// ---- preferences/candidate_color.rs ----

// SelectedTextUpdate is the patch for picking or clearing the selected candidate text colour (preferences/candidate_color.rs:7-16): only the fields the operation rewrites, applied by the caller through the usual save path. It is only ever written.
type SelectedTextUpdate struct {
	SelectedText *string            `json:"selected_text"`
	GlobalTheme  *theme.GlobalTheme `json:"global_theme,omitzero"`
	Base         *theme.GlobalTheme `json:"base,omitzero"`
	ResetSkins   bool               `json:"reset_skins"`
}

// SelectedTextUpdateFor is selected_text_update (candidate_color.rs:19-44). Picking a colour (value non-nil) validates it as CustomTheme.Validate does, stores it upper-cased, selects the custom theme and, when the current theme is not already custom, keeps the current theme as the base (native becomes system) and resets both skin slots. Clearing (value nil) only removes the picked colour.
func SelectedTextUpdateFor(current theme.GlobalTheme, value *string) (SelectedTextUpdate, error) {
	var update SelectedTextUpdate
	if value != nil {
		custom := CustomTheme{}
		picked := *value
		custom.CandidateColors.SelectedText = &picked
		if err := custom.Validate(); err != nil {
			return SelectedTextUpdate{}, err
		}
		upper := enumsASCIIUpper(picked)
		update.SelectedText = &upper
	}
	selecting := update.SelectedText != nil
	update.ResetSkins = selecting && current != theme.Custom
	if selecting {
		custom := theme.Custom
		update.GlobalTheme = &custom
	}
	if update.ResetSkins {
		base := current
		if current == theme.Native {
			base = theme.System
		}
		update.Base = &base
	}
	return update, nil
}

// enumsASCIIUpper is str::to_ascii_uppercase.
func enumsASCIIUpper(value string) string {
	out := []byte(value)
	for i, b := range out {
		if b >= 'a' && b <= 'z' {
			out[i] = b - ('a' - 'A')
		}
	}
	return string(out)
}
