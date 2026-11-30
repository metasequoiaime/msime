package catalog

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"msime/core/base/pathtrust"
	"msime/core/base/sjson"
)

// HostCatalogMaxPackages is HOST_CATALOG_MAX_PACKAGES (catalog.rs:2043-2044): the most installed skins published to the hosts that draw the candidate panel from candidate_skin_catalog (the Linux IBus and Fcitx5 hosts).
const HostCatalogMaxPackages = 32

// HostCatalogDrawnExtras is HOST_CATALOG_DRAWN_EXTRAS (catalog.rs:2046-2052): the keys of a HostCandidateCatalog entry a host only needs while it draws that package, the background image and the toolbar colours. The runtime options trim them from unselected packages before dropping whole packages; without them an entry is still a complete colour entry.
var HostCatalogDrawnExtras = [...]string{
	"background_image",
	"background_fit",
	"background_opacity",
	"toolbar",
}

// HostCandidateCatalog is host_candidate_catalog (catalog.rs:2054-2161): the installed skin catalog the native candidate hosts read, candidate_skin_catalog in the Linux runtime options. root must be the directory catalog was scanned from; selected are the custom theme's skins (light and dark slots).
//
// It returns the catalog as the serde_json::Value the Rust function builds, in the form core/base/sjson decodes JSON into (map[string]any, []any, string, bool, float64 for f64 and uint64 for unsigned integers), so it compares with a catalog read back from a document as serde_json's Value equality does and writes the same bytes.
//
// Each entry carries id, the manifest name as title, base, layouts, the candidate colours of every declared mode (normalized, see NormalizedColor), resolvedLayout when the package has one, the decoration size, absolute image path and a non-default align for a decorated package, corner_radius_dip and item_corner_radius_dip when set, and on every package the background image (absolute path, fit, opacity) and the per-mode toolbar colours without handle. At most HostCatalogMaxPackages are listed, in catalog order; an installed selected package beyond the limit takes the place of the last unselected ones and goes to the end. A catalog with a canvas package or a decoration candidate overlay also carries the root as directory when it is an absolute UTF-8 path.
func HostCandidateCatalog(catalog *SkinCatalog, root string, selected []string) (map[string]any, error) {
	isSelected := func(p *SkinSummary) bool { return slices.Contains(selected, p.ID) }
	listed := make([]*SkinSummary, 0, HostCatalogMaxPackages+len(selected))
	for index := range catalog.Packages {
		p := &catalog.Packages[index]
		if index < HostCatalogMaxPackages || isSelected(p) {
			listed = append(listed, p)
		}
	}
	for len(listed) > HostCatalogMaxPackages {
		// More selected packages than the limit (there are only two slots, so this does not happen) truncate in catalog order, and the limit still holds.
		dropped := hostCatalogLastIndex(listed, func(p *SkinSummary) bool { return !isSelected(p) })
		if dropped < 0 {
			listed = listed[:HostCatalogMaxPackages]
			break
		}
		listed = slices.Delete(listed, dropped, dropped+1)
	}
	packages := make([]any, 0, len(listed))
	for _, p := range listed {
		packages = append(packages, hostCatalogEntry(p, root))
	}
	published := map[string]any{"packages": packages}
	// Canvas and decoration overlay hosts reuse the checked package API on demand; the top-level member leaves the colour entries old hosts read strictly unchanged.
	hasPackageAPI := slices.ContainsFunc(catalog.Packages, func(p SkinSummary) bool { return p.Canvas || p.DecorationCandidate != nil })
	if hasPackageAPI && pathtrust.IsAbs(root) && utf8.ValidString(root) {
		published["directory"] = root
	}
	return hostCatalogValue(published)
}

// hostCatalogEntry is one package's entry, before hostCatalogValue gives its members their Value types.
func hostCatalogEntry(p *SkinSummary, root string) map[string]any {
	entry := map[string]any{"id": p.ID, "title": p.Name, "base": p.Base, "layouts": p.Layouts}
	if p.Layouts == nil {
		entry["layouts"] = []string{}
	}
	if p.ResolvedLayout != nil {
		entry["resolvedLayout"] = p.ResolvedLayout
	}
	candidate := map[string]any{}
	for _, mode := range [...]struct {
		name    string
		palette *CandidatePalette
	}{{"light", &p.Candidate.Light}, {"dark", &p.Candidate.Dark}} {
		if !p.SupportsTheme(mode.name) {
			continue
		}
		// A declared mode is published even with no colour, so the entry still says the package may be drawn in it.
		candidate[mode.name] = hostCatalogPalette(mode.palette)
	}
	if len(candidate) > 0 {
		entry["candidate"] = candidate
	}
	if image, ok := hostCatalogDecorationImage(root, p); ok {
		entry["decoration_top_dip"] = p.DecorationTopDip
		entry["decoration_width_dip"] = p.DecorationWidthDip
		entry["decoration_image"] = image
		if p.DecorationAlign != DecorationAlignRight {
			entry["decoration_align"] = string(p.DecorationAlign)
		}
	}
	if p.CornerRadiusDip != nil {
		entry["corner_radius_dip"] = *p.CornerRadiusDip
	}
	// The row radius, background image and toolbar colours go to the hosts that draw them (the Linux Fcitx5 classic UI theme); every package carries them, since the Fcitx5 theme menu switches skins without rewriting the runtime options.
	if p.ItemCornerRadiusDip != nil {
		entry["item_corner_radius_dip"] = *p.ItemCornerRadiusDip
	}
	if image, ok := hostCatalogPathInPackage(root, p.ID, p.Background); ok {
		entry["background_image"] = image
		entry["background_fit"] = string(p.Background.Fit)
		entry["background_opacity"] = p.Background.Opacity
	}
	toolbar := map[string]any{}
	for _, mode := range [...]struct {
		name    string
		palette *ToolbarPalette
	}{{"light", &p.Toolbar.Light}, {"dark", &p.Toolbar.Dark}} {
		colors := hostCatalogToolbarPalette(mode.palette)
		if p.SupportsTheme(mode.name) && len(colors) > 0 {
			toolbar[mode.name] = colors
		}
	}
	if len(toolbar) > 0 {
		entry["toolbar"] = toolbar
	}
	return entry
}

// hostCatalogValue turns the built catalog into the Value form: written through sjson as serde_json::to_value then writes it (members sorted, f64 as floats, the resolved layout as its serde form) and read back.
func hostCatalogValue(published map[string]any) (map[string]any, error) {
	data, err := sjson.Marshal(published)
	if err != nil {
		return nil, fmt.Errorf("catalog: host catalog: %w", err)
	}
	var value map[string]any
	if err := sjson.Unmarshal(data, &value); err != nil {
		return nil, fmt.Errorf("catalog: host catalog: %w", err)
	}
	return value, nil
}

// hostCatalogLastIndex is Iterator::rposition: the last index whose element satisfies keep, -1 when none does.
func hostCatalogLastIndex[T any](items []T, keep func(T) bool) int {
	for index := len(items) - 1; index >= 0; index-- {
		if keep(items[index]) {
			return index
		}
	}
	return -1
}

// hostCatalogDecorationImage is host_decoration_image (catalog.rs:2165-2173): the decorated package's image as an absolute path, not published when the path would not be absolute or not UTF-8, since the host could not open it.
func hostCatalogDecorationImage(root string, p *SkinSummary) (string, bool) {
	if p.DecorationImage == nil {
		return "", false
	}
	return hostCatalogAbsolute(pathtrust.Join(pathtrust.Join(root, p.ID), *p.DecorationImage))
}

// hostCatalogPathInPackage is host_background_image (catalog.rs:2175-2186): the background image's absolute path under the same rule.
func hostCatalogPathInPackage(root, id string, background *SkinBackground) (string, bool) {
	if background == nil {
		return "", false
	}
	return hostCatalogAbsolute(pathtrust.Join(pathtrust.Join(root, id), background.Image))
}

func hostCatalogAbsolute(path string) (string, bool) {
	if !pathtrust.IsAbs(path) || !utf8.ValidString(path) {
		return "", false
	}
	return path, true
}

// hostCatalogToolbarPalette is host_toolbar_palette (catalog.rs:2188-2204): the colours a host can read, without the drag handle, which the Linux menu does not have.
func hostCatalogToolbarPalette(p *ToolbarPalette) map[string]any {
	colors := map[string]any{}
	for _, slot := range [...]struct {
		key   string
		value *string
	}{{"background", p.Background}, {"border", p.Border}, {"divider", p.Divider}, {"icon", p.Icon}, {"hover", p.Hover}} {
		if slot.value == nil {
			continue
		}
		if color, ok := NormalizedColor(*slot.value); ok {
			colors[slot.key] = color
		}
	}
	return colors
}

// hostCatalogPalette is host_palette (catalog.rs:2206-2228).
func hostCatalogPalette(p *CandidatePalette) map[string]any {
	colors := map[string]any{}
	for _, slot := range [...]struct {
		key   string
		value *string
	}{{"surface", p.Surface}, {"border", p.Border}, {"text", p.Text}, {"number", p.Number}, {"accent", p.Accent}, {"selected", p.Selected}, {"hover", p.Hover}, {"translation", p.Translation}} {
		if slot.value == nil {
			continue
		}
		if color, ok := NormalizedColor(*slot.value); ok {
			colors[slot.key] = color
		}
	}
	if p.ShowSelectedBar != nil {
		colors["show_selected_bar"] = *p.ShowSelectedBar
	}
	return colors
}

// NormalizedColor is normalized_color (crates/client-services/src/skin/theme.rs:542-589), ported here for the host catalog until core/theme takes over the skin theme resolution: a package colour in the one form the theme contract emits, #RRGGBB or #RRGGBBAA in uppercase, or false for anything a host could not parse the same way. #RGB, #RGBA (alpha last), rgb() and rgba() with 0-255 channels and a 0-1 alpha, and transparent are converted rather than dropped.
func NormalizedColor(value string) (string, bool) {
	value = strings.TrimSpace(value)
	if strings.EqualFold(value, "transparent") {
		return "#00000000", true
	}
	if hex, ok := strings.CutPrefix(value, "#"); ok {
		for index := range len(hex) {
			if !hostCatalogHexDigit(hex[index]) {
				return "", false
			}
		}
		switch len(hex) {
		case 3, 4:
			var doubled strings.Builder
			doubled.WriteByte('#')
			for index := range len(hex) {
				doubled.WriteByte(hex[index])
				doubled.WriteByte(hex[index])
			}
			return strings.ToUpper(doubled.String()), true
		case 6, 8:
			return "#" + strings.ToUpper(hex), true
		}
		return "", false
	}
	lower := hostCatalogASCIILower(value)
	var arguments string
	withAlpha := false
	if rest, ok := strings.CutPrefix(lower, "rgba("); ok {
		arguments, ok = strings.CutSuffix(rest, ")")
		if !ok {
			return "", false
		}
		withAlpha = true
	} else {
		rest, ok := strings.CutPrefix(lower, "rgb(")
		if !ok {
			return "", false
		}
		if arguments, ok = strings.CutSuffix(rest, ")"); !ok {
			return "", false
		}
	}
	parts := strings.Split(arguments, ",")
	for index := range parts {
		parts[index] = strings.TrimSpace(parts[index])
	}
	want := 3
	if withAlpha {
		want = 4
	}
	if len(parts) != want {
		return "", false
	}
	var channels [3]uint8
	for index := range channels {
		channel, ok := hostCatalogParseU8(parts[index])
		if !ok {
			return "", false
		}
		channels[index] = channel
	}
	if !withAlpha {
		return fmt.Sprintf("#%02X%02X%02X", channels[0], channels[1], channels[2]), true
	}
	alpha, ok := hostCatalogParseF64(parts[3])
	if !ok || math.IsInf(alpha, 0) || math.IsNaN(alpha) || alpha < 0 || alpha > 1 {
		return "", false
	}
	return fmt.Sprintf("#%02X%02X%02X%02X", channels[0], channels[1], channels[2], uint8(math.Round(alpha*255))), true
}

func hostCatalogHexDigit(c byte) bool {
	return '0' <= c && c <= '9' || 'a' <= c && c <= 'f' || 'A' <= c && c <= 'F'
}

// hostCatalogASCIILower is str::to_ascii_lowercase: only ASCII letters change.
func hostCatalogASCIILower(value string) string {
	out := []byte(value)
	for index, c := range out {
		if 'A' <= c && c <= 'Z' {
			out[index] = c + ('a' - 'A')
		}
	}
	return string(out)
}

// hostCatalogParseU8 is u8::from_str: decimal digits with an optional leading +, at most 255.
func hostCatalogParseU8(text string) (uint8, bool) {
	if len(text) > 1 && text[0] == '+' {
		text = text[1:]
	}
	if text == "" {
		return 0, false
	}
	for index := range len(text) {
		if text[index] < '0' || text[index] > '9' {
			return 0, false
		}
	}
	value, err := strconv.ParseUint(text, 10, 8)
	if err != nil {
		return 0, false
	}
	return uint8(value), true
}

// hostCatalogParseF64 is f64::from_str for the values NormalizedColor keeps: decimal notation with an optional sign, fraction and exponent, or inf, infinity and nan, which the caller then refuses. strconv also reads hexadecimal mantissas and digit separators, which Rust does not, so those are refused here; an overflow Rust reads as infinity is refused either way.
func hostCatalogParseF64(text string) (float64, bool) {
	if strings.ContainsAny(text, "_xXpP") {
		return 0, false
	}
	value, err := strconv.ParseFloat(text, 64)
	if err != nil {
		return 0, false
	}
	return value, true
}
