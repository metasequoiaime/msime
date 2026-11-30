package catalog

import (
	"math"
	"strings"
)

// ToolbarImageButtonSlot 是宿主绘制的按钮与命中区。
type ToolbarImageButtonSlot struct {
	Key         string  `json:"key"`
	XDip        float64 `json:"xDip"`
	YDip        float64 `json:"yDip"`
	WidthDip    float64 `json:"widthDip"`
	HeightDip   float64 `json:"heightDip"`
	IconSizeDip float64 `json:"iconSizeDip"`
	Background  *string `json:"background"`
	Image       *string `json:"image"`
}

// ToolbarImageLayout 是图片工具栏的绘制尺寸和按钮位置。
type ToolbarImageLayout struct {
	WidthDip  float64                  `json:"widthDip"`
	HeightDip float64                  `json:"heightDip"`
	Buttons   []ToolbarImageButtonSlot `json:"buttons"`
}

// MaxImageToolbarButtons 是宿主请求支持的按钮数。
const MaxImageToolbarButtons = 7

var toolbarButtonStates = map[string]map[string]bool{
	"status":        {"cn": true, "en": true, "ja": true, "caps": true, "en-candidate": true},
	"fullwidth":     {"full": true, "half": true},
	"punctuation":   {"cn": true, "en": true},
	"character_set": {"simplified": true, "traditional": true},
	"emoji":         {}, "screen_keyboard": {}, "settings": {},
}

// CheckedLayout 校验缓存的图片工具栏，并对宿主当前显示的按钮求布局。
func (toolbar SkinToolbarImage) CheckedLayout(shown [][2]string) (ToolbarImageLayout, bool) {
	if !validSkinToolbarImage(toolbar) {
		return ToolbarImageLayout{}, false
	}
	return layoutSkinToolbarImage(toolbar, shown), true
}

func validSkinToolbarImage(toolbar SkinToolbarImage) bool {
	if !validSkinToolbarImagePath(toolbar.Image) || !positiveFinite(toolbar.ImageWidthDip, 2000) || !positiveFinite(toolbar.ImageHeightDip, 2000) || !validSkinToolbarLook(toolbar.ButtonDefaults) {
		return false
	}
	if toolbar.ButtonFlow != nil && (!boundedSkinToolbar(toolbar.ButtonFlow.XDip, 2000, false) || !boundedSkinToolbar(toolbar.ButtonFlow.YDip, 2000, false) || !boundedSkinToolbar(toolbar.ButtonFlow.GapDip, 500, false) || (toolbar.ButtonFlow.Direction != ToolbarFlowHorizontal && toolbar.ButtonFlow.Direction != ToolbarFlowVertical)) {
		return false
	}
	if len(toolbar.Buttons) > len(toolbarButtonStates) {
		return false
	}
	for key, button := range toolbar.Buttons {
		states, ok := toolbarButtonStates[key]
		if !ok || !validSkinToolbarLook(button.Look) || !optionalSkinToolbarCoord(button.XDip, 2000) || !optionalSkinToolbarCoord(button.YDip, 2000) || !validSkinToolbarImagePtr(button.Image) {
			return false
		}
		for state, image := range button.Images {
			if !states[state] || !validSkinToolbarImagePath(image) {
				return false
			}
		}
	}
	return true
}

func validSkinToolbarLook(look SkinToolbarButtonLook) bool {
	return optionalSkinToolbarPositive(look.WidthDip, 500) && optionalSkinToolbarPositive(look.HeightDip, 500) && optionalSkinToolbarPositive(look.IconSizeDip, 500) && validSkinToolbarImagePtr(look.Background)
}

func validSkinToolbarImagePtr(value *string) bool {
	return value == nil || validSkinToolbarImagePath(*value)
}

func validSkinToolbarImagePath(value string) bool {
	if !resourceSafeRelative(value, resourceMaxRelativeBytes) {
		return false
	}
	switch resourceASCIILower(value[strings.LastIndexByte(value, '.')+1:]) {
	case "png", "apng", "gif", "webp":
		return true
	default:
		return false
	}
}

func optionalSkinToolbarPositive(value *float64, max float64) bool {
	return value == nil || positiveFinite(*value, max)
}

func optionalSkinToolbarCoord(value *float64, max float64) bool {
	return value == nil || boundedSkinToolbar(*value, max, false)
}

func positiveFinite(value, max float64) bool { return boundedSkinToolbar(value, max, true) }

func boundedSkinToolbar(value, max float64, positive bool) bool {
	return !math.IsNaN(value) && !math.IsInf(value, 0) && value >= 0 && value <= max && (!positive || value > 0)
}

func layoutSkinToolbarImage(toolbar SkinToolbarImage, shown [][2]string) ToolbarImageLayout {
	output := ToolbarImageLayout{WidthDip: toolbar.ImageWidthDip, HeightDip: toolbar.ImageHeightDip}
	x, y := 0.0, 0.0
	if toolbar.ButtonFlow != nil {
		x, y = toolbar.ButtonFlow.XDip, toolbar.ButtonFlow.YDip
	}
	seen := map[string]bool{}
	for _, item := range shown {
		key, state := item[0], item[1]
		_, known := toolbarButtonStates[key]
		if !known || seen[key] {
			continue
		}
		seen[key] = true
		button := toolbar.Buttons[key]
		if button.Visible != nil && !*button.Visible {
			continue
		}
		width := skinToolbarLookValue(button.Look.WidthDip, toolbar.ButtonDefaults.WidthDip, 26)
		height := skinToolbarLookValue(button.Look.HeightDip, toolbar.ButtonDefaults.HeightDip, 26)
		buttonX, buttonY, fixed := 0.0, 0.0, button.XDip != nil && button.YDip != nil
		if fixed {
			buttonX, buttonY = *button.XDip, *button.YDip
		} else if toolbar.ButtonFlow != nil {
			buttonX, buttonY = x, y
			if toolbar.ButtonFlow.Direction == ToolbarFlowHorizontal {
				x += width + toolbar.ButtonFlow.GapDip
			} else {
				y += height + toolbar.ButtonFlow.GapDip
			}
		} else {
			continue
		}
		output.WidthDip = max(output.WidthDip, buttonX+width)
		output.HeightDip = max(output.HeightDip, buttonY+height)
		icon := skinToolbarLookValue(button.Look.IconSizeDip, toolbar.ButtonDefaults.IconSizeDip, min(width, height)*0.82)
		background := button.Look.Background
		if background == nil {
			background = toolbar.ButtonDefaults.Background
		}
		image := button.Image
		if stateImage, declared := button.Images[state]; declared {
			image = &stateImage
		}
		output.Buttons = append(output.Buttons, ToolbarImageButtonSlot{Key: key, XDip: buttonX, YDip: buttonY, WidthDip: width, HeightDip: height, IconSizeDip: icon, Background: background, Image: image})
	}
	return output
}

func skinToolbarLookValue(value, fallback *float64, defaultValue float64) float64 {
	if value != nil {
		return *value
	}
	if fallback != nil {
		return *fallback
	}
	return defaultValue
}
