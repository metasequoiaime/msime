package catalog

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
)

func scanDecorationCandidate(table map[string]any) (*SkinDecorationCandidate, error) {
	enabled, err := tomlOptionalBool(table, "candidate_overlay")
	if err != nil || enabled == nil || !*enabled {
		return nil, err
	}
	result := SkinDecorationCandidate{
		Index:          1,
		FontSizeDip:    16,
		MinFontSizeDip: 8,
		AlignH:         DecorationAlignCenter,
		AlignV:         DecorationVerticalAlignCenter,
		StripBadge:     true,
	}
	if raw, present := table["candidate_overlay_index"]; present {
		index, ok := raw.(int64)
		if !ok || index < 0 || index > 100 {
			return nil, errors.New("invalid candidate_overlay_index")
		}
		result.Index = uint8(index)
	}
	for _, field := range []struct {
		key      string
		min, max float64
		value    *float64
	}{
		{"candidate_overlay_font_size_dip", 0, 200, &result.FontSizeDip},
		{"candidate_overlay_min_font_size_dip", 0, 200, &result.MinFontSizeDip},
		{"candidate_overlay_max_width_dip", 0, 2000, &result.MaxWidthDip},
	} {
		value, err := tomlOptionalNumber(table, field.key, field.min, field.max)
		if err != nil {
			return nil, err
		}
		if value != nil {
			*field.value = *value
		}
	}
	if result.FontSizeDip == 0 || result.MinFontSizeDip == 0 {
		return nil, errors.New("invalid candidate overlay font size")
	}
	if raw, present := table["candidate_overlay_color"]; present {
		color, ok := raw.(string)
		if !ok || len(color) > 80 || !safeColorText(color) {
			return nil, errors.New("invalid candidate_overlay_color")
		}
		result.Color = color
	}
	if raw, err := optionalManifestString(table, "candidate_overlay_align_h", 16); err != nil {
		return nil, err
	} else if raw != nil {
		if err := result.AlignH.UnmarshalText([]byte(*raw)); err != nil {
			return nil, errors.New("invalid candidate_overlay_align_h")
		}
	}
	if raw, err := optionalManifestString(table, "candidate_overlay_align_v", 16); err != nil {
		return nil, err
	} else if raw != nil {
		if err := result.AlignV.UnmarshalText([]byte(*raw)); err != nil {
			return nil, errors.New("invalid candidate_overlay_align_v")
		}
	}
	result.OffsetXDip, err = tomlNumberDefault(table, "candidate_overlay_offset_x_dip", -2000, 2000)
	if err != nil {
		return nil, err
	}
	result.OffsetYDip, err = tomlNumberDefault(table, "candidate_overlay_offset_y_dip", -2000, 2000)
	if err != nil {
		return nil, err
	}
	stripBadge, err := tomlOptionalBool(table, "candidate_overlay_strip_badge")
	if err != nil {
		return nil, err
	}
	if stripBadge != nil {
		result.StripBadge = *stripBadge
	}
	result.ResolvedColor = resolveDecorationColor(result.Color)
	return &result, nil
}

func resolveDecorationColor(value string) string {
	value = strings.TrimSpace(value)
	if value == "transparent" {
		return "#00000000"
	}
	hex := strings.TrimPrefix(value, "#")
	switch len(hex) {
	case 3, 4, 6, 8:
		if _, err := strconv.ParseUint(hex, 16, 32); err == nil {
			if len(hex) <= 4 {
				expanded := make([]byte, 0, 2*len(hex))
				for i := range len(hex) {
					expanded = append(expanded, hex[i], hex[i])
				}
				hex = string(expanded)
			}
			if len(hex) == 6 {
				hex += "FF"
			}
			return "#" + strings.ToUpper(hex)
		}
	}
	open, close := strings.IndexByte(value, '('), strings.LastIndexByte(value, ')')
	if (strings.HasPrefix(value, "rgb(") || strings.HasPrefix(value, "rgba(")) && close > open {
		inner := strings.ReplaceAll(value[open+1:close], ",", " ")
		var rgb [3]uint8
		for i := range rgb {
			channel, remaining, ok := scanDecorationColorNumber(inner)
			if !ok {
				return "#FFFFFFFF"
			}
			rgb[i] = decorationColorByte(channel, 255)
			inner = remaining
		}
		alpha := uint8(255)
		if value, _, ok := scanDecorationColorNumber(inner); ok {
			alpha = decorationColorByte(value, 1)
		}
		return fmt.Sprintf("#%02X%02X%02X%02X", rgb[0], rgb[1], rgb[2], alpha)
	}
	return "#FFFFFFFF"
}

func decorationColorByte(value, upper float64) uint8 {
	return uint8(math.Round(max(0, min(value, upper)) * 255 / upper))
}

// scanDecorationColorNumber 沿用候选文字叠加的数值流解析，消费能读成有限数的最长前缀。
func scanDecorationColorNumber(value string) (float64, string, bool) {
	value = strings.TrimLeft(value, " ")
	end := strings.IndexFunc(value, func(ch rune) bool {
		return !(ch >= '0' && ch <= '9') && !strings.ContainsRune(".-eE", ch)
	})
	if end == -1 {
		end = len(value)
	}
	for ; end > 0; end-- {
		number, err := strconv.ParseFloat(value[:end], 64)
		if err == nil && !math.IsInf(number, 0) && !math.IsNaN(number) {
			return number, value[end:], true
		}
	}
	return 0, value, false
}
