package catalog

import (
	"errors"
	"fmt"
	"path"
	"strings"
)

const canvasRendererNotice = "canvas textures require host renderer support; when not drawn, the candidate card uses the opaque canvas look instead"

func scanCanvasWindow(root, folder string, window map[string]any, summary *SkinSummary) error {
	if !summary.Canvas {
		var ignored []string
		for _, key := range []string{"border_image", "content_insets_dip", "line_gap_dip", "outer_insets_dip", "decorations"} {
			if hasTableKey(window, key) {
				ignored = append(ignored, "candidate_window."+key)
			}
		}
		if len(ignored) > 0 {
			summary.Notices = append(summary.Notices, strings.Join(ignored, ", ")+` only apply with base = "canvas" and schema_version = 2; ignored`)
		}
		return nil
	}
	var err error
	if raw, present := window["border_image"]; present {
		summary.BorderImage, err = scanBorderImage(root, folder, raw)
		if err != nil {
			return err
		}
	}
	summary.ContentInsetsDip, err = scanCanvasInsets(window, "content_insets_dip", 200)
	if err != nil {
		return err
	}
	summary.LineGapDip, err = tomlOptionalNumber(window, "line_gap_dip", 0, 100)
	if err != nil {
		return err
	}
	summary.OuterInsetsDip, err = scanCanvasInsets(window, "outer_insets_dip", 500)
	if err != nil {
		return err
	}
	if raw, present := window["decorations"]; present {
		summary.Decorations, err = scanFreeDecorations(root, folder, raw)
		if err != nil {
			return err
		}
	}
	if summary.BorderImage != nil || len(summary.Decorations) != 0 {
		summary.Notices = append(summary.Notices, canvasRendererNotice)
	}
	return nil
}

func scanCanvasInsets(window map[string]any, key string, maxVertical float64) (*SkinInsets, error) {
	raw, present := window[key]
	if !present {
		return nil, nil
	}
	table, ok := raw.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("invalid %s", key)
	}
	var insets SkinInsets
	for _, side := range []struct {
		name string
		max  float64
		dest *float64
	}{
		{"top", maxVertical, &insets.Top},
		{"right", 500, &insets.Right},
		{"bottom", maxVertical, &insets.Bottom},
		{"left", 500, &insets.Left},
	} {
		value, err := tomlNumberDefault(table, side.name, 0, side.max)
		if err != nil {
			return nil, fmt.Errorf("invalid %s", key)
		}
		*side.dest = value
	}
	return &insets, nil
}

func scanBorderImage(root, folder string, raw any) (*SkinBorderImage, error) {
	table, ok := raw.(map[string]any)
	if !ok {
		return nil, errors.New("invalid border_image")
	}
	source, err := requiredManifestImage(root, folder, table, "source", "invalid border_image source")
	if err != nil {
		return nil, err
	}
	lightSource, err := optionalManifestString(table, "light_source", resourceMaxRelativeBytes)
	if err != nil {
		return nil, err
	}
	if lightSource != nil && !containedAnimatableImage(root, folder, *lightSource) {
		return nil, errors.New("invalid border_image light_source")
	}
	slice, err := tomlOptionalBoxValues(table, "slice_dip")
	if err != nil {
		return nil, err
	}
	if slice == nil {
		return nil, errors.New("invalid border_image slice_dip")
	}
	stretch, err := tomlOptionalBoxValues(table, "stretch_dip")
	if err != nil {
		return nil, err
	}
	width, err := tomlOptionalBoxValues(table, "width_dip")
	if err != nil {
		return nil, err
	}
	fill, err := tomlOptionalBool(table, "fill")
	if err != nil {
		return nil, err
	}
	result := SkinBorderImage{Source: source, LightSource: lightSource, SliceDip: slice, Fill: fill == nil || *fill}
	if stretch != nil {
		result.StretchDip = &stretch
	}
	if width != nil {
		result.WidthDip = &width
	}
	return &result, nil
}

func scanFreeDecorations(root, folder string, raw any) ([]SkinFreeDecoration, error) {
	var values []any
	switch items := raw.(type) {
	case []map[string]any:
		values = make([]any, len(items))
		for i, item := range items {
			values[i] = item
		}
	case []any:
		values = items
	default:
		return nil, errors.New("invalid decorations")
	}
	if len(values) > 32 {
		return nil, errors.New("too many decorations")
	}
	result := make([]SkinFreeDecoration, 0, len(values))
	for _, item := range values {
		table, ok := item.(map[string]any)
		if !ok {
			return nil, errors.New("invalid decoration")
		}
		decoration, err := scanFreeDecoration(root, folder, table)
		if err != nil {
			return nil, err
		}
		result = append(result, decoration)
	}
	return result, nil
}

func scanFreeDecoration(root, folder string, table map[string]any) (SkinFreeDecoration, error) {
	image, err := requiredManifestImage(root, folder, table, "image", "invalid decoration image")
	if err != nil {
		return SkinFreeDecoration{}, err
	}
	decoration := SkinFreeDecoration{Image: image, Anchor: "right", ZIndex: 2}
	if raw, present := table["anchor"]; present {
		anchor, _ := raw.(string)
		switch anchor {
		case "top-left", "top-right", "bottom-left", "bottom-right", "left", "right", "top", "bottom", "center":
			decoration.Anchor = anchor
		default:
			return SkinFreeDecoration{}, errors.New("invalid decoration anchor")
		}
	}
	if raw, present := table["z_index"]; present {
		value, ok := raw.(int64)
		if !ok || value < -1000 || value > 1000 {
			return SkinFreeDecoration{}, errors.New("invalid decoration z_index")
		}
		decoration.ZIndex = int32(value)
	}
	for _, field := range []struct {
		key   string
		value *float64
	}{
		{"offset_x_dip", &decoration.OffsetXDip},
		{"offset_y_dip", &decoration.OffsetYDip},
	} {
		value, err := tomlNumberDefault(table, field.key, -2000, 2000)
		if err != nil {
			return SkinFreeDecoration{}, fmt.Errorf("invalid decoration %s", field.key)
		}
		*field.value = value
	}
	for _, field := range []struct {
		key   string
		value *float64
	}{
		{"width_dip", &decoration.WidthDip},
		{"height_dip", &decoration.HeightDip},
	} {
		value, err := tomlOptionalNumber(table, field.key, 0, 2000)
		if err != nil || (value != nil && *value <= 0) {
			return SkinFreeDecoration{}, fmt.Errorf("invalid decoration %s", field.key)
		}
		if value == nil {
			return SkinFreeDecoration{}, fmt.Errorf("missing decoration %s", field.key)
		}
		*field.value = *value
	}
	return decoration, nil
}

func requiredManifestImage(root, folder string, table map[string]any, key, invalid string) (string, error) {
	value, err := requiredManifestString(table, key, resourceMaxRelativeBytes)
	if err != nil {
		return "", err
	}
	if !containedAnimatableImage(root, folder, value) {
		return "", errors.New(invalid)
	}
	return value, nil
}

func containedAnimatableImage(root, folder, value string) bool {
	extension := path.Ext(value)
	if extension == path.Base(value) {
		return false
	}
	switch strings.ToLower(extension) {
	case ".png", ".apng", ".gif", ".webp":
		return containedImage(root, folder, value)
	default:
		return false
	}
}
