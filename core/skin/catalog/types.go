package catalog

import (
	"fmt"
	"slices"
	"strings"

	"msime/core/theme"
)

// The types of catalog.rs:34-606 as serde writes them: struct members in declaration order under their serde names, Option members without skip_serializing_if as nullable pointers, the skipped ones omitted when absent (omitzero) or empty (omitempty). Every type round-trips through core/base/sjson to the bytes serde_json writes for the Rust value.

// CandidatePalette is one mode's candidate colours as the manifest wrote them (catalog.rs:34-86); renderers normalize them (NormalizedColor) before drawing. The struct has no rename_all, so its members keep their snake_case names, except show_selected_bar, which serializes as showSelectedBar.
type CandidatePalette struct {
	Accent   *string `json:"accent"`
	Selected *string `json:"selected"`
	Hover    *string `json:"hover"`
	Surface  *string `json:"surface"`
	Border   *string `json:"border"`
	Text     *string `json:"text"`
	Number   *string `json:"number"`
	// Translation is the secondary candidate text (translations, comments).
	Translation                  *string               `json:"translation"`
	TranslationPos               *string               `json:"translation_pos,omitzero"`
	TranslationSeparator         *string               `json:"translation_separator,omitzero"`
	CandidateText                *string               `json:"candidate_text,omitzero"`
	PreeditText                  *string               `json:"preedit_text,omitzero"`
	PreeditCaret                 *string               `json:"preedit_caret,omitzero"`
	SelectedText                 *string               `json:"selected_text,omitzero"`
	SelectedNumber               *string               `json:"selected_number,omitzero"`
	SelectedTranslation          *string               `json:"selected_translation,omitzero"`
	SelectedTranslationPos       *string               `json:"selected_translation_pos,omitzero"`
	SelectedTranslationSeparator *string               `json:"selected_translation_separator,omitzero"`
	SelectedBar                  *string               `json:"selected_bar,omitzero"`
	PreeditBackground            *string               `json:"preedit_background,omitzero"`
	PreeditDivider               *string               `json:"preedit_divider,omitzero"`
	PageArrowDivider             *string               `json:"page_arrow_divider,omitzero"`
	BackdropOpacity              *float64              `json:"backdrop_opacity,omitzero"`
	BackdropLuminosity           *float64              `json:"backdrop_luminosity,omitzero"`
	Menu                         *CandidateMenuPalette `json:"menu,omitzero"`
	// ShowSelectedBar is #[serde(rename(serialize = "showSelectedBar", deserialize = "show_selected_bar"))]; a catalog is read from what serde wrote, so the serialized name is the one here.
	ShowSelectedBar *bool `json:"showSelectedBar"`
}

// CandidateMenuPalette is the candidate window's context menu colours (catalog.rs:88-99).
type CandidateMenuPalette struct {
	Background *string `json:"background,omitzero"`
	Border     *string `json:"border,omitzero"`
	Text       *string `json:"text,omitzero"`
	Hover      *string `json:"hover,omitzero"`
}

// CandidateColors are the candidate palettes per mode (catalog.rs:101-106), dark first as declared.
type CandidateColors struct {
	Dark  CandidatePalette `json:"dark"`
	Light CandidatePalette `json:"light"`
}

// SkinSummary is one installed package as scan lists it (catalog.rs:198-306), #[serde(rename_all = "camelCase")].
type SkinSummary struct {
	SchemaVersion uint8             `json:"schemaVersion"`
	ID            string            `json:"id"`
	Name          string            `json:"name"`
	Version       string            `json:"version"`
	Base          theme.GlobalTheme `json:"base"`
	Author        *string           `json:"author"`
	Description   *string           `json:"description"`
	Layouts       []string          `json:"layouts"`
	Themes        []string          `json:"themes"`
	MinWidthDip   float64           `json:"minWidthDip"`
	// Canvas is base = "canvas"; Base is then System.
	Canvas              bool     `json:"canvas,omitzero"`
	CornerRadiusDip     *float64 `json:"cornerRadiusDip"`
	BorderWidthDip      *float64 `json:"borderWidthDip,omitzero"`
	ItemCornerRadiusDip *float64 `json:"itemCornerRadiusDip,omitzero"`
	Shadow              *string  `json:"shadow,omitzero"`
	Backdrop            *string  `json:"backdrop,omitzero"`
	FontFamily          *string  `json:"fontFamily,omitzero"`
	PageArrows          *bool    `json:"pageArrows,omitzero"`
	FitContent          *bool    `json:"fitContent,omitzero"`
	ExpandPanel         *bool    `json:"expandPanel,omitzero"`
	ExpandRows          *uint8   `json:"expandRows,omitzero"`
	// Geometry, Horizontal and Vertical are omitted when every member is absent (SkinGeometry::is_empty), which is the Go zero value.
	Geometry       SkinGeometry        `json:"geometry,omitzero"`
	Horizontal     SkinGeometry        `json:"horizontal,omitzero"`
	Vertical       SkinGeometry        `json:"vertical,omitzero"`
	ResolvedLayout *ResolvedSkinLayout `json:"resolvedLayout,omitzero"`
	// DecorationTopDip and DecorationWidthDip are both above zero for a decorated package.
	DecorationTopDip   float64 `json:"decorationTopDip"`
	DecorationWidthDip float64 `json:"decorationWidthDip"`
	// DecorationImage is relative to the package; set only for a decorated package.
	DecorationImage            *string                  `json:"decorationImage"`
	DecorationAlign            DecorationAlign          `json:"decorationAlign"`
	DecorationCandidate        *SkinDecorationCandidate `json:"decorationCandidate,omitzero"`
	DecorationMotion           DecorationMotion         `json:"decorationMotion"`
	DecorationMotionPeriodMs   uint16                   `json:"decorationMotionPeriodMs"`
	DecorationFrames           uint32                   `json:"decorationFrames"`
	Background                 *SkinBackground          `json:"background"`
	Toolbar                    SkinToolbar              `json:"toolbar"`
	ToolbarImage               *SkinToolbarImage        `json:"toolbarImage,omitzero"`
	ToolbarIconCornerRadiusDip *float64                 `json:"toolbarIconCornerRadiusDip,omitzero"`
	BorderImage                *SkinBorderImage         `json:"borderImage,omitzero"`
	ContentInsetsDip           *SkinInsets              `json:"contentInsetsDip,omitzero"`
	LineGapDip                 *float64                 `json:"lineGapDip,omitzero"`
	OuterInsetsDip             *SkinInsets              `json:"outerInsetsDip,omitzero"`
	Decorations                []SkinFreeDecoration     `json:"decorations,omitempty"`
	ToolbarStylesheet          *string                  `json:"toolbarStylesheet"`
	Preview                    *string                  `json:"preview"`
	Candidate                  CandidateColors          `json:"candidate"`
	PanelCandidate             *CandidateColors         `json:"panelCandidate,omitzero"`
	Animation                  SkinAnimation            `json:"animation"`
	License                    *SkinLicense             `json:"license"`
	// Notices are hints that do not stop the package from loading; they are not catalog issues.
	Notices []string `json:"notices,omitempty"`
}

// SupportsTheme is supports_theme (catalog.rs:571-573): whether the manifest declares the mode.
func (s *SkinSummary) SupportsTheme(mode string) bool {
	return slices.Contains(s.Themes, mode)
}

// Supports is supports (catalog.rs:576-578): compatibility comes from the manifest, not the base skin's capabilities.
func (s *SkinSummary) Supports(layout, mode string) bool {
	return slices.Contains(s.Layouts, layout) && s.SupportsTheme(mode)
}

// SkinAnimationPreset is a fixed animation name (catalog.rs:308-319), snake_case.
type SkinAnimationPreset string

const (
	SkinAnimationNone      SkinAnimationPreset = "none"
	SkinAnimationFade      SkinAnimationPreset = "fade"
	SkinAnimationFadeScale SkinAnimationPreset = "fade_scale"
	SkinAnimationSlideUp   SkinAnimationPreset = "slide_up"
	SkinAnimationSpring    SkinAnimationPreset = "spring"
	SkinAnimationGlow      SkinAnimationPreset = "glow"
)

// UnmarshalText accepts only the serde variant names.
func (p *SkinAnimationPreset) UnmarshalText(data []byte) error {
	return typesEnum(data, (*string)(p), "none", "fade", "fade_scale", "slide_up", "spring", "glow")
}

// SkinAnimation is the version 2 candidate window motion (catalog.rs:334-345), camelCase.
type SkinAnimation struct {
	Enter      SkinAnimationPreset `json:"enter"`
	Exit       SkinAnimationPreset `json:"exit"`
	Selection  SkinAnimationPreset `json:"selection"`
	DurationMs uint16              `json:"durationMs"`
	StaggerMs  uint16              `json:"staggerMs"`
	// Declared says which presets the manifest wrote; the others are defaults.
	Declared SkinAnimationDeclared `json:"declared"`
}

// SkinAnimationDeclared is SkinAnimationDeclared (catalog.rs:347-354).
type SkinAnimationDeclared struct {
	Enter     bool `json:"enter"`
	Exit      bool `json:"exit"`
	Selection bool `json:"selection"`
}

// DecorationAlign is where the decoration sits along the card's top edge (catalog.rs:392-400), lowercase; Rust's default is right.
type DecorationAlign string

const (
	DecorationAlignLeft   DecorationAlign = "left"
	DecorationAlignCenter DecorationAlign = "center"
	DecorationAlignRight  DecorationAlign = "right"
)

// UnmarshalText accepts only the serde variant names.
func (a *DecorationAlign) UnmarshalText(data []byte) error {
	return typesEnum(data, (*string)(a), "left", "center", "right")
}

// DecorationMotion is the decoration's idle motion (catalog.rs:402-416), snake_case.
type DecorationMotion string

const (
	DecorationMotionNone    DecorationMotion = "none"
	DecorationMotionFloat   DecorationMotion = "float"
	DecorationMotionSway    DecorationMotion = "sway"
	DecorationMotionBreathe DecorationMotion = "breathe"
	DecorationMotionBounce  DecorationMotion = "bounce"
)

// UnmarshalText accepts only the serde variant names.
func (m *DecorationMotion) UnmarshalText(data []byte) error {
	return typesEnum(data, (*string)(m), "none", "float", "sway", "breathe", "bounce")
}

// BackgroundFit is how a background image fills the card (catalog.rs:434-444), lowercase.
type BackgroundFit string

const (
	BackgroundFitCover   BackgroundFit = "cover"
	BackgroundFitContain BackgroundFit = "contain"
	BackgroundFitStretch BackgroundFit = "stretch"
)

// UnmarshalText accepts only the serde variant names.
func (f *BackgroundFit) UnmarshalText(data []byte) error {
	return typesEnum(data, (*string)(f), "cover", "contain", "stretch")
}

// SkinBackground is the image drawn over the card surface (catalog.rs:446-454), camelCase.
type SkinBackground struct {
	// Image is relative to the package.
	Image string        `json:"image"`
	Fit   BackgroundFit `json:"fit"`
	// Opacity is 0-1, multiplied into the image.
	Opacity float64 `json:"opacity"`
}

// ToolbarPalette is one mode's toolbar colours, normalized by the scan (catalog.rs:456-467); no rename_all.
type ToolbarPalette struct {
	Background *string `json:"background"`
	Border     *string `json:"border"`
	// Handle is the drag handle.
	Handle  *string `json:"handle"`
	Divider *string `json:"divider"`
	Icon    *string `json:"icon"`
	// Hover is the hovered button fill.
	Hover *string `json:"hover"`
}

// SkinToolbar is the floating toolbar's geometry and colours (catalog.rs:469-476), camelCase.
type SkinToolbar struct {
	CornerRadiusDip *float64       `json:"cornerRadiusDip"`
	Dark            ToolbarPalette `json:"dark"`
	Light           ToolbarPalette `json:"light"`
}

// SkinLength is a length in DIP, or in em of the candidate font size when Em (catalog.rs:478-484).
type SkinLength struct {
	Value float64 `json:"value"`
	Em    bool    `json:"em"`
}

// SkinInsets are four DIP insets (catalog.rs:486-493).
type SkinInsets struct {
	Top    float64 `json:"top"`
	Right  float64 `json:"right"`
	Bottom float64 `json:"bottom"`
	Left   float64 `json:"left"`
}

// SkinGeometry is the candidate window geometry a manifest declares (catalog.rs:495-529), camelCase, every member omitted when absent; its zero value is SkinGeometry::is_empty.
type SkinGeometry struct {
	Padding               *SkinLength `json:"padding,omitzero"`
	ItemGap               *SkinLength `json:"itemGap,omitzero"`
	ItemExtraHeight       *SkinLength `json:"itemExtraHeight,omitzero"`
	NumberInset           *SkinLength `json:"numberInset,omitzero"`
	ItemPaddingRight      *SkinLength `json:"itemPaddingRight,omitzero"`
	ItemMinWidth          *SkinLength `json:"itemMinWidth,omitzero"`
	NumberGap             *SkinLength `json:"numberGap,omitzero"`
	NumberScale           *float64    `json:"numberScale,omitzero"`
	SelectedBarWidth      *SkinLength `json:"selectedBarWidth,omitzero"`
	SelectedBarHeightEm   *float64    `json:"selectedBarHeightEm,omitzero"`
	SelectedBarInside     *bool       `json:"selectedBarInside,omitzero"`
	ItemCornersFollowCard *bool       `json:"itemCornersFollowCard,omitzero"`
	JustifyRows           *bool       `json:"justifyRows,omitzero"`
	TrimHiddenPreeditGap  *bool       `json:"trimHiddenPreeditGap,omitzero"`
	PageArrowStyle        *string     `json:"pageArrowStyle,omitzero"`
	PreeditMarginDip      *SkinInsets `json:"preeditMarginDip,omitzero"`
}

// SkinBorderImage is the canvas nine-slice panel (catalog.rs:531-543), camelCase.
type SkinBorderImage struct {
	Source      string     `json:"source"`
	LightSource *string    `json:"lightSource,omitzero"`
	SliceDip    []float64  `json:"sliceDip"`
	StretchDip  *[]float64 `json:"stretchDip,omitzero"`
	WidthDip    *[]float64 `json:"widthDip,omitzero"`
	Fill        bool       `json:"fill"`
}

// SkinFreeDecoration is one canvas pendant (catalog.rs:545-555), camelCase.
type SkinFreeDecoration struct {
	Image      string  `json:"image"`
	Anchor     string  `json:"anchor"`
	OffsetXDip float64 `json:"offsetXDip"`
	OffsetYDip float64 `json:"offsetYDip"`
	WidthDip   float64 `json:"widthDip"`
	HeightDip  float64 `json:"heightDip"`
	ZIndex     int32   `json:"zIndex"`
}

// SkinLicense is the licence metadata a manifest declares (catalog.rs:562-567); informational only.
type SkinLicense struct {
	Code   *string `json:"code"`
	Assets *string `json:"assets"`
	Source *string `json:"source"`
}

// SkinIssue is a folder scan ignored and why (catalog.rs:581-585).
type SkinIssue struct {
	Folder string `json:"folder"`
	Reason string `json:"reason"`
}

// SkinCatalog is what scan returns (catalog.rs:587-591): the packages in directory order and the folders it ignored.
type SkinCatalog struct {
	Packages []SkinSummary `json:"packages"`
	Issues   []SkinIssue   `json:"issues"`
}

// typesEnum stores data in target when it is one of names and fails as serde's unknown variant otherwise.
func typesEnum(data []byte, target *string, names ...string) error {
	value := string(data)
	if !slices.Contains(names, value) {
		return fmt.Errorf("unknown variant `%s`, expected one of `%s`", value, strings.Join(names, "`, `"))
	}
	*target = value
	return nil
}
