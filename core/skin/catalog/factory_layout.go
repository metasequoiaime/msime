package catalog

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"
)

// factoryLayoutsJSON 由共享 Rust 出厂版式清单生成。
// 它必须与 packages/web-engine/tools/factory-layouts.json 的源镜像保持同步。
//
//go:embed factory-layouts.json
var factoryLayoutsJSON []byte

var factoryLayouts = loadFactoryLayouts()

func loadFactoryLayouts() map[string]ResolvedSkinLayout {
	var layouts map[string]ResolvedSkinLayout
	if err := json.Unmarshal(factoryLayoutsJSON, &layouts); err != nil {
		panic(fmt.Sprintf("invalid embedded factory skin layouts: %v", err))
	}
	return layouts
}

func resolveFactoryLayout(base string, packageValue *SkinSummary) *ResolvedSkinLayout {
	factory, ok := factoryLayouts[base]
	if !ok {
		return nil
	}
	resolved := cloneResolvedLayout(factory)
	resolved.Geometry = overlayGeometry(resolved.Geometry, packageValue.Geometry)
	resolved.Horizontal = overlayGeometry(resolved.Horizontal, packageValue.Geometry)
	resolved.Horizontal = overlayGeometry(resolved.Horizontal, packageValue.Horizontal)
	resolved.Vertical = overlayGeometry(resolved.Vertical, packageValue.Geometry)
	resolved.Vertical = overlayGeometry(resolved.Vertical, packageValue.Vertical)
	if packageValue.CornerRadiusDip != nil {
		resolved.CornerRadiusDip = *packageValue.CornerRadiusDip
	}
	if packageValue.BorderWidthDip != nil {
		resolved.BorderWidthDip = *packageValue.BorderWidthDip
	}
	if packageValue.ItemCornerRadiusDip != nil {
		resolved.ItemCornerRadiusDip = *packageValue.ItemCornerRadiusDip
	}
	if packageValue.Shadow != nil {
		resolved.Shadow = cloneString(packageValue.Shadow)
	}
	if packageValue.PageArrows != nil {
		resolved.PageArrows = *packageValue.PageArrows
	}
	if packageValue.FitContent != nil {
		resolved.FitContent = *packageValue.FitContent
	}
	if packageValue.ExpandPanel != nil {
		resolved.ExpandPanel = *packageValue.ExpandPanel
	}
	if packageValue.ExpandRows != nil {
		resolved.ExpandRows = *packageValue.ExpandRows
	}
	return &resolved
}

func cloneResolvedLayout(value ResolvedSkinLayout) ResolvedSkinLayout {
	value.Shadow = cloneString(value.Shadow)
	value.Geometry = cloneGeometry(value.Geometry)
	value.Horizontal = cloneGeometry(value.Horizontal)
	value.Vertical = cloneGeometry(value.Vertical)
	return value
}

func cloneString(value *string) *string {
	if value == nil {
		return nil
	}
	copyValue := *value
	return &copyValue
}

func cloneFloat(value *float64) *float64 {
	if value == nil {
		return nil
	}
	copyValue := *value
	return &copyValue
}

func cloneBool(value *bool) *bool {
	if value == nil {
		return nil
	}
	copyValue := *value
	return &copyValue
}

func cloneLength(value *SkinLength) *SkinLength {
	if value == nil {
		return nil
	}
	copyValue := *value
	return &copyValue
}

func cloneInsets(value *SkinInsets) *SkinInsets {
	if value == nil {
		return nil
	}
	copyValue := *value
	return &copyValue
}

func cloneGeometry(value SkinGeometry) SkinGeometry {
	value.Padding = cloneLength(value.Padding)
	value.ItemGap = cloneLength(value.ItemGap)
	value.ItemExtraHeight = cloneLength(value.ItemExtraHeight)
	value.NumberInset = cloneLength(value.NumberInset)
	value.ItemPaddingRight = cloneLength(value.ItemPaddingRight)
	value.ItemMinWidth = cloneLength(value.ItemMinWidth)
	value.NumberGap = cloneLength(value.NumberGap)
	value.NumberScale = cloneFloat(value.NumberScale)
	value.SelectedBarWidth = cloneLength(value.SelectedBarWidth)
	value.SelectedBarHeightEm = cloneFloat(value.SelectedBarHeightEm)
	value.SelectedBarInside = cloneBool(value.SelectedBarInside)
	value.ItemCornersFollowCard = cloneBool(value.ItemCornersFollowCard)
	value.JustifyRows = cloneBool(value.JustifyRows)
	value.TrimHiddenPreeditGap = cloneBool(value.TrimHiddenPreeditGap)
	value.PageArrowStyle = cloneString(value.PageArrowStyle)
	value.PreeditMarginDip = cloneInsets(value.PreeditMarginDip)
	return value
}

func overlayGeometry(base, layer SkinGeometry) SkinGeometry {
	base = cloneGeometry(base)
	if layer.Padding != nil {
		base.Padding = cloneLength(layer.Padding)
	}
	if layer.ItemGap != nil {
		base.ItemGap = cloneLength(layer.ItemGap)
	}
	if layer.ItemExtraHeight != nil {
		base.ItemExtraHeight = cloneLength(layer.ItemExtraHeight)
	}
	if layer.NumberInset != nil {
		base.NumberInset = cloneLength(layer.NumberInset)
	}
	if layer.ItemPaddingRight != nil {
		base.ItemPaddingRight = cloneLength(layer.ItemPaddingRight)
	}
	if layer.ItemMinWidth != nil {
		base.ItemMinWidth = cloneLength(layer.ItemMinWidth)
	}
	if layer.NumberGap != nil {
		base.NumberGap = cloneLength(layer.NumberGap)
	}
	if layer.NumberScale != nil {
		base.NumberScale = cloneFloat(layer.NumberScale)
	}
	if layer.SelectedBarWidth != nil {
		base.SelectedBarWidth = cloneLength(layer.SelectedBarWidth)
	}
	if layer.SelectedBarHeightEm != nil {
		base.SelectedBarHeightEm = cloneFloat(layer.SelectedBarHeightEm)
	}
	if layer.SelectedBarInside != nil {
		base.SelectedBarInside = cloneBool(layer.SelectedBarInside)
	}
	if layer.ItemCornersFollowCard != nil {
		base.ItemCornersFollowCard = cloneBool(layer.ItemCornersFollowCard)
	}
	if layer.JustifyRows != nil {
		base.JustifyRows = cloneBool(layer.JustifyRows)
	}
	if layer.TrimHiddenPreeditGap != nil {
		base.TrimHiddenPreeditGap = cloneBool(layer.TrimHiddenPreeditGap)
	}
	if layer.PageArrowStyle != nil {
		base.PageArrowStyle = cloneString(layer.PageArrowStyle)
	}
	if layer.PreeditMarginDip != nil {
		base.PreeditMarginDip = cloneInsets(layer.PreeditMarginDip)
	}
	return base
}

func scanGeometry(table map[string]any) (SkinGeometry, error) {
	var geometry SkinGeometry
	var err error
	if geometry.Padding, err = tomlOptionalLength(table, "padding", 64, 4); err != nil {
		return SkinGeometry{}, err
	}
	if geometry.ItemGap, err = tomlOptionalLength(table, "item_gap", 64, 4); err != nil {
		return SkinGeometry{}, err
	}
	if geometry.ItemExtraHeight, err = tomlOptionalLength(table, "item_extra_height", 64, 4); err != nil {
		return SkinGeometry{}, err
	}
	if geometry.NumberInset, err = tomlOptionalLength(table, "number_inset", 64, 4); err != nil {
		return SkinGeometry{}, err
	}
	if geometry.ItemPaddingRight, err = tomlOptionalLength(table, "item_padding_right", 64, 4); err != nil {
		return SkinGeometry{}, err
	}
	if geometry.ItemMinWidth, err = tomlOptionalLength(table, "item_min_width", 500, 40); err != nil {
		return SkinGeometry{}, err
	}
	if geometry.NumberGap, err = tomlOptionalLength(table, "number_gap", 64, 4); err != nil {
		return SkinGeometry{}, err
	}
	if geometry.NumberScale, err = tomlOptionalNumberPointer(table, "number_scale", 0, 2); err != nil {
		return SkinGeometry{}, err
	}
	if geometry.SelectedBarWidth, err = tomlOptionalLength(table, "selected_bar_width", 16, 1); err != nil {
		return SkinGeometry{}, err
	}
	if geometry.SelectedBarHeightEm, err = tomlOptionalNumberPointer(table, "selected_bar_height_em", 0, 2); err != nil {
		return SkinGeometry{}, err
	}
	if geometry.SelectedBarInside, err = tomlOptionalBool(table, "selected_bar_inside"); err != nil {
		return SkinGeometry{}, err
	}
	if geometry.ItemCornersFollowCard, err = tomlOptionalBool(table, "item_corners_follow_card"); err != nil {
		return SkinGeometry{}, err
	}
	if geometry.JustifyRows, err = tomlOptionalBool(table, "justify_rows"); err != nil {
		return SkinGeometry{}, err
	}
	if geometry.TrimHiddenPreeditGap, err = tomlOptionalBool(table, "trim_hidden_preedit_gap"); err != nil {
		return SkinGeometry{}, err
	}
	if raw, ok := table["page_arrow_style"]; ok {
		value, ok := raw.(string)
		if !ok || (value != "chevron" && value != "triangle") {
			return SkinGeometry{}, errorsForSkinField("page_arrow_style")
		}
		geometry.PageArrowStyle = &value
	}
	if geometry.PreeditMarginDip, err = tomlOptionalInsets(table, "preedit_margin_dip"); err != nil {
		return SkinGeometry{}, err
	}
	return geometry, nil
}

func tomlOptionalLength(table map[string]any, key string, maxDip, maxEm float64) (*SkinLength, error) {
	raw, ok := table[key]
	if !ok {
		return nil, nil
	}
	if textValue, ok := raw.(string); ok {
		if !strings.HasSuffix(textValue, "em") {
			return nil, errorsForSkinField(key)
		}
		number, err := strconv.ParseFloat(strings.TrimSuffix(textValue, "em"), 64)
		if err != nil || math.IsNaN(number) || math.IsInf(number, 0) || number < 0 || number > maxEm {
			return nil, errorsForSkinField(key)
		}
		return &SkinLength{Value: number, Em: true}, nil
	}
	number, ok := tomlFiniteNumber(raw)
	if !ok || number < 0 || number > maxDip {
		return nil, errorsForSkinField(key)
	}
	return &SkinLength{Value: number}, nil
}

func tomlOptionalNumberPointer(table map[string]any, key string, min, max float64) (*float64, error) {
	raw, ok := table[key]
	if !ok {
		return nil, nil
	}
	number, ok := tomlFiniteNumber(raw)
	if !ok || number < min || number > max {
		return nil, errorsForSkinField(key)
	}
	return &number, nil
}

func tomlOptionalInsets(table map[string]any, key string) (*SkinInsets, error) {
	numbers, err := tomlOptionalBoxValues(table, key)
	if err != nil || numbers == nil {
		return nil, err
	}
	top := numbers[0]
	right, bottom, left := top, top, top
	if len(numbers) >= 2 {
		right, left = numbers[1], numbers[1]
	}
	if len(numbers) == 4 {
		bottom, left = numbers[2], numbers[3]
	}
	return &SkinInsets{Top: top, Right: right, Bottom: bottom, Left: left}, nil
}

func tomlOptionalBoxValues(table map[string]any, key string) ([]float64, error) {
	raw, ok := table[key]
	if !ok {
		return nil, nil
	}
	values, ok := raw.([]any)
	if !ok || (len(values) != 1 && len(values) != 2 && len(values) != 4) {
		return nil, errorsForSkinField(key)
	}
	numbers := make([]float64, len(values))
	for index, value := range values {
		number, ok := tomlFiniteNumber(value)
		if !ok || number < 0 || number > 500 {
			return nil, errorsForSkinField(key)
		}
		numbers[index] = number
	}
	return numbers, nil
}

func tomlFiniteNumber(value any) (float64, bool) {
	var number float64
	switch value := value.(type) {
	case int64:
		number = float64(value)
	case float64:
		number = value
	default:
		return 0, false
	}
	return number, !math.IsNaN(number) && !math.IsInf(number, 0)
}

func errorsForSkinField(key string) error { return fmt.Errorf("invalid %s", key) }
