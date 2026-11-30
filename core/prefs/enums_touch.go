package prefs

import (
	"msime/core/base/sjson"
)

// The touch keyboard enums of preferences.rs:122-640 and engine-runtime prefs/types.rs:72-120. Desktop hosts keep them in the document and do not use them.

// ---- TouchKeyboardLayout ----

// TouchKeyboardLayout is the presentation layout of touch keyboard hosts (types.rs:72-87).
type TouchKeyboardLayout uint8

const (
	TouchLayoutTwentySixKey TouchKeyboardLayout = iota
	TouchLayoutNineKey
	TouchLayoutHandwriting
	// TouchLayoutFourteenKey is quanpin 14-key: two adjacent QWERTY letters per key (L and M alone), sharing the nine-key session.
	TouchLayoutFourteenKey
	// TouchLayoutNineKeyShuangpin is nine-key shuangpin over the quanpin engine scheme.
	TouchLayoutNineKeyShuangpin
	// TouchLayoutEighteenKey is quanpin 18-key.
	TouchLayoutEighteenKey
)

var enumsTouchKeyboardLayoutCodec = enumsCodec{rust: "TouchKeyboardLayout", names: []string{"twenty_six_key", "nine_key", "handwriting", "fourteen_key", "nine_key_shuangpin", "eighteen_key"}}

func (l TouchKeyboardLayout) String() string { return enumsTouchKeyboardLayoutCodec.name(uint8(l)) }

func ParseTouchKeyboardLayout(s string) (TouchKeyboardLayout, bool) {
	v, ok := enumsTouchKeyboardLayoutCodec.parse(s)
	return TouchKeyboardLayout(v), ok
}

func (l TouchKeyboardLayout) MarshalText() ([]byte, error) {
	return enumsTouchKeyboardLayoutCodec.marshalText(uint8(l))
}

func (l *TouchKeyboardLayout) UnmarshalJSON(data []byte) error {
	return enumsDecodeStrict(&enumsTouchKeyboardLayoutCodec, data, l)
}

// ---- TouchShuangpinLayout ----

// TouchShuangpinLayout is the letter layout of touch shuangpin, kept apart from quanpin's (types.rs:88-103).
type TouchShuangpinLayout uint8

const (
	TouchShuangpinTwentySixKey TouchShuangpinLayout = iota
	TouchShuangpinFourteenKey
	TouchShuangpinEighteenKey
)

var enumsTouchShuangpinLayoutCodec = enumsCodec{rust: "TouchShuangpinLayout", names: []string{"twenty_six_key", "fourteen_key", "eighteen_key"}}

func (l TouchShuangpinLayout) String() string { return enumsTouchShuangpinLayoutCodec.name(uint8(l)) }

func ParseTouchShuangpinLayout(s string) (TouchShuangpinLayout, bool) {
	v, ok := enumsTouchShuangpinLayoutCodec.parse(s)
	return TouchShuangpinLayout(v), ok
}

func (l TouchShuangpinLayout) MarshalText() ([]byte, error) {
	return enumsTouchShuangpinLayoutCodec.marshalText(uint8(l))
}

func (l *TouchShuangpinLayout) UnmarshalJSON(data []byte) error {
	return enumsDecodeStrict(&enumsTouchShuangpinLayoutCodec, data, l)
}

// ---- TouchWubiLayout ----

// TouchWubiLayout is the letter layout of touch wubi, kept apart from quanpin's and shuangpin's (types.rs:105-118).
type TouchWubiLayout uint8

const (
	TouchWubiTwentySixKey TouchWubiLayout = iota
	TouchWubiFourteenKey
)

var enumsTouchWubiLayoutCodec = enumsCodec{rust: "TouchWubiLayout", names: []string{"twenty_six_key", "fourteen_key"}}

func (l TouchWubiLayout) String() string { return enumsTouchWubiLayoutCodec.name(uint8(l)) }

func ParseTouchWubiLayout(s string) (TouchWubiLayout, bool) {
	v, ok := enumsTouchWubiLayoutCodec.parse(s)
	return TouchWubiLayout(v), ok
}

func (l TouchWubiLayout) MarshalText() ([]byte, error) {
	return enumsTouchWubiLayoutCodec.marshalText(uint8(l))
}

func (l *TouchWubiLayout) UnmarshalJSON(data []byte) error {
	return enumsDecodeStrict(&enumsTouchWubiLayoutCodec, data, l)
}

// ---- TouchTwentySixKeyStyle ----

// TouchTwentySixKeyStyle is the bottom row of the Chinese 26-key letter layer (preferences.rs:122-172). An unknown string reads as Standard.
type TouchTwentySixKeyStyle uint8

const (
	TouchTwentySixKeyStandard TouchTwentySixKeyStyle = iota
	TouchTwentySixKeyCommaPeriod
	TouchTwentySixKeyLongSpace
	TouchTwentySixKeyEmoji
)

var enumsTouchTwentySixKeyStyleCodec = enumsCodec{rust: "TouchTwentySixKeyStyle", names: []string{"standard", "comma_period", "long_space", "emoji"}}

// String is TouchTwentySixKeyStyle::as_str.
func (s TouchTwentySixKeyStyle) String() string {
	return enumsTouchTwentySixKeyStyleCodec.name(uint8(s))
}

// ParseTouchTwentySixKeyStyle is TouchTwentySixKeyStyle::parse.
func ParseTouchTwentySixKeyStyle(s string) (TouchTwentySixKeyStyle, bool) {
	v, ok := enumsTouchTwentySixKeyStyleCodec.parse(s)
	return TouchTwentySixKeyStyle(v), ok
}

func (s TouchTwentySixKeyStyle) MarshalText() ([]byte, error) {
	return enumsTouchTwentySixKeyStyleCodec.marshalText(uint8(s))
}

func (s *TouchTwentySixKeyStyle) UnmarshalJSON(data []byte) error {
	return enumsDecodeLenient(&enumsTouchTwentySixKeyStyleCodec, data, s)
}

// ---- TouchFourteenKeyStyle ----

// TouchFourteenKeyStyle is the bottom row of the 14-key and 18-key letter layers (preferences.rs:174-220). An unknown string reads as Standard.
type TouchFourteenKeyStyle uint8

const (
	TouchFourteenKeyStandard TouchFourteenKeyStyle = iota
	TouchFourteenKeyLongSpace
	TouchFourteenKeyEmoji
)

var enumsTouchFourteenKeyStyleCodec = enumsCodec{rust: "TouchFourteenKeyStyle", names: []string{"standard", "long_space", "emoji"}}

// String is TouchFourteenKeyStyle::as_str.
func (s TouchFourteenKeyStyle) String() string {
	return enumsTouchFourteenKeyStyleCodec.name(uint8(s))
}

// ParseTouchFourteenKeyStyle is TouchFourteenKeyStyle::parse.
func ParseTouchFourteenKeyStyle(s string) (TouchFourteenKeyStyle, bool) {
	v, ok := enumsTouchFourteenKeyStyleCodec.parse(s)
	return TouchFourteenKeyStyle(v), ok
}

func (s TouchFourteenKeyStyle) MarshalText() ([]byte, error) {
	return enumsTouchFourteenKeyStyleCodec.marshalText(uint8(s))
}

func (s *TouchFourteenKeyStyle) UnmarshalJSON(data []byte) error {
	return enumsDecodeLenient(&enumsTouchFourteenKeyStyleCodec, data, s)
}

// ---- TouchFourteenKeyLetterWidths ----

// TouchFourteenKeyLetterWidths is how the three letter rows of the 14-key and 18-key layers share their width (#11051, preferences.rs:222-264). An unknown string reads as Equal.
type TouchFourteenKeyLetterWidths uint8

const (
	TouchFourteenKeyWidthsEqual TouchFourteenKeyLetterWidths = iota
	TouchFourteenKeyWidthsVaried
)

var enumsTouchFourteenKeyLetterWidthsCodec = enumsCodec{rust: "TouchFourteenKeyLetterWidths", names: []string{"equal", "varied"}}

// String is TouchFourteenKeyLetterWidths::as_str.
func (w TouchFourteenKeyLetterWidths) String() string {
	return enumsTouchFourteenKeyLetterWidthsCodec.name(uint8(w))
}

// ParseTouchFourteenKeyLetterWidths is TouchFourteenKeyLetterWidths::parse.
func ParseTouchFourteenKeyLetterWidths(s string) (TouchFourteenKeyLetterWidths, bool) {
	v, ok := enumsTouchFourteenKeyLetterWidthsCodec.parse(s)
	return TouchFourteenKeyLetterWidths(v), ok
}

func (w TouchFourteenKeyLetterWidths) MarshalText() ([]byte, error) {
	return enumsTouchFourteenKeyLetterWidthsCodec.marshalText(uint8(w))
}

func (w *TouchFourteenKeyLetterWidths) UnmarshalJSON(data []byte) error {
	return enumsDecodeLenient(&enumsTouchFourteenKeyLetterWidthsCodec, data, w)
}

// ---- TouchNineKeyStyle ----

// TouchNineKeyStyle is the bottom row of the nine-key letter layer (preferences.rs:266-316). An unknown string reads as Standard.
type TouchNineKeyStyle uint8

const (
	TouchNineKeyStandard TouchNineKeyStyle = iota
	TouchNineKeyCommaPeriod
	TouchNineKeyEmoji
	TouchNineKeyTallReturn
)

var enumsTouchNineKeyStyleCodec = enumsCodec{rust: "TouchNineKeyStyle", names: []string{"standard", "comma_period", "emoji", "tall_return"}}

// String is TouchNineKeyStyle::as_str.
func (s TouchNineKeyStyle) String() string { return enumsTouchNineKeyStyleCodec.name(uint8(s)) }

// ParseTouchNineKeyStyle is TouchNineKeyStyle::parse.
func ParseTouchNineKeyStyle(s string) (TouchNineKeyStyle, bool) {
	v, ok := enumsTouchNineKeyStyleCodec.parse(s)
	return TouchNineKeyStyle(v), ok
}

func (s TouchNineKeyStyle) MarshalText() ([]byte, error) {
	return enumsTouchNineKeyStyleCodec.marshalText(uint8(s))
}

func (s *TouchNineKeyStyle) UnmarshalJSON(data []byte) error {
	return enumsDecodeLenient(&enumsTouchNineKeyStyleCodec, data, s)
}

// ---- TouchNumberPadSpace ----

// TouchNumberPadSpace is where the nine-grid number pad puts the space key (preferences.rs:318-368). The default PlatformDefault draws each host's factory arrangement. An unknown string reads as PlatformDefault.
type TouchNumberPadSpace uint8

const (
	TouchNumberPadSpacePlatformDefault TouchNumberPadSpace = iota
	TouchNumberPadSpaceRightColumn
	TouchNumberPadSpaceAfterZero
	TouchNumberPadSpaceBeforeZero
)

var enumsTouchNumberPadSpaceCodec = enumsCodec{rust: "TouchNumberPadSpace", names: []string{"platform_default", "right_column", "after_zero", "before_zero"}}

// String is TouchNumberPadSpace::as_str.
func (s TouchNumberPadSpace) String() string { return enumsTouchNumberPadSpaceCodec.name(uint8(s)) }

// ParseTouchNumberPadSpace is TouchNumberPadSpace::parse.
func ParseTouchNumberPadSpace(s string) (TouchNumberPadSpace, bool) {
	v, ok := enumsTouchNumberPadSpaceCodec.parse(s)
	return TouchNumberPadSpace(v), ok
}

func (s TouchNumberPadSpace) MarshalText() ([]byte, error) {
	return enumsTouchNumberPadSpaceCodec.marshalText(uint8(s))
}

func (s *TouchNumberPadSpace) UnmarshalJSON(data []byte) error {
	return enumsDecodeLenient(&enumsTouchNumberPadSpaceCodec, data, s)
}

// ---- TouchOneHandedSidePanel ----

// TouchOneHandedSidePanel is what the free side of a large screen's one-handed mode shows (#10203, preferences.rs:370-420). An unknown string is kept verbatim as an unknown panel: hosts draw it as Off, and saving or exporting writes it back unchanged, so an older version neither drops nor overwrites a newer version's choice. A value that is not a string is an error. The zero value is Off, the default, which is not written.
type TouchOneHandedSidePanel struct {
	kind    enumsSidePanelKind
	unknown string
}

type enumsSidePanelKind uint8

const (
	enumsSidePanelOff enumsSidePanelKind = iota
	enumsSidePanelNumberPad
	enumsSidePanelUnknown
)

var (
	// TouchOneHandedSidePanelOff leaves the side empty.
	TouchOneHandedSidePanelOff = TouchOneHandedSidePanel{}
	// TouchOneHandedSidePanelNumberPad is a 3 x 4 dial pad.
	TouchOneHandedSidePanelNumberPad = TouchOneHandedSidePanel{kind: enumsSidePanelNumberPad}
)

// TouchOneHandedSidePanelFromWire is TouchOneHandedSidePanel::from_wire: off and number_pad are the known panels, every other string is an unknown panel holding it.
func TouchOneHandedSidePanelFromWire(value string) TouchOneHandedSidePanel {
	switch value {
	case "off":
		return TouchOneHandedSidePanelOff
	case "number_pad":
		return TouchOneHandedSidePanelNumberPad
	}
	return TouchOneHandedSidePanel{kind: enumsSidePanelUnknown, unknown: value}
}

// String is TouchOneHandedSidePanel::as_str: the wire form, an unknown panel's verbatim.
func (p TouchOneHandedSidePanel) String() string {
	switch p.kind {
	case enumsSidePanelNumberPad:
		return "number_pad"
	case enumsSidePanelUnknown:
		return p.unknown
	}
	return "off"
}

// IsUnknown reports whether this is a panel a newer version added (TouchOneHandedSidePanel::Unknown).
func (p TouchOneHandedSidePanel) IsUnknown() bool { return p.kind == enumsSidePanelUnknown }

// IsZero is TouchOneHandedSidePanel::is_default.
func (p TouchOneHandedSidePanel) IsZero() bool { return p.kind == enumsSidePanelOff }

// MarshalText writes the wire form.
func (p TouchOneHandedSidePanel) MarshalText() ([]byte, error) { return []byte(p.String()), nil }

// UnmarshalJSON reads any string through TouchOneHandedSidePanelFromWire and fails on anything else.
func (p *TouchOneHandedSidePanel) UnmarshalJSON(data []byte) error {
	var value string
	if err := sjson.Unmarshal(data, &value); err != nil {
		return err
	}
	*p = TouchOneHandedSidePanelFromWire(value)
	return nil
}

// ---- TouchLanguageKeySide ----

// TouchLanguageKeySide is which side of the space bar the Chinese/English key sits on (#10228, preferences.rs:422-464). An unknown string reads as Right.
type TouchLanguageKeySide uint8

const (
	TouchLanguageKeyRight TouchLanguageKeySide = iota
	TouchLanguageKeyLeft
)

var enumsTouchLanguageKeySideCodec = enumsCodec{rust: "TouchLanguageKeySide", names: []string{"right", "left"}}

// String is TouchLanguageKeySide::as_str.
func (s TouchLanguageKeySide) String() string { return enumsTouchLanguageKeySideCodec.name(uint8(s)) }

// ParseTouchLanguageKeySide is TouchLanguageKeySide::parse.
func ParseTouchLanguageKeySide(s string) (TouchLanguageKeySide, bool) {
	v, ok := enumsTouchLanguageKeySideCodec.parse(s)
	return TouchLanguageKeySide(v), ok
}

func (s TouchLanguageKeySide) MarshalText() ([]byte, error) {
	return enumsTouchLanguageKeySideCodec.marshalText(uint8(s))
}

func (s *TouchLanguageKeySide) UnmarshalJSON(data []byte) error {
	return enumsDecodeLenient(&enumsTouchLanguageKeySideCodec, data, s)
}

// ---- TouchNineKeySwipeDigits ----

// TouchNineKeySwipeDigits is the vertical swipe on the pinyin nine-key 1-9 keys (#10229, preferences.rs:466-512). An unknown string reads as Off.
type TouchNineKeySwipeDigits uint8

const (
	TouchNineKeySwipeOff TouchNineKeySwipeDigits = iota
	TouchNineKeySwipeUp
	TouchNineKeySwipeDown
)

var enumsTouchNineKeySwipeDigitsCodec = enumsCodec{rust: "TouchNineKeySwipeDigits", names: []string{"off", "up", "down"}}

// String is TouchNineKeySwipeDigits::as_str.
func (d TouchNineKeySwipeDigits) String() string {
	return enumsTouchNineKeySwipeDigitsCodec.name(uint8(d))
}

// ParseTouchNineKeySwipeDigits is TouchNineKeySwipeDigits::parse.
func ParseTouchNineKeySwipeDigits(s string) (TouchNineKeySwipeDigits, bool) {
	v, ok := enumsTouchNineKeySwipeDigitsCodec.parse(s)
	return TouchNineKeySwipeDigits(v), ok
}

func (d TouchNineKeySwipeDigits) MarshalText() ([]byte, error) {
	return enumsTouchNineKeySwipeDigitsCodec.marshalText(uint8(d))
}

func (d *TouchNineKeySwipeDigits) UnmarshalJSON(data []byte) error {
	return enumsDecodeLenient(&enumsTouchNineKeySwipeDigitsCodec, data, d)
}

// ---- NextWordPredictionButtons ----

// NextWordPredictionButtons is which buttons the candidate bar shows while next-word predictions are up (#10078, preferences.rs:514-560). An unknown string reads as ExpandOnly.
type NextWordPredictionButtons uint8

const (
	NextWordPredictionExpandOnly NextWordPredictionButtons = iota
	NextWordPredictionCloseAndExpand
	NextWordPredictionCloseOnly
)

var enumsNextWordPredictionButtonsCodec = enumsCodec{rust: "NextWordPredictionButtons", names: []string{"expand_only", "close_and_expand", "close_only"}}

// String is NextWordPredictionButtons::as_str.
func (b NextWordPredictionButtons) String() string {
	return enumsNextWordPredictionButtonsCodec.name(uint8(b))
}

// ParseNextWordPredictionButtons is NextWordPredictionButtons::parse.
func ParseNextWordPredictionButtons(s string) (NextWordPredictionButtons, bool) {
	v, ok := enumsNextWordPredictionButtonsCodec.parse(s)
	return NextWordPredictionButtons(v), ok
}

func (b NextWordPredictionButtons) MarshalText() ([]byte, error) {
	return enumsNextWordPredictionButtonsCodec.marshalText(uint8(b))
}

func (b *NextWordPredictionButtons) UnmarshalJSON(data []byte) error {
	return enumsDecodeLenient(&enumsNextWordPredictionButtonsCodec, data, b)
}

// ---- NumberKeypadOrder ----

// NumberKeypadOrder is the arrangement of the nine-grid number layer (preferences.rs:562-571).
type NumberKeypadOrder uint8

const (
	// NumberKeypadPhone has 1 2 3 on top.
	NumberKeypadPhone NumberKeypadOrder = iota
	// NumberKeypadCalculator has 7 8 9 on top.
	NumberKeypadCalculator
)

var enumsNumberKeypadOrderCodec = enumsCodec{rust: "NumberKeypadOrder", names: []string{"phone", "calculator"}}

func (o NumberKeypadOrder) String() string { return enumsNumberKeypadOrderCodec.name(uint8(o)) }

func ParseNumberKeypadOrder(s string) (NumberKeypadOrder, bool) {
	v, ok := enumsNumberKeypadOrderCodec.parse(s)
	return NumberKeypadOrder(v), ok
}

func (o NumberKeypadOrder) MarshalText() ([]byte, error) {
	return enumsNumberKeypadOrderCodec.marshalText(uint8(o))
}

func (o *NumberKeypadOrder) UnmarshalJSON(data []byte) error {
	return enumsDecodeStrict(&enumsNumberKeypadOrderCodec, data, o)
}

// ---- TextEditButton ----

// TextEditButton is an orderable side action of the text editing panel (preferences.rs:573-585). It has no Rust Default; the zero value is Copy, the first variant.
type TextEditButton uint8

const (
	TextEditCopy TextEditButton = iota
	TextEditPaste
	TextEditSelectAll
	TextEditCut
	TextEditSpace
	TextEditNumberPad
	TextEditDelete
	TextEditSelectLine
)

var enumsTextEditButtonCodec = enumsCodec{rust: "TextEditButton", names: []string{"copy", "paste", "select_all", "cut", "space", "number_pad", "delete", "select_line"}}

func (b TextEditButton) String() string { return enumsTextEditButtonCodec.name(uint8(b)) }

func ParseTextEditButton(s string) (TextEditButton, bool) {
	v, ok := enumsTextEditButtonCodec.parse(s)
	return TextEditButton(v), ok
}

func (b TextEditButton) MarshalText() ([]byte, error) {
	return enumsTextEditButtonCodec.marshalText(uint8(b))
}

func (b *TextEditButton) UnmarshalJSON(data []byte) error {
	return enumsDecodeStrict(&enumsTextEditButtonCodec, data, b)
}

// TextEditButtonOrder is Preferences::touch_text_edit_button_order, a Vec<TextEditButton> read through deserialize_text_edit_button_order (preferences.rs:594-616).
type TextEditButtonOrder []TextEditButton

// DefaultTextEditButtonOrder is default_text_edit_button_order: the left column top to bottom, then the right column's first three cells, the last one in the middle of the bottom row. The slice is new on every call.
func DefaultTextEditButtonOrder() TextEditButtonOrder {
	return TextEditButtonOrder{TextEditCopy, TextEditPaste, TextEditSelectAll, TextEditCut, TextEditSpace, TextEditNumberPad, TextEditDelete, TextEditSelectLine}
}

// UnmarshalJSON always yields a complete order: actions this version knows keep the position of their first appearance, unknown names, repeats and elements that are not an action are dropped, and missing actions follow in default order. A value that is not an array is an error. Validation of a struct handed over directly stays strict.
func (o *TextEditButtonOrder) UnmarshalJSON(data []byte) error {
	var values []any
	if err := sjson.Unmarshal(data, &values); err != nil {
		return err
	}
	order := make(TextEditButtonOrder, 0, len(enumsTextEditButtonCodec.names))
	seen := map[TextEditButton]bool{}
	for _, value := range values {
		v, err := enumsTextEditButtonCodec.fromValue(value)
		if err != nil || seen[TextEditButton(v)] {
			continue
		}
		seen[TextEditButton(v)] = true
		order = append(order, TextEditButton(v))
	}
	for _, button := range DefaultTextEditButtonOrder() {
		if !seen[button] {
			order = append(order, button)
		}
	}
	*o = order
	return nil
}

// ---- TwentySixKeyNumberLayout ----

// TwentySixKeyNumberLayout is the number layer the 26-key 123 key opens (preferences.rs:618-627).
type TwentySixKeyNumberLayout uint8

const (
	TwentySixKeyNumberRow TwentySixKeyNumberLayout = iota
	TwentySixKeyNumberNineKey
)

var enumsTwentySixKeyNumberLayoutCodec = enumsCodec{rust: "TwentySixKeyNumberLayout", names: []string{"row", "nine_key"}}

func (l TwentySixKeyNumberLayout) String() string {
	return enumsTwentySixKeyNumberLayoutCodec.name(uint8(l))
}

func ParseTwentySixKeyNumberLayout(s string) (TwentySixKeyNumberLayout, bool) {
	v, ok := enumsTwentySixKeyNumberLayoutCodec.parse(s)
	return TwentySixKeyNumberLayout(v), ok
}

func (l TwentySixKeyNumberLayout) MarshalText() ([]byte, error) {
	return enumsTwentySixKeyNumberLayoutCodec.marshalText(uint8(l))
}

func (l *TwentySixKeyNumberLayout) UnmarshalJSON(data []byte) error {
	return enumsDecodeStrict(&enumsTwentySixKeyNumberLayoutCodec, data, l)
}

// ---- TouchSpellingPosition ----

// TouchSpellingPosition is where touch keyboards put the spelling being typed (preferences.rs:629-638).
type TouchSpellingPosition uint8

const (
	// TouchSpellingEditor writes it into the text field as composition.
	TouchSpellingEditor TouchSpellingPosition = iota
	// TouchSpellingCandidateBar draws it only on the candidate bar.
	TouchSpellingCandidateBar
)

var enumsTouchSpellingPositionCodec = enumsCodec{rust: "TouchSpellingPosition", names: []string{"editor", "candidate_bar"}}

func (p TouchSpellingPosition) String() string { return enumsTouchSpellingPositionCodec.name(uint8(p)) }

func ParseTouchSpellingPosition(s string) (TouchSpellingPosition, bool) {
	v, ok := enumsTouchSpellingPositionCodec.parse(s)
	return TouchSpellingPosition(v), ok
}

func (p TouchSpellingPosition) MarshalText() ([]byte, error) {
	return enumsTouchSpellingPositionCodec.marshalText(uint8(p))
}

func (p *TouchSpellingPosition) UnmarshalJSON(data []byte) error {
	return enumsDecodeStrict(&enumsTouchSpellingPositionCodec, data, p)
}

// ---- TextTrackpadPreferences ----

// TextTrackpadPreferences is the Android text editing trackpad's local preference (preferences.rs:640-679), #[serde(default)], not synced with the account.
type TextTrackpadPreferences struct {
	Enabled      bool   `json:"enabled"`
	HoldToOpen   bool   `json:"hold_to_open"`
	HorizontalDp uint16 `json:"horizontal_dp"`
	VerticalDp   uint16 `json:"vertical_dp"`
	TapSelection bool   `json:"tap_selection"`
	Haptics      bool   `json:"haptics"`
	Trail        bool   `json:"trail"`
	Magnifier    bool   `json:"magnifier"`
}

// The step bounds TextTrackpadPreferences.Validate accepts.
const (
	TextTrackpadHorizontalMinDp uint16 = 4
	TextTrackpadHorizontalMaxDp uint16 = 48
	TextTrackpadVerticalMinDp   uint16 = 8
	TextTrackpadVerticalMaxDp   uint16 = 96
)

// DefaultTextTrackpadPreferences is TextTrackpadPreferences::default.
func DefaultTextTrackpadPreferences() TextTrackpadPreferences {
	return TextTrackpadPreferences{
		HorizontalDp: 12,
		VerticalDp:   28,
		TapSelection: true,
		Haptics:      true,
		Trail:        true,
		Magnifier:    true,
	}
}

// Validate is TextTrackpadPreferences::validate: both steps within their bounds.
func (p TextTrackpadPreferences) Validate() bool {
	return p.HorizontalDp >= TextTrackpadHorizontalMinDp && p.HorizontalDp <= TextTrackpadHorizontalMaxDp &&
		p.VerticalDp >= TextTrackpadVerticalMinDp && p.VerticalDp <= TextTrackpadVerticalMaxDp
}

// UnmarshalJSON starts from the default, as #[serde(default)] does.
func (p *TextTrackpadPreferences) UnmarshalJSON(data []byte) error {
	type plain TextTrackpadPreferences
	v := plain(DefaultTextTrackpadPreferences())
	if err := sjson.Unmarshal(data, &v); err != nil {
		return err
	}
	*p = TextTrackpadPreferences(v)
	return nil
}
