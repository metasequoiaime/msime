package catalog

import (
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/BurntSushi/toml"
	"msime/core/base/storage"
	"msime/core/base/text"
	"msime/core/theme"
)

const scanManifestLimit int64 = 65_536

// Load 校验单个已安装的皮肤包。
func Load(root, id string) (*SkinSummary, error) {
	if err := storage.RejectSymlink(root); err != nil {
		return nil, err
	}
	return scanPackage(root, id)
}

// Scan 列出根目录中可用的皮肤，并为每个无法加载的目录记录原因。
func Scan(root string) (catalog SkinCatalog) {
	if err := storage.RejectSymlink(root); err != nil {
		return SkinCatalog{}
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		return SkinCatalog{}
	}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		folder := entry.Name()
		packageValue, err := scanPackage(root, folder)
		if err != nil {
			catalog.Issues = append(catalog.Issues, SkinIssue{Folder: folder, Reason: err.Error()})
			continue
		}
		catalog.Packages = append(catalog.Packages, *packageValue)
	}
	sort.Slice(catalog.Packages, func(i, j int) bool { return catalog.Packages[i].Name < catalog.Packages[j].Name })
	sort.Slice(catalog.Issues, func(i, j int) bool { return catalog.Issues[i].Folder < catalog.Issues[j].Folder })
	return catalog
}

func scanPackage(root, folder string) (*SkinSummary, error) {
	if !IsExternalID(folder) {
		return nil, errors.New("invalid skin id")
	}
	packageDirectory := filepath.Join(root, folder)
	packageInfo, err := os.Lstat(packageDirectory)
	if err != nil || !packageInfo.IsDir() || packageInfo.Mode()&os.ModeSymlink != 0 {
		return nil, errors.New("missing skin directory")
	}
	manifestPath := filepath.Join(root, folder, "skin.toml")
	file, err := storage.OpenPrivateFile(manifestPath)
	if err != nil {
		return nil, errors.New("missing skin.toml")
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || info.Size() > scanManifestLimit {
		return nil, errors.New("skin.toml is too large")
	}
	data, err := io.ReadAll(io.LimitReader(file, scanManifestLimit+1))
	if err != nil {
		return nil, errors.New("unreadable skin.toml")
	}
	if int64(len(data)) > scanManifestLimit {
		return nil, errors.New("skin.toml is too large")
	}
	if !utf8.Valid(data) {
		return nil, errors.New("skin.toml is not UTF-8")
	}
	var document map[string]any
	if _, err := toml.Decode(string(data), &document); err != nil {
		return nil, errors.New("invalid TOML")
	}
	schema, ok := tomlInt(document["schema_version"])
	if !ok || (schema != 1 && schema != 2) {
		return nil, errors.New("unsupported schema_version")
	}
	id, err := requiredManifestString(document, "id", 64)
	if err != nil {
		return nil, err
	}
	if id != folder || !IsExternalID(id) {
		return nil, errors.New("manifest id does not match folder")
	}
	name, err := requiredManifestString(document, "name", 80)
	if err != nil {
		return nil, err
	}
	version, err := requiredManifestString(document, "version", 32)
	if err != nil {
		return nil, err
	}
	baseID, err := requiredManifestString(document, "base", 32)
	if err != nil {
		return nil, err
	}
	canvas := baseID == "canvas"
	if canvas && schema != 2 {
		return nil, errors.New("base = canvas requires schema_version 2")
	}
	base, ok := theme.FromID(baseID)
	if _, factory := factoryLayouts[baseID]; factory {
		base, ok = theme.System, true
	}
	if canvas {
		base, ok = theme.System, true
	}
	if !ok || !base.IsBase() {
		return nil, errors.New("base must be system or a built-in theme")
	}
	supports, ok := document["supports"].(map[string]any)
	if !ok {
		return nil, errors.New("missing supports")
	}
	layouts, err := tomlEnumArray(supports, "layouts", map[string]bool{"horizontal": true, "vertical": true})
	if err != nil {
		return nil, errors.New("invalid supports")
	}
	themes, err := tomlEnumArray(supports, "themes", map[string]bool{"dark": true, "light": true})
	if err != nil {
		return nil, errors.New("invalid supports")
	}
	window, ok := document["candidate_window"].(map[string]any)
	if !ok {
		return nil, errors.New("missing candidate_window")
	}
	minWidth, err := tomlNumberDefault(window, "min_width_dip", 0, 1000)
	if err != nil {
		return nil, err
	}
	corner, err := tomlOptionalNumber(window, "corner_radius_dip", 0, 32)
	if err != nil {
		return nil, err
	}
	borderWidth, err := tomlOptionalNumber(window, "border_width_dip", 0, 4)
	if err != nil {
		return nil, err
	}
	itemCornerRadius, err := tomlOptionalNumber(window, "item_corner_radius_dip", 0, 16)
	if err != nil {
		return nil, err
	}
	shadow, err := tomlOptionalEnum(window, "shadow", map[string]bool{"none": true, "soft": true, "strong": true})
	if err != nil {
		return nil, err
	}
	backdrop, err := tomlOptionalEnum(window, "backdrop", map[string]bool{"none": true, "acrylic": true, "mica": true})
	if err != nil {
		return nil, err
	}
	fontFamily, err := tomlOptionalFontFamily(window)
	if err != nil {
		return nil, err
	}
	pageArrows, err := tomlOptionalBool(window, "page_arrows")
	if err != nil {
		return nil, err
	}
	fitContent, err := tomlOptionalBool(window, "fit_content")
	if err != nil {
		return nil, err
	}
	expandPanel, err := tomlOptionalBool(window, "expand_panel")
	if err != nil {
		return nil, err
	}
	expandRows, err := tomlOptionalUint8(window, "expand_rows", 2, 8)
	if err != nil {
		return nil, err
	}
	toolbar, toolbarIconCornerRadius, err := scanToolbar(document)
	if err != nil {
		return nil, err
	}
	preview, err := scanPreview(root, folder, document)
	if err != nil {
		return nil, err
	}
	animation, err := scanAnimation(document, schema)
	if err != nil {
		return nil, err
	}
	geometry, err := scanGeometry(window)
	if err != nil {
		return nil, err
	}
	horizontal := map[string]any{}
	if value, present := window["horizontal"]; present {
		var ok bool
		horizontal, ok = value.(map[string]any)
		if !ok {
			return nil, errors.New("invalid horizontal geometry")
		}
	}
	horizontalGeometry, err := scanGeometry(horizontal)
	if err != nil {
		return nil, err
	}
	vertical := map[string]any{}
	if value, present := window["vertical"]; present {
		var ok bool
		vertical, ok = value.(map[string]any)
		if !ok {
			return nil, errors.New("invalid vertical geometry")
		}
	}
	verticalGeometry, err := scanGeometry(vertical)
	if err != nil {
		return nil, err
	}
	packageValue := &SkinSummary{
		SchemaVersion:              schema,
		ID:                         id,
		Name:                       name,
		Version:                    version,
		Base:                       base,
		Layouts:                    layouts,
		Themes:                     themes,
		MinWidthDip:                minWidth,
		Canvas:                     canvas,
		CornerRadiusDip:            corner,
		BorderWidthDip:             borderWidth,
		ItemCornerRadiusDip:        itemCornerRadius,
		Shadow:                     shadow,
		Backdrop:                   backdrop,
		FontFamily:                 fontFamily,
		PageArrows:                 pageArrows,
		FitContent:                 fitContent,
		ExpandPanel:                expandPanel,
		ExpandRows:                 expandRows,
		Toolbar:                    toolbar,
		ToolbarIconCornerRadiusDip: toolbarIconCornerRadius,
		Preview:                    preview,
		Geometry:                   geometry,
		Horizontal:                 horizontalGeometry,
		Vertical:                   verticalGeometry,
		DecorationAlign:            DecorationAlignRight,
		DecorationMotion:           DecorationMotionNone,
		DecorationMotionPeriodMs:   3000,
		Animation:                  animation,
	}
	if err := scanWindowResources(root, folder, window, packageValue); err != nil {
		return nil, err
	}
	packageValue.ToolbarImage, err = scanToolbarImage(document, &packageValue.Notices)
	if err != nil {
		return nil, err
	}
	packageValue.Author, err = optionalManifestText(document, "author", 120)
	if err != nil {
		return nil, err
	}
	packageValue.Description, err = optionalManifestText(document, "description", 500)
	if err != nil {
		return nil, err
	}
	if license, present := document["license"]; present {
		licenseTable, ok := license.(map[string]any)
		if !ok {
			return nil, errors.New("invalid license")
		}
		code, err := optionalManifestString(licenseTable, "code", 120)
		if err != nil {
			return nil, err
		}
		assets, err := optionalManifestString(licenseTable, "assets", 120)
		if err != nil {
			return nil, err
		}
		source, err := optionalManifestString(licenseTable, "source", 500)
		if err != nil {
			return nil, err
		}
		packageValue.License = &SkinLicense{Code: code, Assets: assets, Source: source}
	}
	stylesheet, err := optionalManifestString(document, "toolbar_stylesheet", 128)
	if err != nil {
		return nil, err
	}
	if stylesheet != nil && (!safeToolbarStylesheetPath(*stylesheet) || !containedPackageFile(root, folder, *stylesheet) || !regularPackageFile(root, folder, *stylesheet)) {
		return nil, errors.New("invalid toolbar_stylesheet")
	}
	packageValue.ToolbarStylesheet = stylesheet
	if rawCandidate, present := document["candidate"]; present {
		candidate, ok := rawCandidate.(map[string]any)
		if !ok {
			return nil, errors.New("invalid candidate colors")
		}
		if err := scanPalette(&packageValue.Candidate.Light, candidate, "light"); err != nil {
			return nil, err
		}
		if err := scanPalette(&packageValue.Candidate.Dark, candidate, "dark"); err != nil {
			return nil, err
		}
	}
	applyFactoryLook(baseID, packageValue)
	packageValue.ResolvedLayout = resolveFactoryLayout(baseID, packageValue)
	if err := scanWindowImages(root, folder, packageValue); err != nil {
		return nil, err
	}
	return packageValue, nil
}

func safeToolbarStylesheetPath(value string) bool {
	return len(value) > 4 && len(value) <= 128 && strings.HasSuffix(value, ".css") && text.IsASCIIIdentifierWithDots(value)
}

func scanPreview(root, folder string, document map[string]any) (*string, error) {
	raw, present := document["preview"]
	if !present {
		return nil, nil
	}
	value, ok := raw.(string)
	if !ok {
		return nil, errors.New("preview must be a string")
	}
	if value == "" || len(value) > 256 {
		return nil, errors.New("preview has invalid length")
	}
	if !resourceSafeRelative(value, resourceMaxRelativeBytes) || !containedPackageFile(root, folder, value) {
		return nil, errors.New("invalid preview")
	}
	return &value, nil
}

func scanToolbar(document map[string]any) (SkinToolbar, *float64, error) {
	raw, present := document["toolbar"]
	if !present {
		return SkinToolbar{}, nil, nil
	}
	table, ok := raw.(map[string]any)
	if !ok {
		return SkinToolbar{}, nil, errors.New("invalid toolbar")
	}
	if mode, present := table["mode"]; present {
		value, ok := mode.(string)
		if !ok || (value != "bar" && value != "image") {
			return SkinToolbar{}, nil, errors.New("invalid toolbar mode")
		}
	}
	cornerRadius, err := tomlOptionalNumber(table, "corner_radius_dip", 0, 32)
	if err != nil {
		return SkinToolbar{}, nil, errors.New("invalid toolbar")
	}
	iconCornerRadius, err := tomlOptionalNumber(table, "icon_corner_radius_dip", 0, 16)
	if err != nil {
		return SkinToolbar{}, nil, errors.New("invalid toolbar")
	}
	dark, err := scanToolbarPalette(table, "dark")
	if err != nil {
		return SkinToolbar{}, nil, err
	}
	light, err := scanToolbarPalette(table, "light")
	if err != nil {
		return SkinToolbar{}, nil, err
	}
	return SkinToolbar{CornerRadiusDip: cornerRadius, Dark: dark, Light: light}, iconCornerRadius, nil
}

func scanToolbarPalette(table map[string]any, mode string) (ToolbarPalette, error) {
	raw, present := table[mode]
	if !present {
		return ToolbarPalette{}, nil
	}
	palette, ok := raw.(map[string]any)
	if !ok {
		return ToolbarPalette{}, errors.New("invalid toolbar")
	}
	var result ToolbarPalette
	values := map[string]**string{
		"background": &result.Background,
		"border":     &result.Border,
		"handle":     &result.Handle,
		"divider":    &result.Divider,
		"icon":       &result.Icon,
		"hover":      &result.Hover,
	}
	for key, target := range values {
		rawValue, present := palette[key]
		if !present {
			continue
		}
		value, ok := rawValue.(string)
		if !ok || len(value) > 80 || !safeColorText(value) {
			if len(value) > 80 {
				return ToolbarPalette{}, errors.New("toolbar color exceeds 80 bytes")
			}
			return ToolbarPalette{}, errors.New("invalid toolbar")
		}
		if normalized, ok := NormalizedColor(value); ok {
			*target = &normalized
		}
	}
	return result, nil
}

func scanAnimation(document map[string]any, schema uint8) (SkinAnimation, error) {
	if value, present := document["animation"]; !present {
		if schema == 2 {
			return SkinAnimation{
				Enter:      SkinAnimationFadeScale,
				Exit:       SkinAnimationFade,
				Selection:  SkinAnimationSpring,
				DurationMs: 180,
				StaggerMs:  14,
			}, nil
		}
		return SkinAnimation{Enter: SkinAnimationNone, Exit: SkinAnimationNone, Selection: SkinAnimationNone}, nil
	} else if schema < 2 {
		return SkinAnimation{}, errors.New("animation requires schema_version 2")
	} else {
		animation, ok := value.(map[string]any)
		if !ok {
			return SkinAnimation{}, errors.New("invalid animation")
		}
		result := SkinAnimation{
			Enter:      SkinAnimationFadeScale,
			Exit:       SkinAnimationFade,
			Selection:  SkinAnimationSpring,
			DurationMs: 180,
			StaggerMs:  14,
			Declared: SkinAnimationDeclared{
				Enter:     hasTableKey(animation, "enter"),
				Exit:      hasTableKey(animation, "exit"),
				Selection: hasTableKey(animation, "selection"),
			},
		}
		var err error
		if result.Enter, err = tomlAnimationPreset(animation, "enter", SkinAnimationFadeScale); err != nil {
			return SkinAnimation{}, err
		}
		if result.Exit, err = tomlAnimationPreset(animation, "exit", SkinAnimationFade); err != nil {
			return SkinAnimation{}, err
		}
		if result.Selection, err = tomlAnimationPreset(animation, "selection", SkinAnimationSpring); err != nil {
			return SkinAnimation{}, err
		}
		if result.DurationMs, err = tomlOptionalUint16(animation, "duration_ms", 40, 600, 180); err != nil {
			return SkinAnimation{}, err
		}
		if result.StaggerMs, err = tomlOptionalUint16(animation, "stagger_ms", 0, 80, 14); err != nil {
			return SkinAnimation{}, err
		}
		return result, nil
	}
}

func hasTableKey(table map[string]any, key string) bool {
	_, ok := table[key]
	return ok
}

func tomlAnimationPreset(table map[string]any, key string, defaultValue SkinAnimationPreset) (SkinAnimationPreset, error) {
	raw, ok := table[key]
	if !ok {
		return defaultValue, nil
	}
	value, ok := raw.(string)
	if !ok {
		return SkinAnimationNone, fmt.Errorf("invalid animation %s", key)
	}
	switch SkinAnimationPreset(value) {
	case SkinAnimationNone, SkinAnimationFade, SkinAnimationFadeScale, SkinAnimationSlideUp, SkinAnimationSpring, SkinAnimationGlow:
		return SkinAnimationPreset(value), nil
	default:
		return SkinAnimationNone, fmt.Errorf("invalid animation %s", key)
	}
}

func tomlOptionalUint16(table map[string]any, key string, min, max, defaultValue uint16) (uint16, error) {
	raw, ok := table[key]
	if !ok {
		return defaultValue, nil
	}
	value, ok := raw.(int64)
	if !ok || value < int64(min) || value > int64(max) {
		return 0, fmt.Errorf("invalid animation %s", key)
	}
	return uint16(value), nil
}

func scanPalette(target *CandidatePalette, candidate map[string]any, mode string) error {
	raw, present := candidate[mode]
	if !present {
		return nil
	}
	value, ok := raw.(map[string]any)
	if !ok {
		return errors.New("invalid candidate colors")
	}
	values := map[string]**string{
		"accent":                         &target.Accent,
		"selected":                       &target.Selected,
		"hover":                          &target.Hover,
		"surface":                        &target.Surface,
		"border":                         &target.Border,
		"text":                           &target.Text,
		"number":                         &target.Number,
		"translation":                    &target.Translation,
		"translation_pos":                &target.TranslationPos,
		"translation_separator":          &target.TranslationSeparator,
		"candidate_text":                 &target.CandidateText,
		"preedit_text":                   &target.PreeditText,
		"preedit_caret":                  &target.PreeditCaret,
		"selected_text":                  &target.SelectedText,
		"selected_number":                &target.SelectedNumber,
		"selected_translation":           &target.SelectedTranslation,
		"selected_translation_pos":       &target.SelectedTranslationPos,
		"selected_translation_separator": &target.SelectedTranslationSeparator,
		"selected_bar":                   &target.SelectedBar,
		"preedit_background":             &target.PreeditBackground,
		"preedit_divider":                &target.PreeditDivider,
		"page_arrow_divider":             &target.PageArrowDivider,
	}
	for key, targetValue := range values {
		rawValue, present := value[key]
		if !present {
			continue
		}
		color, err := scanCandidateColor(rawValue)
		if err != nil {
			return err
		}
		*targetValue = &color
	}
	for key, targetValue := range map[string]**float64{
		"backdrop_opacity":    &target.BackdropOpacity,
		"backdrop_luminosity": &target.BackdropLuminosity,
	} {
		rawValue, present := value[key]
		if !present {
			continue
		}
		var number float64
		switch rawNumber := rawValue.(type) {
		case int64:
			number = float64(rawNumber)
		case float64:
			number = rawNumber
		default:
			return errors.New("invalid candidate colors")
		}
		if math.IsNaN(number) || math.IsInf(number, 0) || number < 0 || number > 1 {
			return errors.New("invalid candidate colors")
		}
		copyValue := number
		*targetValue = &copyValue
	}
	if rawValue, present := value["show_selected_bar"]; present {
		showSelectedBar, ok := rawValue.(bool)
		if !ok {
			return errors.New("invalid candidate colors")
		}
		target.ShowSelectedBar = &showSelectedBar
	}
	if rawMenu, present := value["menu"]; present {
		menu, ok := rawMenu.(map[string]any)
		if !ok {
			return errors.New("invalid candidate colors")
		}
		palette := &CandidateMenuPalette{}
		for key, targetValue := range map[string]**string{
			"background": &palette.Background,
			"border":     &palette.Border,
			"text":       &palette.Text,
			"hover":      &palette.Hover,
		} {
			rawValue, present := menu[key]
			if !present {
				continue
			}
			color, err := scanCandidateColor(rawValue)
			if err != nil {
				return err
			}
			*targetValue = &color
		}
		target.Menu = palette
	}
	return nil
}

func scanCandidateColor(raw any) (string, error) {
	color, ok := raw.(string)
	if ok && len(color) > 80 {
		return "", errors.New("candidate color exceeds 80 bytes")
	}
	if !ok || !safeColorText(color) {
		return "", errors.New("invalid candidate colors")
	}
	return color, nil
}

func safeColorText(value string) bool {
	for index := range len(value) {
		byteValue := value[index]
		if !(byteValue >= '0' && byteValue <= '9' || byteValue >= 'a' && byteValue <= 'z' || byteValue >= 'A' && byteValue <= 'Z' || strings.ContainsRune("#(),.% -/", rune(byteValue))) {
			return false
		}
	}
	return true
}

func regularPackageFile(root, folder, relative string) bool {
	info, err := os.Stat(filepath.Join(root, folder, relative))
	return err == nil && info.Mode().IsRegular()
}

func containedPackageFile(root, folder, relative string) bool {
	packageDirectory, err := filepath.EvalSymlinks(filepath.Join(root, folder))
	if err != nil {
		return false
	}
	target, err := filepath.EvalSymlinks(filepath.Join(packageDirectory, relative))
	if err != nil {
		return false
	}
	relativeTarget, err := filepath.Rel(packageDirectory, target)
	if err != nil || relativeTarget == ".." || strings.HasPrefix(relativeTarget, ".."+string(filepath.Separator)) || filepath.IsAbs(relativeTarget) {
		return false
	}
	return true
}

func optionalManifestString(table map[string]any, key string, max int) (*string, error) {
	raw, present := table[key]
	if !present {
		return nil, nil
	}
	value, ok := raw.(string)
	if !ok {
		return nil, fmt.Errorf("%s must be a string", key)
	}
	if len(value) == 0 || len(value) > max {
		return nil, fmt.Errorf("%s has invalid length", key)
	}
	return &value, nil
}

func optionalManifestText(table map[string]any, key string, max int) (*string, error) {
	if raw, ok := table[key].(string); ok && raw == "" {
		return nil, nil
	}
	return optionalManifestString(table, key, max)
}

func requiredManifestString(table map[string]any, key string, max int) (string, error) {
	value, err := optionalManifestString(table, key, max)
	if err != nil {
		return "", err
	}
	if value == nil {
		return "", fmt.Errorf("%s must be a string", key)
	}
	return *value, nil
}

func tomlInt(value any) (uint8, bool) {
	switch value := value.(type) {
	case int64:
		return uint8(value), value >= 0 && value <= 255
	case int:
		return uint8(value), value >= 0 && value <= 255
	}
	return 0, false
}
func tomlNumberDefault(table map[string]any, key string, min, max float64) (float64, error) {
	value, ok := table[key]
	if !ok {
		return 0, nil
	}
	var number float64
	switch value := value.(type) {
	case int64:
		number = float64(value)
	case float64:
		number = value
	default:
		return 0, fmt.Errorf("invalid %s", key)
	}
	if math.IsNaN(number) || math.IsInf(number, 0) || number < min || number > max {
		return 0, fmt.Errorf("invalid %s", key)
	}
	return number, nil
}
func tomlOptionalNumber(table map[string]any, key string, min, max float64) (*float64, error) {
	if _, ok := table[key]; !ok {
		return nil, nil
	}
	value, err := tomlNumberDefault(table, key, min, max)
	return &value, err
}

func tomlOptionalEnum(table map[string]any, key string, allowed map[string]bool) (*string, error) {
	value, ok := table[key]
	if !ok {
		return nil, nil
	}
	textValue, ok := value.(string)
	if !ok || !allowed[textValue] {
		return nil, fmt.Errorf("invalid %s", key)
	}
	return &textValue, nil
}

func tomlOptionalFontFamily(table map[string]any) (*string, error) {
	value, ok := table["font_family"]
	if !ok {
		return nil, nil
	}
	textValue, ok := value.(string)
	if !ok || textValue == "" || len(textValue) > 64 {
		return nil, errors.New("invalid font_family")
	}
	for index := range len(textValue) {
		byteValue := textValue[index]
		if byteValue < 0x20 || byteValue == 0x7f || strings.ContainsRune("\"'\\,;{}<>`", rune(byteValue)) {
			return nil, errors.New("invalid font_family")
		}
	}
	return &textValue, nil
}

func tomlOptionalBool(table map[string]any, key string) (*bool, error) {
	value, ok := table[key]
	if !ok {
		return nil, nil
	}
	boolValue, ok := value.(bool)
	if !ok {
		return nil, fmt.Errorf("invalid %s", key)
	}
	return &boolValue, nil
}

func tomlOptionalUint8(table map[string]any, key string, min, max uint8) (*uint8, error) {
	value, ok := table[key]
	if !ok {
		return nil, nil
	}
	integer, ok := value.(int64)
	if !ok || integer < int64(min) || integer > int64(max) {
		return nil, fmt.Errorf("invalid %s", key)
	}
	converted := uint8(integer)
	return &converted, nil
}

func tomlEnumArray(table map[string]any, key string, allowed map[string]bool) ([]string, error) {
	raw, ok := table[key].([]interface{})
	if !ok || len(raw) == 0 {
		return nil, fmt.Errorf("invalid %s", key)
	}
	values := make([]string, 0, len(raw))
	seen := map[string]bool{}
	for _, element := range raw {
		value, ok := element.(string)
		if !ok {
			return nil, fmt.Errorf("invalid %s", key)
		}
		if !allowed[value] || seen[value] {
			return nil, fmt.Errorf("invalid %s", key)
		}
		seen[value] = true
		values = append(values, value)
	}
	return values, nil
}
