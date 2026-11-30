package catalog

// The types SkinSummary holds that catalog.rs declares in its submodules: factory_layout.rs, decoration_candidate.rs and toolbar_image.rs, with their serde names.

// ResolvedSkinLayout is the drawing layout after the factory inheritance (catalog/factory_layout.rs:8-24), camelCase. Unlike in SkinSummary, its geometries are always written.
type ResolvedSkinLayout struct {
	CornerRadiusDip     float64      `json:"cornerRadiusDip"`
	BorderWidthDip      float64      `json:"borderWidthDip"`
	ItemCornerRadiusDip float64      `json:"itemCornerRadiusDip"`
	Shadow              *string      `json:"shadow,omitzero"`
	PageArrows          bool         `json:"pageArrows"`
	FitContent          bool         `json:"fitContent"`
	ExpandPanel         bool         `json:"expandPanel"`
	ExpandRows          uint8        `json:"expandRows"`
	Geometry            SkinGeometry `json:"geometry"`
	Horizontal          SkinGeometry `json:"horizontal"`
	Vertical            SkinGeometry `json:"vertical"`
}

// SkinDecorationCandidate is the current page's candidate drawn over the decoration (catalog/decoration_candidate.rs:5-23), camelCase. Index 0 follows the highlight, 1 and up are page positions.
type SkinDecorationCandidate struct {
	Index          uint8   `json:"index"`
	FontSizeDip    float64 `json:"fontSizeDip"`
	MinFontSizeDip float64 `json:"minFontSizeDip"`
	// MaxWidthDip 0 uses the decoration's width.
	MaxWidthDip float64 `json:"maxWidthDip"`
	// Color is the manifest's declaration; ResolvedColor is the eight-digit hex hosts read.
	Color         string                  `json:"color"`
	ResolvedColor string                  `json:"resolvedColor"`
	AlignH        DecorationAlign         `json:"alignH"`
	AlignV        DecorationVerticalAlign `json:"alignV"`
	OffsetXDip    float64                 `json:"offsetXDip"`
	OffsetYDip    float64                 `json:"offsetYDip"`
	StripBadge    bool                    `json:"stripBadge"`
}

// DecorationVerticalAlign is DecorationVerticalAlign (catalog/decoration_candidate.rs:25-31), lowercase.
type DecorationVerticalAlign string

const (
	DecorationVerticalAlignTop    DecorationVerticalAlign = "top"
	DecorationVerticalAlignCenter DecorationVerticalAlign = "center"
	DecorationVerticalAlignBottom DecorationVerticalAlign = "bottom"
)

// UnmarshalText accepts only the serde variant names.
func (a *DecorationVerticalAlign) UnmarshalText(data []byte) error {
	return typesEnum(data, (*string)(a), "top", "center", "bottom")
}

// SkinToolbarButtonLook is a toolbar image button's size and fill (catalog/toolbar_image.rs:29-37), camelCase.
type SkinToolbarButtonLook struct {
	WidthDip  *float64 `json:"widthDip"`
	HeightDip *float64 `json:"heightDip"`
	// IconSizeDip nil lets the renderer take 0.82 of the button's shorter side.
	IconSizeDip *float64 `json:"iconSizeDip"`
	Background  *string  `json:"background"`
}

// SkinToolbarImageButton is one button of an image toolbar (catalog/toolbar_image.rs:39-49), camelCase, with the look flattened into it (#[serde(flatten)], the json embed option).
type SkinToolbarImageButton struct {
	Visible *bool                 `json:"visible"`
	XDip    *float64              `json:"xDip"`
	YDip    *float64              `json:"yDip"`
	Look    SkinToolbarButtonLook `json:",embed"`
	Image   *string               `json:"image"`
	// Images is a BTreeMap, written in key order as a Go map is.
	Images map[string]string `json:"images"`
}

// ToolbarFlowDirection is ToolbarFlowDirection (catalog/toolbar_image.rs:51-56), lowercase.
type ToolbarFlowDirection string

const (
	ToolbarFlowHorizontal ToolbarFlowDirection = "horizontal"
	ToolbarFlowVertical   ToolbarFlowDirection = "vertical"
)

// UnmarshalText accepts only the serde variant names.
func (d *ToolbarFlowDirection) UnmarshalText(data []byte) error {
	return typesEnum(data, (*string)(d), "horizontal", "vertical")
}

// SkinToolbarButtonFlow lays the buttons out in a row or column (catalog/toolbar_image.rs:58-65), camelCase.
type SkinToolbarButtonFlow struct {
	XDip      float64              `json:"xDip"`
	YDip      float64              `json:"yDip"`
	Direction ToolbarFlowDirection `json:"direction"`
	GapDip    float64              `json:"gapDip"`
}

// SkinToolbarImage is the image toolbar's layout and resources (catalog/toolbar_image.rs:67-76), camelCase.
type SkinToolbarImage struct {
	Image          string                 `json:"image"`
	ImageWidthDip  float64                `json:"imageWidthDip"`
	ImageHeightDip float64                `json:"imageHeightDip"`
	ButtonDefaults SkinToolbarButtonLook  `json:"buttonDefaults"`
	ButtonFlow     *SkinToolbarButtonFlow `json:"buttonFlow"`
	// Buttons is a BTreeMap, written in key order as a Go map is.
	Buttons map[string]SkinToolbarImageButton `json:"buttons"`
}
