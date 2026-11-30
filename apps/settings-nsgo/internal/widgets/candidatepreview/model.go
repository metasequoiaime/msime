// Package candidatepreview draws msime's candidate window as the settings pages preview it, and holds what those pages share about themes and skins: the global theme catalog (theme_catalog), the colours a theme resolves to (resolve_theme), the installed skin packages (skin.catalog, skin_resource) and the custom theme's skin slots.
//
// The colours always come from Rust's resolve_theme, so a preview is the theme the input method draws; the page only lays them out with core.View and core.Text, and a canvas skin's nine-slice panel with core.Canvas.
package candidatepreview

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"msime/settings-nsgo/internal/rust"
)

// Palette is one candidate palette as resolve_theme answers it. Each colour is #RRGGBB or #RRGGBBAA; nil is the host's own colour, never transparent.
type Palette struct {
	Surface         *string `json:"surface"`
	Border          *string `json:"border"`
	Text            *string `json:"text"`
	Number          *string `json:"number"`
	Secondary       *string `json:"secondary"`
	Accent          *string `json:"accent"`
	Selected        *string `json:"selected"`
	SelectedText    *string `json:"selected_text"`
	SelectedNumber  *string `json:"selected_number"`
	Hover           *string `json:"hover"`
	ShowSelectedBar *bool   `json:"show_selected_bar"`
}

// ThemePreview is a catalog entry's swatch colours.
type ThemePreview struct {
	Background string `json:"background"`
	Panel      string `json:"panel"`
	Accent     string `json:"accent"`
	Text       string `json:"text"`
}

// ThemeEntry is one global theme of theme_catalog.
type ThemeEntry struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	// Platforms are the hosts that offer the theme; nil is every host.
	Platforms []string `json:"platforms"`
	// Appearance is "light" or "dark" for a theme of one fixed appearance, "" for one that follows the mode.
	Appearance string        `json:"appearance"`
	Preview    *ThemePreview `json:"preview"`
	Candidate  *Palette      `json:"candidate"`
}

// UnmarshalJSON reads a null appearance as "".
func (e *ThemeEntry) UnmarshalJSON(b []byte) error {
	type plain ThemeEntry
	var raw struct {
		plain
		Appearance *string `json:"appearance"`
	}
	if err := json.Unmarshal(b, &raw); err != nil {
		return err
	}
	*e = ThemeEntry(raw.plain)
	if raw.Appearance != nil {
		e.Appearance = *raw.Appearance
	}
	return nil
}

// Themes is theme_catalog's answer: the global themes in picker order and the default id.
type Themes struct {
	Themes  []ThemeEntry `json:"themes"`
	Default string       `json:"default"`
}

// Theme ids the pages treat specially.
const (
	ThemeSystem = "system"
	ThemeNative = "native"
	ThemeCustom = "custom"
)

// Offered returns the themes platform offers, in picker order: a theme limited to some hosts is listed only on them, as offeredThemeCatalog does.
func (t Themes) Offered(platform string) []ThemeEntry {
	var out []ThemeEntry
	for _, e := range t.Themes {
		if e.Platforms == nil || slices.Contains(e.Platforms, platform) {
			out = append(out, e)
		}
	}
	return out
}

// Entry returns the theme id names, the system theme for an unknown id (themeEntry).
func (t Themes) Entry(id string) ThemeEntry {
	for _, e := range t.Themes {
		if e.ID == id {
			return e
		}
	}
	for _, e := range t.Themes {
		if e.ID == ThemeSystem {
			return e
		}
	}
	return ThemeEntry{ID: ThemeSystem}
}

// Appearance is the fixed appearance of theme id, "" when it follows the mode.
func (t Themes) Appearance(id string) string { return t.Entry(id).Appearance }

// DrawsIn reports whether a skin over base is drawn in the dark or light mode (ThemePackage::draws_in): a base of one fixed appearance only in that one, the system base in both.
func (t Themes) DrawsIn(base string, dark bool) bool {
	switch t.Appearance(base) {
	case "":
		return true
	case "dark":
		return dark
	default:
		return !dark
	}
}

// LoadThemes calls theme_catalog. It blocks: call it off the graph goroutine.
func LoadThemes(ctx context.Context, c *rust.Client) (Themes, error) {
	var t Themes
	if err := c.Call(ctx, "theme_catalog", nil, &t); err != nil {
		return Themes{}, err
	}
	if len(t.Themes) == 0 {
		return Themes{}, errors.New("candidatepreview: theme_catalog listed no theme")
	}
	return t, nil
}

// ResolveRequest is resolve_theme's request. CustomTheme is the preferences' custom_theme as it is, nil when absent.
type ResolveRequest struct {
	GlobalTheme    string         `json:"global_theme"`
	CustomTheme    map[string]any `json:"custom_theme,omitempty"`
	Dark           bool           `json:"dark"`
	Layout         string         `json:"layout"`
	SkinsDirectory string         `json:"skins_directory,omitempty"`
}

// Resolved is resolve_theme's answer.
type Resolved struct {
	ID         string   `json:"id"`
	Source     string   `json:"source"`
	Appearance *string  `json:"appearance"`
	Candidate  *Palette `json:"candidate"`
	// CandidateSkin is the package whose colours and art are drawn, nil when none is.
	CandidateSkin *string `json:"candidate_skin"`
}

// Skin is the drawn package's id, "" for none.
func (r Resolved) Skin() string {
	if r.CandidateSkin == nil {
		return ""
	}
	return *r.CandidateSkin
}

// Resolve calls resolve_theme. It reads the skin package, so call it when the theme, the mode or the skins change, off the graph goroutine.
func Resolve(ctx context.Context, c *rust.Client, req ResolveRequest) (Resolved, error) {
	if req.Layout != "horizontal" {
		req.Layout = "vertical"
	}
	var r Resolved
	err := c.Call(ctx, "resolve_theme", req, &r)
	return r, err
}

// Background is a package's background image.
type Background struct {
	Image   string  `json:"image"`
	Fit     string  `json:"fit"`
	Opacity float64 `json:"opacity"`
}

// BorderImage is a canvas package's nine-slice panel.
type BorderImage struct {
	Source      string    `json:"source"`
	LightSource *string   `json:"lightSource"`
	SliceDip    []float64 `json:"sliceDip"`
	StretchDip  []float64 `json:"stretchDip"`
	WidthDip    []float64 `json:"widthDip"`
	Fill        *bool     `json:"fill"`
}

// Insets are four sides in DIP.
type Insets struct {
	Top    float64 `json:"top"`
	Right  float64 `json:"right"`
	Bottom float64 `json:"bottom"`
	Left   float64 `json:"left"`
}

// FreeDecoration is a canvas package's free-standing ornament.
type FreeDecoration struct {
	Image      string   `json:"image"`
	Anchor     string   `json:"anchor"`
	OffsetXDip *float64 `json:"offsetXDip"`
	OffsetYDip *float64 `json:"offsetYDip"`
	WidthDip   float64  `json:"widthDip"`
	HeightDip  float64  `json:"heightDip"`
	ZIndex     *float64 `json:"zIndex"`
}

// ToolbarColors are one mode of a package's toolbar colours; nil keeps the host's.
type ToolbarColors struct {
	Background *string `json:"background"`
	Border     *string `json:"border"`
	Handle     *string `json:"handle"`
	Divider    *string `json:"divider"`
	Icon       *string `json:"icon"`
	Hover      *string `json:"hover"`
}

// Toolbar is a package's floating toolbar look.
type Toolbar struct {
	CornerRadiusDip *float64      `json:"cornerRadiusDip"`
	Light           ToolbarColors `json:"light"`
	Dark            ToolbarColors `json:"dark"`
}

// License is a package's licence.
type License struct {
	Code   *string `json:"code"`
	Assets *string `json:"assets"`
	Source *string `json:"source"`
}

// Package is one installed skin as skin_catalog lists it, the members the settings pages draw.
type Package struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Version     string   `json:"version"`
	Base        string   `json:"base"`
	Author      *string  `json:"author"`
	Description *string  `json:"description"`
	Layouts     []string `json:"layouts"`
	Themes      []string `json:"themes"`
	Canvas      bool     `json:"canvas"`
	Notices     []string `json:"notices"`

	MinWidthDip        float64  `json:"minWidthDip"`
	CornerRadiusDip    *float64 `json:"cornerRadiusDip"`
	DecorationTopDip   float64  `json:"decorationTopDip"`
	DecorationWidthDip float64  `json:"decorationWidthDip"`
	// DecorationImage is the band's image, nil unless the package is decorated.
	DecorationImage  *string          `json:"decorationImage"`
	DecorationAlign  string           `json:"decorationAlign"`
	DecorationFrames int              `json:"decorationFrames"`
	Background       *Background      `json:"background"`
	BorderImage      *BorderImage     `json:"borderImage"`
	ContentInsetsDip *Insets          `json:"contentInsetsDip"`
	OuterInsetsDip   *Insets          `json:"outerInsetsDip"`
	LineGapDip       *float64         `json:"lineGapDip"`
	Decorations      []FreeDecoration `json:"decorations"`
	Toolbar          *Toolbar         `json:"toolbar"`
	// ToolbarImage is an image toolbar, drawn from its own layout; the page only needs to know one is there.
	ToolbarImage      json.RawMessage `json:"toolbarImage"`
	ToolbarStylesheet *string         `json:"toolbarStylesheet"`
	Preview           *string         `json:"preview"`
	License           *License        `json:"license"`
}

// Issue is a folder the scan could not load.
type Issue struct {
	Folder string `json:"folder"`
	Reason string `json:"reason"`
}

// Catalog is skin.catalog's answer: the skin root and what it holds.
type Catalog struct {
	Directory string    `json:"directory"`
	Packages  []Package `json:"packages"`
	Issues    []Issue   `json:"issues"`
}

// Find returns the package id names.
func (c Catalog) Find(id string) (Package, bool) {
	for _, p := range c.Packages {
		if p.ID == id {
			return p, true
		}
	}
	return Package{}, false
}

// LoadCatalog calls skin.catalog for the preferences directory. It reads the disk: call it off the graph goroutine.
func LoadCatalog(ctx context.Context, c *rust.Client, preferencesDirectory string) (Catalog, error) {
	var cat Catalog
	if err := c.Call(ctx, "skin.catalog", map[string]string{"preferences_directory": preferencesDirectory}, &cat); err != nil {
		return Catalog{}, err
	}
	if cat.Directory == "" {
		return Catalog{}, errors.New("candidatepreview: skin.catalog named no directory")
	}
	return cat, nil
}

// maxResourceBytes bounds one decoded skin resource, the 8 MiB the decoders accept.
const maxResourceBytes = 8 << 20

// ReadResource reads one package image through skin_resource, which revalidates the manifest and the path on every call. It reads the disk: call it off the graph goroutine.
func ReadResource(ctx context.Context, c *rust.Client, directory, id, relative string) ([]byte, error) {
	var out struct {
		ContentType string `json:"contentType"`
		BytesBase64 string `json:"bytesBase64"`
	}
	req := map[string]string{"directory": directory, "id": id, "relative": relative, "kind": "image", "encoding": "base64"}
	if err := c.Call(ctx, "skin_resource", req, &out); err != nil {
		return nil, err
	}
	if !strings.HasPrefix(out.ContentType, "image/") {
		return nil, fmt.Errorf("candidatepreview: %s/%s is %q, not an image", id, relative, out.ContentType)
	}
	if base64.StdEncoding.DecodedLen(len(out.BytesBase64)) > maxResourceBytes+3 {
		return nil, fmt.Errorf("candidatepreview: %s/%s is too large", id, relative)
	}
	return base64.StdEncoding.DecodeString(out.BytesBase64)
}

// Supports reports whether the package declares the layout (horizontal or vertical) and the mode (light or dark).
func (p Package) Supports(layout, mode string) bool {
	return slices.Contains(p.Layouts, layout) && slices.Contains(p.Themes, mode)
}

// DecorationPath is the image of the decoration band, "" when the package is not decorated.
func (p Package) DecorationPath() string {
	if p.DecorationTopDip <= 0 || p.DecorationTopDip > 500 || p.DecorationWidthDip <= 0 || p.DecorationWidthDip > 1000 {
		return ""
	}
	if p.DecorationImage != nil {
		return *p.DecorationImage
	}
	return ""
}
