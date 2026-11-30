package svc

import (
	"bytes"
	"encoding/json"
	"slices"
	"strconv"
	"strings"

	"msime/core/base/pathtrust"
	"msime/core/base/sjson"
	"msime/core/prefs"
	"msime/core/skin/catalog"
	"msime/core/theme"
	"msime/core/wire"
)

const resolveThemeRequestLimit = 1 << 20

type resolveThemeRequest struct {
	_                sjson.DenyUnknownFields
	GlobalTheme      *theme.GlobalTheme     `json:"global_theme"`
	CustomTheme      prefs.CustomTheme      `json:"custom_theme"`
	Dark             *bool                  `json:"dark"`
	Layout           *prefs.CandidateLayout `json:"layout"`
	SkinsDirectory   *string                `json:"skins_directory"`
	Package          json.RawMessage        `json:"package"`
	CanvasPanelDrawn bool                   `json:"canvas_panel_drawn"`
}

type resolvedThemeSource string

const (
	resolvedThemeSystem  resolvedThemeSource = "system"
	resolvedThemeBuiltin resolvedThemeSource = "builtin"
	resolvedThemeCustom  resolvedThemeSource = "custom"
)

type resolvedThemeValue struct {
	ID                theme.GlobalTheme            `json:"id"`
	Source            resolvedThemeSource          `json:"source"`
	Appearance        *theme.Appearance            `json:"appearance"`
	Candidate         *theme.CandidateThemePalette `json:"candidate"`
	CandidateDetails  any                          `json:"candidate_details,omitempty"`
	TouchSelectedText *string                      `json:"touch_selected_text,omitempty"`
	Keyboard          *theme.KeyboardThemePalette  `json:"keyboard"`
	CandidateSkin     *string                      `json:"candidate_skin"`
	CandidateLayout   *catalog.ResolvedSkinLayout  `json:"candidate_layout,omitempty"`
}

func init() { addArea("theme_resolve", themeResolveRegister) }

func themeResolveRegister(c *wire.Core, _ *Deps) {
	Handle(c, Spec{
		Name:  "resolve_theme",
		Shape: wire.ShapeBuf,
		Args:  []wire.Arg{{Name: "request", Enc: wire.EncJSON}},
	}, resolveThemeCall)
}

func resolveThemeCall(r *Request) []byte {
	if len(r.Params) == 0 || len(r.Params) > resolveThemeRequestLimit {
		return Err("invalid theme request", nil)
	}
	var request resolveThemeRequest
	if err := sjson.Unmarshal(r.Params, &request); err != nil || request.GlobalTheme == nil || request.Dark == nil || request.Layout == nil {
		return Err("invalid theme request", nil)
	}
	if request.SkinsDirectory != nil {
		if hasThemePackage(request.Package) {
			return Err("theme request names both a skins directory and a package", nil)
		}
		if !pathtrust.IsAbs(*request.SkinsDirectory) {
			return Err("skin directory must be absolute", nil)
		}
	}
	if err := request.CustomTheme.Validate(); err != nil {
		return Err(resolveThemeValidationError(err), nil)
	}
	var pkg *resolvedThemePackage
	if hasThemePackage(request.Package) {
		var err error
		pkg, err = parseThemePackage(request.Package)
		if err != nil {
			return Err(err.Error(), nil)
		}
	} else if request.SkinsDirectory != nil {
		if wanted, ok := request.CustomTheme.CandidateSkinFor(*request.Dark); ok && *request.GlobalTheme == theme.Custom {
			loaded, err := catalog.Load(*request.SkinsDirectory, wanted)
			if err == nil && loaded != nil {
				pkg = themePackageFromSummary(loaded, request.CanvasPanelDrawn)
			}
		}
	}
	return OK(resolveThemeValue(*request.GlobalTheme, request.CustomTheme, *request.Dark, *request.Layout, pkg))
}

func hasThemePackage(raw json.RawMessage) bool {
	return len(bytes.TrimSpace(raw)) > 0 && !bytes.Equal(bytes.TrimSpace(raw), []byte("null"))
}

func resolveThemeValidationError(err error) string {
	var custom prefs.CustomThemeError
	if !asCustomThemeError(err, &custom) {
		return "invalid theme request"
	}
	switch custom {
	case prefs.CustomThemeInvalidBase:
		return "custom theme base must be system or a built-in theme"
	case prefs.CustomThemeInvalidKeyboardDesign:
		return "custom theme keyboard design is invalid"
	case prefs.CustomThemeInvalidCandidateTextColor:
		return "candidate text color must be #RRGGBB or omitted"
	case prefs.CustomThemeInvalidCandidateNumberColor:
		return "candidate number color must be #RRGGBB or omitted"
	case prefs.CustomThemeInvalidCandidateAccentColor:
		return "candidate accent color must be #RRGGBB or omitted"
	case prefs.CustomThemeInvalidCandidateSelectedColor:
		return "candidate selected color must be #RRGGBB or omitted"
	case prefs.CustomThemeInvalidCandidateSelectedTextColor:
		return "candidate selected text color must be #RRGGBB or omitted"
	case prefs.CustomThemeInvalidCandidateHoverColor:
		return "candidate hover color must be #RRGGBB or omitted"
	case prefs.CustomThemeInvalidCandidateSurfaceColor:
		return "candidate surface color must be #RRGGBB or omitted"
	case prefs.CustomThemeInvalidCandidateBorderColor:
		return "candidate border color must be #RRGGBB or omitted"
	case prefs.CustomThemeInvalidCandidateSkin:
		return "custom theme candidate skin identifier is invalid"
	default:
		return "invalid theme request"
	}
}

func asCustomThemeError(err error, target *prefs.CustomThemeError) bool {
	value, ok := err.(prefs.CustomThemeError)
	if !ok {
		return false
	}
	*target = value
	return true
}

func resolveThemeValue(id theme.GlobalTheme, custom prefs.CustomTheme, dark bool, layout prefs.CandidateLayout, pkg *resolvedThemePackage) resolvedThemeValue {
	if builtin, ok := id.Builtin(); ok {
		appearance := builtin.Appearance
		candidate := builtin.Candidate()
		keyboard := builtin.Keyboard()
		return resolvedThemeValue{ID: id, Source: resolvedThemeBuiltin, Appearance: &appearance, Candidate: &candidate, Keyboard: &keyboard}
	}
	if id == theme.System || id == theme.Native {
		return resolvedThemeValue{ID: id, Source: resolvedThemeSystem}
	}

	selectedPackage := pkg
	if selectedPackage != nil {
		wanted, ok := custom.CandidateSkinFor(dark)
		if !ok || wanted != selectedPackage.ID {
			selectedPackage = nil
		}
	}
	if selectedPackage != nil && !selectedPackage.drawsIn(dark) {
		selectedPackage = nil
	}
	baseID := custom.Base
	if selectedPackage != nil {
		baseID = selectedPackage.Base
	} else if custom.CandidateSkin != nil || custom.CandidateSkinDark != nil {
		if base, ok := baseID.Builtin(); ok && (base.Appearance == theme.AppearanceDark) != dark {
			baseID = theme.System
		}
	}
	base, hasBase := baseID.Builtin()
	var baseCandidate theme.CandidateThemePalette
	var baseKeyboard theme.KeyboardThemePalette
	if hasBase {
		baseCandidate = base.Candidate()
		baseKeyboard = base.Keyboard()
	}
	var packagePalette *themePackagePalette
	if selectedPackage != nil && slices.Contains(selectedPackage.Layouts, layout) {
		packagePalette = packagePaletteFor(selectedPackage, dark)
	}

	colors := custom.CandidateColors
	text := themePackageColor(packagePalette, func(p themePackagePalette) *string { return p.Text })
	number := themePackageColor(packagePalette, func(p themePackagePalette) *string { return p.Number })
	accent := themePackageColor(packagePalette, func(p themePackagePalette) *string { return p.Accent })
	selected := themePackageColor(packagePalette, func(p themePackagePalette) *string { return p.Selected })
	packageSelectedText := themePackageColor(packagePalette, func(p themePackagePalette) *string { return p.SelectedText })
	packageSelectedNumber := themePackageColor(packagePalette, func(p themePackagePalette) *string { return p.SelectedNumber })
	pickedSelectedText := normalizedThemeColor(colors.SelectedText)
	pickedSelected := normalizedThemeColor(colors.Selected)
	if pickedSelectedText == "" && pickedSelected != "" {
		if rgb, err := strconv.ParseUint(pickedSelected[1:7], 16, 32); err == nil {
			pickedSelectedText = theme.RGB(theme.ReadableText(uint32(rgb)))
		}
	}
	hover := themePackageColor(packagePalette, func(p themePackagePalette) *string { return p.Hover })
	surface := themePackageColor(packagePalette, func(p themePackagePalette) *string { return p.Surface })
	border := themePackageColor(packagePalette, func(p themePackagePalette) *string { return p.Border })
	packageTranslation := themePackageColor(packagePalette, func(p themePackagePalette) *string { return p.Translation })
	if picked := normalizedThemeColor(colors.Text); picked != "" {
		text = picked
	}
	if picked := normalizedThemeColor(colors.Number); picked != "" {
		number = picked
	}
	if picked := normalizedThemeColor(colors.Accent); picked != "" {
		accent = picked
	}
	if picked := normalizedThemeColor(colors.Selected); picked != "" {
		selected = picked
	}
	if picked := normalizedThemeColor(colors.Hover); picked != "" {
		hover = picked
	}
	if picked := normalizedThemeColor(colors.Surface); picked != "" {
		surface = picked
	}
	if picked := normalizedThemeColor(colors.Border); picked != "" {
		border = picked
	}
	if text == "" {
		text = themeStringValue(baseCandidate.Text)
	}
	if number == "" {
		number = themeStringValue(baseCandidate.Number)
	}
	if accent == "" {
		accent = themeStringValue(baseCandidate.Accent)
	}
	if surface == "" {
		surface = themeStringValue(baseCandidate.Surface)
	}
	if border == "" {
		border = themeStringValue(baseCandidate.Border)
	}
	if selected == "" && hasBase && accent != "" {
		selected = withThemeAlpha(accent, theme.SelectedAlpha)
	}
	selectedNumber := ""
	if pickedSelectedText != "" {
		selectedNumber = withThemeAlpha(pickedSelectedText, theme.PickedNumberAlpha)
	} else if packageSelectedNumber != "" {
		selectedNumber = packageSelectedNumber
	} else if hasBase {
		selectedNumber = number
	}
	if hover == "" && hasBase && text != "" {
		hover = withThemeAlpha(text, theme.HoverAlpha)
	}
	selectedText := pickedSelectedText
	if selectedText == "" {
		selectedText = packageSelectedText
	}
	if selectedText == "" && hasBase {
		selectedText = accent
	}
	candidate := theme.CandidateThemePalette{
		Surface:        themeStringPtr(surface),
		Border:         themeStringPtr(border),
		Text:           themeStringPtr(text),
		Number:         themeStringPtr(number),
		Secondary:      themeStringPtr(packageTranslation),
		Accent:         themeStringPtr(accent),
		Selected:       themeStringPtr(selected),
		SelectedText:   themeStringPtr(selectedText),
		SelectedNumber: themeStringPtr(selectedNumber),
		Hover:          themeStringPtr(hover),
	}
	if packagePalette != nil {
		candidate.ShowSelectedBar = packagePalette.ShowSelectedBar
	}
	if candidate.Secondary == nil {
		candidate.Secondary = themeStringPtr(number)
	}
	value := resolvedThemeValue{ID: id, Source: resolvedThemeCustom, Candidate: nonEmptyCandidate(candidate)}
	if appearance, ok := baseID.Builtin(); ok {
		value.Appearance = &appearance.Appearance
	}
	if custom.Keyboard != nil {
		keyboard := customKeyboardTheme(*custom.Keyboard)
		value.Keyboard = &keyboard
	} else if hasBase {
		value.Keyboard = &baseKeyboard
	}
	if selectedText != "" && colors.SelectedText != nil {
		value.TouchSelectedText = themeStringPtr(strings.ToUpper(*colors.SelectedText))
	}
	if selectedPackage != nil && packagePalette != nil {
		value.CandidateSkin = &selectedPackage.ID
		value.CandidateLayout = selectedPackage.ResolvedLayout
	}
	return value
}

func (p *resolvedThemePackage) drawsIn(dark bool) bool {
	if p == nil {
		return false
	}
	appearance, ok := p.Base.Builtin()
	return !ok || (appearance.Appearance == theme.AppearanceDark) == dark
}

func themePackageColor(palette *themePackagePalette, pick func(themePackagePalette) *string) string {
	if palette == nil {
		return ""
	}
	return normalizedThemeColor(pick(*palette))
}

func normalizedThemeColor(value *string) string {
	if value == nil {
		return ""
	}
	color, ok := catalog.NormalizedColor(*value)
	if !ok {
		return ""
	}
	return color
}

func withThemeAlpha(value, alpha string) string {
	return value[:7] + alpha
}

func themeStringPtr(value string) *string {
	if value == "" {
		return nil
	}
	return &value
}

func themeStringValue(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

func nonEmptyCandidate(value theme.CandidateThemePalette) *theme.CandidateThemePalette {
	if value.Surface == nil && value.Border == nil && value.Text == nil && value.Number == nil && value.Secondary == nil && value.Accent == nil && value.Selected == nil && value.SelectedText == nil && value.SelectedNumber == nil && value.Hover == nil && value.ShowSelectedBar == nil {
		return nil
	}
	return &value
}

func customKeyboardTheme(design prefs.TouchKeyboardSkinDesign) theme.KeyboardThemePalette {
	text := theme.RGB(design.KeyForeground)
	return theme.KeyboardThemePalette{
		Background:  theme.RGB(design.Background),
		Key:         theme.RGB(design.KeyBackground),
		FunctionKey: theme.RGB(design.ActionBackground),
		Text:        text,
		Secondary:   text + theme.CustomKeyboardSecondaryAlpha,
		Accent:      theme.RGB(design.Accent),
		OnAccent:    theme.RGB(theme.ReadableText(design.Accent & 0xFFFFFF)),
	}
}
