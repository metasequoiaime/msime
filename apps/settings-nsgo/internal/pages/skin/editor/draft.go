package editor

import (
	"encoding/json"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"msime/settings-nsgo/internal/widgets/candidatepreview"
)

// The draft is everything the 制作皮肤 editor edits and the rules that turn it into skin.toml and images (skin/candidate-skin-draft.ts). It only checks early what the page can say; whether the skin is valid is decided by the shared installer the host runs on save (client-services' skin::candidate_editor).

// Modes, layouts and the presets a draft chooses among.
const (
	ModeLight = "light"
	ModeDark  = "dark"

	LayoutHorizontal = "horizontal"
	LayoutVertical   = "vertical"
)

var (
	allModes   = []string{ModeLight, ModeDark}
	allLayouts = []string{LayoutHorizontal, LayoutVertical}
	// animationPresets and decorationMotions are the choices in their selects' order.
	animationPresets  = []string{"none", "fade", "fade_scale", "slide_up", "spring", "glow"}
	decorationMotions = []string{"none", "float", "sway", "breathe", "bounce"}
	backgroundFits    = []string{"cover", "contain", "stretch"}
	decorationAligns  = []string{"left", "center", "right"}
)

// WindowsLook is one of msime-windows' built-in looks a manifest's base may name (catalog::WINDOWS_LOOK_IDS); fluent is Windows' own colours, the same as system.
type WindowsLook struct{ ID, Title string }

// windowsLooks are the looks in the editor's order, with their names on the settings page.
var windowsLooks = []WindowsLook{
	{"fluent", "Fluent"}, {"wechat", "微信"}, {"wechat_scroll", "微信（滚动）"}, {"graphite", "石墨"},
	{"willow_green", "柳绿"}, {"autumn_osmanthus", "秋桂"}, {"microsoft", "微软"},
}

func isWindowsLook(id string) bool {
	return slices.ContainsFunc(windowsLooks, func(l WindowsLook) bool { return l.ID == id })
}

// colorKeys are the eight main colours of [candidate.<mode>] every host draws, in the editor's order.
var colorKeys = []string{"surface", "text", "number", "translation", "accent", "selected", "hover", "border"}

// Palette is one mode's colours, each #RRGGBB or #RRGGBBAA in upper case.
type Palette struct {
	Colors          map[string]string `json:"colors"`
	ShowSelectedBar bool              `json:"showSelectedBar"`
}

func (p Palette) clone() Palette {
	out := Palette{Colors: map[string]string{}, ShowSelectedBar: p.ShowSelectedBar}
	for k, v := range p.Colors {
		out.Colors[k] = v
	}
	return out
}

// Image is one picked image, its bytes kept as base64 so a draft serializes as it is.
type Image struct {
	// FileName is the picked file's name, shown only.
	FileName    string `json:"fileName"`
	ContentType string `json:"contentType"`
	Data        string `json:"data"`
	ByteLength  int    `json:"byteLength"`
	Width       int    `json:"width"`
	Height      int    `json:"height"`
	Animated    bool   `json:"animated"`
}

// Background is the image drawn over the window's surface and under the candidates.
type Background struct {
	Image   Image   `json:"image"`
	Fit     string  `json:"fit"`
	Opacity float64 `json:"opacity"`
}

// DecorationCandidate is a decoration's candidate overlay as the catalog reports it (SkinDecorationCandidate); the editor keeps it as copied.
type DecorationCandidate struct {
	Index          int     `json:"index"`
	FontSizeDip    float64 `json:"fontSizeDip"`
	MinFontSizeDip float64 `json:"minFontSizeDip"`
	MaxWidthDip    float64 `json:"maxWidthDip"`
	Color          string  `json:"color"`
	ResolvedColor  string  `json:"resolvedColor,omitempty"`
	AlignH         string  `json:"alignH"`
	AlignV         string  `json:"alignV"`
	OffsetXDip     float64 `json:"offsetXDip"`
	OffsetYDip     float64 `json:"offsetYDip"`
	StripBadge     bool    `json:"stripBadge"`
}

// Decoration is the small image above the window, its bottom on the window's top edge.
type Decoration struct {
	Image          Image                `json:"image"`
	TopInset       float64              `json:"topInset"`
	Width          float64              `json:"width"`
	Align          string               `json:"align"`
	Motion         string               `json:"motion"`
	MotionPeriodMs float64              `json:"motionPeriodMs"`
	Candidate      *DecorationCandidate `json:"candidate,omitempty"`
}

// Animation is the window's motion; enabled writes schema 2's [animation] with all three presets spelled out (macOS plays only declared presets).
type Animation struct {
	Enabled    bool    `json:"enabled"`
	Enter      string  `json:"enter"`
	Exit       string  `json:"exit"`
	Selection  string  `json:"selection"`
	DurationMs float64 `json:"durationMs"`
	StaggerMs  float64 `json:"staggerMs"`
}

// License is a manifest's [license].
type License struct {
	Code   string `json:"code,omitempty"`
	Assets string `json:"assets,omitempty"`
	Source string `json:"source,omitempty"`
}

// Carried is what a copied skin brings that the editor does not change, written back on save: version, author, licence, toolbar colours and the finer candidate colours by manifest key.
type Carried struct {
	Version string                    `json:"version"`
	Author  string                    `json:"author,omitempty"`
	License *License                  `json:"license,omitempty"`
	Toolbar *candidatepreview.Toolbar `json:"toolbar,omitempty"`
	// Details are [candidate.<mode>]'s colours without a control, by key: a colour string, a 0-1 number, or the menu table under "menu".
	Details map[string]map[string]any `json:"details"`
}

// Draft is the editor's state, serializable so any source can hand one in: blank, a built-in theme, a Windows look or an installed skin.
type Draft struct {
	ID string `json:"id"`
	// IDEdited stops renaming from deriving the id again.
	IDEdited    bool               `json:"idEdited"`
	Name        string             `json:"name"`
	Description string             `json:"description"`
	Base        string             `json:"base"`
	Layouts     []string           `json:"layouts"`
	Modes       []string           `json:"modes"`
	Palettes    map[string]Palette `json:"palettes"`
	// CornerRadius nil leaves corner_radius_dip out, and the host uses its own.
	CornerRadius *float64    `json:"cornerRadius"`
	MinWidth     float64     `json:"minWidth"`
	Background   *Background `json:"background"`
	Decoration   *Decoration `json:"decoration"`
	Animation    Animation   `json:"animation"`
	Carried      Carried     `json:"carried"`
}

// Limits of catalog::load and candidate_community.
const (
	idBytes          = 64
	nameBytes        = 80
	descriptionBytes = 500
	imageBytes       = 1 << 20
	packageBytes     = 2 << 20
	previewBytes     = 256 * 1024
	imageSide        = 2048
)

// lively is SkinAnimation::lively(), where turning motion on starts.
var lively = Animation{Enabled: true, Enter: "fade_scale", Exit: "fade", Selection: "spring", DurationMs: 180, StaggerMs: 14}

// blankPalettes are the blank skin's colours: a neutral light and dark over the system base, the surface, text and hover of the settings preview's system defaults, number and translation dark enough to read 4.5:1 on the selected background.
var blankPalettes = map[string]Palette{
	ModeLight: {Colors: map[string]string{"surface": "#FFFFFF", "text": "#1A1A1A", "number": "#1A1A1AB3", "translation": "#50555C",
		"accent": "#005FB8", "selected": "#005FB824", "hover": "#1A1A1A0F", "border": "#0000001F"}, ShowSelectedBar: true},
	ModeDark: {Colors: map[string]string{"surface": "#202020", "text": "#E9E8E8", "number": "#E9E8E8B3", "translation": "#B8B8B8",
		"accent": "#60CDFF", "selected": "#60CDFF2E", "hover": "#FFFFFF14", "border": "#FFFFFF1F"}, ShowSelectedBar: true},
}

func emptyCarried() Carried {
	return Carried{Version: "1.0", Details: map[string]map[string]any{ModeLight: {}, ModeDark: {}}}
}

// Blank is the blank skin's draft.
func Blank() Draft {
	radius := 8.0
	anim := lively
	anim.Enabled = false
	return Draft{Base: candidatepreview.ThemeSystem, Layouts: []string{LayoutHorizontal, LayoutVertical}, Modes: []string{ModeLight, ModeDark},
		Palettes:     map[string]Palette{ModeLight: blankPalettes[ModeLight].clone(), ModeDark: blankPalettes[ModeDark].clone()},
		CornerRadius: &radius, Animation: anim, Carried: emptyCarried()}
}

// Clone copies d deeply enough that editing the copy leaves d alone.
func (d Draft) Clone() Draft {
	raw, _ := json.Marshal(d)
	var out Draft
	_ = json.Unmarshal(raw, &out)
	if out.Palettes == nil {
		out.Palettes = map[string]Palette{}
	}
	if out.Carried.Details == nil {
		out.Carried.Details = map[string]map[string]any{ModeLight: {}, ModeDark: {}}
	}
	return out
}

// Bases are what a manifest's base can be: system, the built-in themes and the Windows looks.
type Bases struct {
	themes candidatepreview.Themes
}

// Builtin are the built-in themes that can be a base (GlobalTheme::is_base): every theme but native and custom.
func (b Bases) Builtin() []candidatepreview.ThemeEntry {
	var out []candidatepreview.ThemeEntry
	for _, e := range b.themes.Themes {
		if e.ID != candidatepreview.ThemeNative && e.ID != candidatepreview.ThemeCustom {
			out = append(out, e)
		}
	}
	return out
}

// Valid reports whether id can be a base.
func (b Bases) Valid(id string) bool {
	if isWindowsLook(id) {
		return true
	}
	return slices.ContainsFunc(b.Builtin(), func(e candidatepreview.ThemeEntry) bool { return e.ID == id })
}

// Title is a base's name on the settings page.
func (b Bases) Title(id string) string {
	for _, l := range windowsLooks {
		if l.ID == id {
			return l.Title
		}
	}
	return b.themes.Entry(id).Title
}

// Drawn is the global theme a base draws on: Windows looks on system, as the catalog reports them.
func Drawn(base string) string {
	if isWindowsLook(base) {
		return candidatepreview.ThemeSystem
	}
	return base
}

// Fixed is the one mode a base of fixed appearance draws in, "" for system and the Windows looks.
func (b Bases) Fixed(base string) string { return b.themes.Appearance(Drawn(base)) }

// FromTheme starts from built-in theme id: its candidate palette becomes its mode's palette, the other mode keeps the blank one, and the skin is used only in the theme's mode.
func (b Bases) FromTheme(id string) Draft {
	d := Blank()
	entry := b.themes.Entry(id)
	d.Base = id
	mode := entry.Appearance
	if mode == "" {
		return d
	}
	d.Modes = []string{mode}
	if p := entry.Candidate; p != nil {
		fb := blankPalettes[mode]
		pick := func(v *string, key string) string { return colorOr(deref(v), fb.Colors[key]) }
		secondary := p.Secondary
		if secondary == nil {
			secondary = p.Number
		}
		bar := fb.ShowSelectedBar
		if p.ShowSelectedBar != nil {
			bar = *p.ShowSelectedBar
		}
		d.Palettes[mode] = Palette{Colors: map[string]string{
			"surface": pick(p.Surface, "surface"), "text": pick(p.Text, "text"), "number": pick(p.Number, "number"),
			"translation": pick(secondary, "translation"), "accent": pick(p.Accent, "accent"), "selected": pick(p.Selected, "selected"),
			"hover": pick(p.Hover, "hover"), "border": pick(p.Border, "border"),
		}, ShowSelectedBar: bar}
	}
	return d
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// lookTemplateManifest is the manifest the host completes a Windows look's colours from: only the base, no images, read by the installer's rules (check).
func lookTemplateManifest(look string) string {
	return strings.Join([]string{
		"schema_version = 1", `id = "template"`, `name = "template"`, `version = "1"`, "base = " + tomlString(look), "",
		"[supports]", `layouts = ["horizontal", "vertical"]`, `themes = ["light", "dark"]`, "",
		"[candidate_window]", "min_width_dip = 0", "",
	}, "\n")
}

var (
	overlayColor    = regexp.MustCompile(`^[A-Za-z0-9#(),.% /-]*$`)
	safeDetailColor = regexp.MustCompile(`^[#(),.%\- /0-9A-Za-z]{1,80}$`)
	detailKey       = regexp.MustCompile(`^[a-z_]{1,40}$`)
)

func isMainKey(k string) bool {
	return slices.Contains(colorKeys, k) || k == "showSelectedBar" || k == "show_selected_bar"
}

// detailsOf keeps the finer colours of a scanned palette the editor has no control for (detailsOf).
func detailsOf(palette map[string]json.RawMessage) map[string]any {
	out := map[string]any{}
	for k, raw := range palette {
		if isMainKey(k) || !detailKey.MatchString(k) {
			continue
		}
		var s string
		var n float64
		var menu map[string]json.RawMessage
		switch {
		case json.Unmarshal(raw, &s) == nil:
			if safeDetailColor.MatchString(s) {
				out[k] = s
			}
		case json.Unmarshal(raw, &n) == nil:
			if n >= 0 && n <= 1 {
				out[k] = n
			}
		case k == "menu" && json.Unmarshal(raw, &menu) == nil && menu != nil:
			m := map[string]any{}
			for _, slot := range []string{"background", "border", "text", "hover"} {
				var v string
				if json.Unmarshal(menu[slot], &v) == nil && safeDetailColor.MatchString(v) {
					m[slot] = v
				}
			}
			if len(m) > 0 {
				out["menu"] = m
			}
		}
	}
	return out
}

// Scanned is one package as skin_package and candidate_skin_editor check answer it, the members a draft is made from.
type Scanned struct {
	SchemaVersion          int                                   `json:"schemaVersion"`
	ID                     string                                `json:"id"`
	Name                   string                                `json:"name"`
	Version                string                                `json:"version"`
	Base                   string                                `json:"base"`
	Author                 *string                               `json:"author"`
	Description            *string                               `json:"description"`
	Layouts                []string                              `json:"layouts"`
	Themes                 []string                              `json:"themes"`
	Canvas                 bool                                  `json:"canvas"`
	MinWidthDip            float64                               `json:"minWidthDip"`
	CornerRadiusDip        *float64                              `json:"cornerRadiusDip"`
	DecorationTopDip       float64                               `json:"decorationTopDip"`
	DecorationWidthDip     float64                               `json:"decorationWidthDip"`
	DecorationImage        *string                               `json:"decorationImage"`
	DecorationAlign        string                                `json:"decorationAlign"`
	DecorationMotion       string                                `json:"decorationMotion"`
	DecorationMotionPeriod float64                               `json:"decorationMotionPeriodMs"`
	DecorationCandidate    *DecorationCandidate                  `json:"decorationCandidate"`
	Background             *candidatepreview.Background          `json:"background"`
	Toolbar                *candidatepreview.Toolbar             `json:"toolbar"`
	Preview                *string                               `json:"preview"`
	License                *candidatepreview.License             `json:"license"`
	Candidate              map[string]map[string]json.RawMessage `json:"candidate"`
	Animation              *struct {
		Enter      string  `json:"enter"`
		Exit       string  `json:"exit"`
		Selection  string  `json:"selection"`
		DurationMs float64 `json:"durationMs"`
		StaggerMs  float64 `json:"staggerMs"`
	} `json:"animation"`
}

// declared reads one palette colour of the scan, "" when it is absent or not a string.
func (s Scanned) declared(mode, key string) string {
	var v string
	if raw, ok := s.Candidate[mode][key]; ok {
		_ = json.Unmarshal(raw, &v)
	}
	return v
}

// decorationPath is the decoration's image: a decorated package without its own decoration image uses the preview, as older packages did.
func (s Scanned) decorationPath() string {
	if s.DecorationTopDip <= 0 || s.DecorationWidthDip <= 0 {
		return ""
	}
	if s.DecorationImage == nil {
		return deref(s.Preview)
	}
	return *s.DecorationImage
}

// FromSkin starts from a scanned skin: an installed one being copied, or the template the host completed for a Windows look (draftFromSkin). Colours the package leaves out come from its base's theme, then the blank palette; the finer colours, toolbar and licence are carried. base, when not "", replaces the scan's base (the scan reports Windows looks as system).
func (b Bases) FromSkin(s Scanned, decoration, background *Image, base string) Draft {
	d := Blank()
	if base == "" {
		base = s.Base
	}
	d.Base = base
	d.Name = s.Name
	d.Description = deref(s.Description)
	d.Layouts = nil
	for _, l := range allLayouts {
		if slices.Contains(s.Layouts, l) {
			d.Layouts = append(d.Layouts, l)
		}
	}
	if fixed := b.Fixed(base); fixed != "" {
		d.Modes = []string{fixed}
	} else {
		d.Modes = nil
		for _, m := range allModes {
			if slices.Contains(s.Themes, m) {
				d.Modes = append(d.Modes, m)
			}
		}
	}
	entry := b.themes.Entry(Drawn(base))
	for _, mode := range allModes {
		fb := blankPalettes[mode]
		var under *candidatepreview.Palette
		if entry.Appearance == mode {
			under = entry.Candidate
		}
		underOf := func(key string) string {
			if under == nil {
				return ""
			}
			switch key {
			case "surface":
				return deref(under.Surface)
			case "text":
				return deref(under.Text)
			case "number":
				return deref(under.Number)
			case "accent":
				return deref(under.Accent)
			case "selected":
				return deref(under.Selected)
			case "hover":
				return deref(under.Hover)
			case "border":
				return deref(under.Border)
			case "translation":
				return deref(under.Secondary)
			}
			return ""
		}
		pick := func(key string) string {
			if v := colorOr(s.declared(mode, key), ""); v != "" {
				return v
			}
			return colorOr(underOf(key), fb.Colors[key])
		}
		number := pick("number")
		translation := colorOr(s.declared(mode, "translation"), "")
		if translation == "" {
			translation = colorOr(underOf("translation"), number)
		}
		bar := fb.ShowSelectedBar
		var declaredBar *bool
		if raw, ok := s.Candidate[mode]["showSelectedBar"]; ok {
			var v bool
			if json.Unmarshal(raw, &v) == nil {
				declaredBar = &v
			}
		}
		switch {
		case declaredBar != nil:
			bar = *declaredBar
		case under != nil && under.ShowSelectedBar != nil:
			bar = *under.ShowSelectedBar
		}
		d.Palettes[mode] = Palette{Colors: map[string]string{"surface": pick("surface"), "text": pick("text"), "number": number,
			"translation": translation, "accent": pick("accent"), "selected": pick("selected"), "hover": pick("hover"), "border": pick("border")},
			ShowSelectedBar: bar}
		d.Carried.Details[mode] = detailsOf(s.Candidate[mode])
	}
	if s.CornerRadiusDip != nil {
		r := clamp(*s.CornerRadiusDip, 0, 32)
		d.CornerRadius = &r
	} else {
		d.CornerRadius = nil
	}
	d.MinWidth = finite(s.MinWidthDip, 0, 0, 1000)
	if s.Background != nil && background != nil {
		fit := s.Background.Fit
		if !slices.Contains(backgroundFits, fit) {
			fit = "cover"
		}
		d.Background = &Background{Image: *background, Fit: fit, Opacity: finite(s.Background.Opacity, 1, 0, 1)}
	}
	if decoration != nil && s.DecorationTopDip > 0 && s.DecorationWidthDip > 0 {
		align := s.DecorationAlign
		if !slices.Contains(decorationAligns, align) {
			align = "right"
		}
		motion := s.DecorationMotion
		if !slices.Contains(decorationMotions, motion) {
			motion = "none"
		}
		period := s.DecorationMotionPeriod
		if period == 0 {
			period = 3000
		}
		d.Decoration = &Decoration{Image: *decoration, TopInset: finite(s.DecorationTopDip, 24, 1, 500), Width: finite(s.DecorationWidthDip, 96, 1, 1000),
			Align: align, Motion: motion, MotionPeriodMs: finite(period, 3000, 1200, 8000), Candidate: normalizedCandidate(s.DecorationCandidate)}
	}
	if s.SchemaVersion == 2 && s.Animation != nil {
		d.Animation = Animation{Enabled: true, Enter: preset(s.Animation.Enter, lively.Enter), Exit: preset(s.Animation.Exit, lively.Exit),
			Selection: preset(s.Animation.Selection, lively.Selection), DurationMs: finite(s.Animation.DurationMs, 180, 40, 600),
			StaggerMs: finite(s.Animation.StaggerMs, 14, 0, 80)}
	}
	d.Carried.Version = s.Version
	if d.Carried.Version == "" {
		d.Carried.Version = "1.0"
	}
	d.Carried.Author = deref(s.Author)
	if s.License != nil {
		d.Carried.License = &License{Code: deref(s.License.Code), Assets: deref(s.License.Assets), Source: deref(s.License.Source)}
	}
	d.Carried.Toolbar = s.Toolbar
	return d
}

// normalizedCandidate keeps a decoration's overlay only when every member lies within the manifest's bounds (decorationCandidate).
func normalizedCandidate(c *DecorationCandidate) *DecorationCandidate {
	if c == nil {
		return nil
	}
	in := func(v, lo, hi float64) bool { return !math.IsNaN(v) && v >= lo && v <= hi }
	if c.Index < 0 || c.Index > 100 || !in(c.FontSizeDip, 0, 200) || c.FontSizeDip == 0 || !in(c.MinFontSizeDip, 0, 200) || c.MinFontSizeDip == 0 ||
		!in(c.MaxWidthDip, 0, 2000) || !in(c.OffsetXDip, -2000, 2000) || !in(c.OffsetYDip, -2000, 2000) ||
		!slices.Contains(decorationAligns, c.AlignH) || !slices.Contains([]string{"top", "center", "bottom"}, c.AlignV) ||
		len(c.Color) > 80 || !overlayColor.MatchString(c.Color) {
		return nil
	}
	out := *c
	return &out
}

func preset(v, fallback string) string {
	if slices.Contains(animationPresets, v) {
		return v
	}
	return fallback
}

func finite(v, fallback, lo, hi float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return fallback
	}
	return clamp(v, lo, hi)
}

func clamp(v, lo, hi float64) float64 { return math.Min(hi, math.Max(lo, v)) }

// colorOr is s as #RRGGBB or #RRGGBBAA in upper case (normalizedColor), fallback for anything unreadable.
func colorOr(s, fallback string) string {
	if c, ok := normalizedColor(s); ok {
		return c
	}
	return fallback
}

var (
	rgbChannel = regexp.MustCompile(`^\+?\d+$`)
	alphaValue = regexp.MustCompile(`^[+-]?(\d+(\.\d*)?|\.\d+)(e[+-]?\d+)?$`)
)

// normalizedColor reads #RGB, #RGBA, #RRGGBB, #RRGGBBAA, rgb(), rgba() and transparent, writing upper-case hex.
func normalizedColor(value string) (string, bool) {
	t := strings.TrimSpace(value)
	if strings.EqualFold(t, "transparent") {
		return "#00000000", true
	}
	if hex, ok := strings.CutPrefix(t, "#"); ok {
		for _, r := range hex {
			if !strings.ContainsRune("0123456789abcdefABCDEF", r) {
				return "", false
			}
		}
		switch len(hex) {
		case 3, 4:
			var b strings.Builder
			for _, r := range hex {
				b.WriteRune(r)
				b.WriteRune(r)
			}
			return "#" + strings.ToUpper(b.String()), true
		case 6, 8:
			return "#" + strings.ToUpper(hex), true
		}
		return "", false
	}
	lower := strings.ToLower(t)
	alpha := strings.HasPrefix(lower, "rgba(")
	if (!alpha && !strings.HasPrefix(lower, "rgb(")) || !strings.HasSuffix(lower, ")") {
		return "", false
	}
	inner := lower[4 : len(lower)-1]
	if alpha {
		inner = lower[5 : len(lower)-1]
	}
	parts := strings.Split(inner, ",")
	want := 3
	if alpha {
		want = 4
	}
	if len(parts) != want {
		return "", false
	}
	out := "#"
	for _, p := range parts[:3] {
		p = strings.TrimSpace(p)
		if !rgbChannel.MatchString(p) {
			return "", false
		}
		n, err := strconv.Atoi(strings.TrimPrefix(p, "+"))
		if err != nil || n > 255 {
			return "", false
		}
		out += strings.ToUpper(hex2(n))
	}
	if !alpha {
		return out, true
	}
	a := strings.TrimSpace(parts[3])
	if !alphaValue.MatchString(a) {
		return "", false
	}
	f, err := strconv.ParseFloat(a, 64)
	if err != nil || f < 0 || f > 1 {
		return "", false
	}
	return out + strings.ToUpper(hex2(int(math.Round(f*255)))), true
}

func hex2(n int) string {
	s := strconv.FormatInt(int64(n), 16)
	if len(s) < 2 {
		s = "0" + s
	}
	return s
}

// reservedIDs are the ids an external skin cannot take: the global themes, msime-windows' looks, canvas and default (catalog::is_reserved).
var reservedIDs = func() []string {
	ids := []string{"system", "native", "shuishan", "light", "paper", "night", "ink", "custom"}
	for _, l := range windowsLooks {
		ids = append(ids, l.ID)
	}
	return append(ids, "canvas", "default")
}()

// fold folds a Latin-1 letter with a diacritic or a full-width ASCII character to its plain ASCII letter, as NFKD followed by dropping the combining marks does; anything else is returned as it is.
func fold(r rune) rune {
	if r >= 0xFF01 && r <= 0xFF5E {
		return r - 0xFEE0
	}
	// Latin-1's letters with a diacritic, by code point from U+00C0; '*' marks the characters NFKD leaves whole.
	const latin1 = "AAAAAA*CEEEEIIII*NOOOOO**UUUUY**aaaaaa*ceeeeiiii*nooooo**uuuuy*y"
	if r >= 0xC0 && r <= 0xFF {
		if c := rune(latin1[r-0xC0]); c != '*' {
			return c
		}
	}
	return r
}

// DeriveID makes an id from a name (deriveSkinId): its ASCII letters and digits in lower case joined by hyphens, my-skin when nothing is left, -skin after a reserved name, then -2, -3 and so on while taken holds it.
func DeriveID(name string, taken map[string]bool) string {
	var b strings.Builder
	dash := false
	for _, r := range name {
		r = fold(r)
		switch {
		case r >= 'A' && r <= 'Z':
			r += 'a' - 'A'
			fallthrough
		case (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9'):
			if dash && b.Len() > 0 {
				b.WriteByte('-')
			}
			dash = false
			b.WriteRune(r)
		default:
			dash = true
		}
	}
	stem := b.String()
	if len(stem) > 48 {
		stem = strings.TrimRight(stem[:48], "-")
	}
	switch {
	case stem == "":
		stem = "my-skin"
	case slices.Contains(reservedIDs, stem):
		stem += "-skin"
	}
	if !taken[stem] {
		return stem
	}
	for suffix := 2; ; suffix++ {
		id := stem + "-" + strconv.Itoa(suffix)
		if !taken[id] {
			return id
		}
	}
}

// IDCheck is what an id says: fine, wrong (Problem), or replacing an installed skin that is not this edit's own (Replaces names it).
type IDCheck struct {
	Problem  string
	Replaces string
}

var idPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]*$`)

// Problem codes of a draft, worded by the page.
const (
	ProblemIDEmpty        = "id_empty"
	ProblemIDLong         = "id_long"
	ProblemIDChars        = "id_chars"
	ProblemIDReserved     = "id_reserved"
	ProblemNameEmpty      = "name_empty"
	ProblemNameLong       = "name_long"
	ProblemDescription    = "description_long"
	ProblemLayouts        = "layouts"
	ProblemModes          = "modes"
	ProblemImageLarge     = "image_large"
	ProblemImageSide      = "image_side"
	ProblemImagesTooLarge = "images_total"
)

// CheckID applies catalog::is_external_id to id and says whether saving replaces another installed skin; own is the id this edit already saved, which saving again only updates.
func CheckID(id string, installed map[string]string, own string) IDCheck {
	switch {
	case id == "":
		return IDCheck{Problem: ProblemIDEmpty}
	case len(id) > idBytes:
		return IDCheck{Problem: ProblemIDLong}
	case !idPattern.MatchString(id):
		return IDCheck{Problem: ProblemIDChars}
	case slices.Contains(reservedIDs, id):
		return IDCheck{Problem: ProblemIDReserved}
	}
	if name, ok := installed[id]; ok && id != own {
		return IDCheck{Replaces: name}
	}
	return IDCheck{}
}

// Problem is one thing to fix before saving: the field it belongs to, its code and the image it is about, if any.
type Problem struct {
	Field string
	Code  string
	File  string
}

// Problems are what the page can say before saving (draftProblems); the installer checks again, and what only it can see (image decoding) it reports.
func Problems(d Draft, installed map[string]string, own string) []Problem {
	var out []Problem
	name := strings.TrimSpace(d.Name)
	switch {
	case name == "":
		out = append(out, Problem{Field: "name", Code: ProblemNameEmpty})
	case len(name) > nameBytes:
		out = append(out, Problem{Field: "name", Code: ProblemNameLong})
	}
	if c := CheckID(d.ID, installed, own); c.Problem != "" {
		out = append(out, Problem{Field: "id", Code: c.Problem})
	}
	if len(strings.TrimSpace(d.Description)) > descriptionBytes {
		out = append(out, Problem{Field: "description", Code: ProblemDescription})
	}
	if len(d.Layouts) == 0 {
		out = append(out, Problem{Field: "layouts", Code: ProblemLayouts})
	}
	if len(d.Modes) == 0 {
		out = append(out, Problem{Field: "modes", Code: ProblemModes})
	}
	total := 0
	for _, f := range d.Images() {
		if f.Image.ByteLength > imageBytes {
			out = append(out, Problem{Field: "images", Code: ProblemImageLarge, File: f.Image.FileName})
		}
		if f.Image.Width > imageSide || f.Image.Height > imageSide {
			out = append(out, Problem{Field: "images", Code: ProblemImageSide, File: f.Image.FileName})
		}
		total += f.Image.ByteLength
	}
	// The generated preview takes up to 256 KB more, so its room is kept.
	if total+previewBytes > packageBytes {
		out = append(out, Problem{Field: "images", Code: ProblemImagesTooLarge})
	}
	return out
}

// File is one image of the package and its package path.
type File struct {
	Path  string
	Image Image
}

var extensions = map[string]string{"image/png": "png", "image/jpeg": "jpg", "image/gif": "gif", "image/webp": "webp"}

// Images are the package's images at their paths, background.<ext> and decoration.<ext>; the preview is generated separately.
func (d Draft) Images() []File {
	var out []File
	if d.Background != nil {
		out = append(out, File{Path: "background." + extensions[d.Background.Image.ContentType], Image: d.Background.Image})
	}
	if d.Decoration != nil {
		out = append(out, File{Path: "decoration." + extensions[d.Decoration.Image.ContentType], Image: d.Decoration.Image})
	}
	return out
}

func (d Draft) imagePath(img *Image) string {
	for _, f := range d.Images() {
		if f.Image == *img {
			return f.Path
		}
	}
	return ""
}

// Schema is 2 when motion is on or the decoration has an idle motion, else 1, which every host version reads.
func (d Draft) Schema() int {
	if d.Animation.Enabled || (d.Decoration != nil && d.Decoration.Motion != "none") {
		return 2
	}
	return 1
}

// tomlString writes a TOML basic string.
func tomlString(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range s {
		switch {
		case r == '"':
			b.WriteString(`\"`)
		case r == '\\':
			b.WriteString(`\\`)
		case r == '\n':
			b.WriteString(`\n`)
		case r == '\r':
			b.WriteString(`\r`)
		case r == '\t':
			b.WriteString(`\t`)
		case r < 0x20 || r == 0x7f:
			b.WriteString(`\u`)
			h := strconv.FormatInt(int64(r), 16)
			b.WriteString(strings.Repeat("0", 4-len(h)) + h)
		default:
			b.WriteRune(r)
		}
	}
	b.WriteByte('"')
	return b.String()
}

// tomlNumber writes a number rounded to thousandths, an integer without a fraction.
func tomlNumber(v float64) string {
	r := math.Round(v*1000) / 1000
	return strconv.FormatFloat(r, 'f', -1, 64)
}

func tomlStrings(values []string) string {
	q := make([]string, len(values))
	for i, v := range values {
		q[i] = tomlString(v)
	}
	return "[" + strings.Join(q, ", ") + "]"
}

// Manifest writes the draft's skin.toml (draftManifest), preview naming the generated preview image. Only the keys the editor owns and what a copy carried are written; each chosen mode gets all eight main colours and the selected bar, so every host draws what the preview shows.
func (d Draft) Manifest(preview string) string {
	schema := d.Schema()
	lines := []string{
		"schema_version = " + strconv.Itoa(schema),
		"id = " + tomlString(d.ID),
		"name = " + tomlString(strings.TrimSpace(d.Name)),
		"version = " + tomlString(or(d.Carried.Version, "1.0")),
		"base = " + tomlString(d.Base),
	}
	if desc := strings.TrimSpace(d.Description); desc != "" {
		lines = append(lines, "description = "+tomlString(desc))
	}
	if d.Carried.Author != "" {
		lines = append(lines, "author = "+tomlString(d.Carried.Author))
	}
	lines = append(lines, "preview = "+tomlString(preview), "",
		"[supports]", "layouts = "+tomlStrings(d.Layouts), "themes = "+tomlStrings(d.Modes), "",
		"[candidate_window]", "min_width_dip = "+tomlNumber(d.MinWidth))
	if d.CornerRadius != nil {
		lines = append(lines, "corner_radius_dip = "+tomlNumber(*d.CornerRadius))
	}
	if dec := d.Decoration; dec != nil {
		lines = append(lines, "", "[candidate_window.decoration]",
			"top_inset_dip = "+tomlNumber(dec.TopInset), "width_dip = "+tomlNumber(dec.Width),
			"image = "+tomlString(d.imagePath(&dec.Image)), "align = "+tomlString(dec.Align))
		if dec.Motion != "none" {
			lines = append(lines, "motion = "+tomlString(dec.Motion), "motion_period_ms = "+strconv.Itoa(int(math.Round(dec.MotionPeriodMs))))
		}
		if c := dec.Candidate; c != nil {
			lines = append(lines, "candidate_overlay = true",
				"candidate_overlay_index = "+strconv.Itoa(c.Index),
				"candidate_overlay_font_size_dip = "+tomlNumber(c.FontSizeDip),
				"candidate_overlay_min_font_size_dip = "+tomlNumber(c.MinFontSizeDip),
				"candidate_overlay_max_width_dip = "+tomlNumber(c.MaxWidthDip),
				"candidate_overlay_color = "+tomlString(c.Color),
				"candidate_overlay_align_h = "+tomlString(c.AlignH),
				"candidate_overlay_align_v = "+tomlString(c.AlignV),
				"candidate_overlay_offset_x_dip = "+tomlNumber(c.OffsetXDip),
				"candidate_overlay_offset_y_dip = "+tomlNumber(c.OffsetYDip),
				"candidate_overlay_strip_badge = "+strconv.FormatBool(c.StripBadge))
		}
	}
	if bg := d.Background; bg != nil {
		lines = append(lines, "", "[candidate_window.background]",
			"image = "+tomlString(d.imagePath(&bg.Image)), "fit = "+tomlString(bg.Fit), "opacity = "+tomlNumber(bg.Opacity))
	}
	for _, mode := range d.Modes {
		p := d.Palettes[mode]
		lines = append(lines, "", "[candidate."+mode+"]")
		for _, k := range colorKeys {
			lines = append(lines, k+" = "+tomlString(p.Colors[k]))
		}
		lines = append(lines, "show_selected_bar = "+strconv.FormatBool(p.ShowSelectedBar))
		details := d.Carried.Details[mode]
		keys := make([]string, 0, len(details))
		for k := range details {
			keys = append(keys, k)
		}
		slices.Sort(keys)
		for _, k := range keys {
			switch v := details[k].(type) {
			case string:
				lines = append(lines, k+" = "+tomlString(v))
			case float64:
				lines = append(lines, k+" = "+tomlNumber(v))
			}
		}
		if menu, ok := details["menu"].(map[string]any); ok {
			lines = append(lines, "", "[candidate."+mode+".menu]")
			for _, slot := range []string{"background", "border", "text", "hover"} {
				if v, ok := menu[slot].(string); ok {
					lines = append(lines, slot+" = "+tomlString(v))
				}
			}
		}
	}
	if tb := d.Carried.Toolbar; tb != nil {
		palette := func(c candidatepreview.ToolbarColors) [][2]string {
			var out [][2]string
			for _, kv := range []struct {
				k string
				v *string
			}{{"background", c.Background}, {"border", c.Border}, {"handle", c.Handle}, {"divider", c.Divider}, {"icon", c.Icon}, {"hover", c.Hover}} {
				if kv.v != nil && safeDetailColor.MatchString(*kv.v) {
					out = append(out, [2]string{kv.k, *kv.v})
				}
			}
			return out
		}
		modes := map[string][][2]string{ModeLight: palette(tb.Light), ModeDark: palette(tb.Dark)}
		if tb.CornerRadiusDip != nil || len(modes[ModeLight]) > 0 || len(modes[ModeDark]) > 0 {
			lines = append(lines, "", "[toolbar]")
			if tb.CornerRadiusDip != nil {
				lines = append(lines, "corner_radius_dip = "+tomlNumber(clamp(*tb.CornerRadiusDip, 0, 32)))
			}
			for _, mode := range allModes {
				if len(modes[mode]) == 0 {
					continue
				}
				lines = append(lines, "", "[toolbar."+mode+"]")
				for _, kv := range modes[mode] {
					lines = append(lines, kv[0]+" = "+tomlString(kv[1]))
				}
			}
		}
	}
	if schema == 2 {
		// Without [animation] schema 2 plays the default combination on Windows and the web, so motion that is off is written as none.
		a := d.Animation
		if !a.Enabled {
			a.Enter, a.Exit, a.Selection = "none", "none", "none"
		}
		lines = append(lines, "", "[animation]", "enter = "+tomlString(a.Enter), "exit = "+tomlString(a.Exit), "selection = "+tomlString(a.Selection))
		if d.Animation.Enabled {
			lines = append(lines, "duration_ms = "+strconv.Itoa(int(math.Round(a.DurationMs))), "stagger_ms = "+strconv.Itoa(int(math.Round(a.StaggerMs))))
		}
	}
	if l := d.Carried.License; l != nil && (l.Code != "" || l.Assets != "" || l.Source != "") {
		lines = append(lines, "", "[license]")
		if l.Code != "" {
			lines = append(lines, "code = "+tomlString(l.Code))
		}
		if l.Assets != "" {
			lines = append(lines, "assets = "+tomlString(l.Assets))
		}
		if l.Source != "" {
			lines = append(lines, "source = "+tomlString(l.Source))
		}
	}
	return strings.Join(lines, "\n") + "\n"
}

func or(s, def string) string {
	if s == "" {
		return def
	}
	return s
}
