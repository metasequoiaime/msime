package catalog

import (
	"errors"
	"fmt"
	"maps"
	"slices"
)

const inactiveImageToolbarNotice = `toolbar 的 image、buttons、button_defaults 与 button_flow 只在 mode = "image" 时生效，已忽略`

func scanToolbarImage(document map[string]any, notices *[]string) (*SkinToolbarImage, error) {
	toolbar, present := document["toolbar"].(map[string]any)
	if !present {
		return nil, nil
	}
	result := SkinToolbarImage{Buttons: make(map[string]SkinToolbarImageButton)}
	image, err := toolbarImageValue(toolbar, "image")
	if err != nil {
		return nil, err
	}
	width, err := toolbarNumber(toolbar, "image_width_dip", 2000, false)
	if err != nil {
		return nil, err
	}
	height, err := toolbarNumber(toolbar, "image_height_dip", 2000, false)
	if err != nil {
		return nil, err
	}
	if raw, exists := toolbar["buttons"]; exists {
		buttons, ok := raw.(map[string]any)
		if !ok {
			return nil, errors.New("invalid toolbar buttons")
		}
		for _, key := range slices.Sorted(maps.Keys(buttons)) {
			states, known := toolbarButtonStates[key]
			if !known {
				*notices = append(*notices, fmt.Sprintf("没有 toolbar.buttons.%s 这个按钮，已忽略", key))
				continue
			}
			button, err := scanToolbarImageButton(key, buttons[key], states, notices)
			if err != nil {
				return nil, err
			}
			result.Buttons[key] = button
		}
	}
	rawDefaults, hasDefaults := toolbar["button_defaults"]
	if hasDefaults {
		defaults, ok := rawDefaults.(map[string]any)
		if !ok {
			return nil, errors.New("invalid toolbar button_defaults")
		}
		result.ButtonDefaults, err = scanToolbarImageLook(defaults)
		if err != nil {
			return nil, err
		}
	}
	if raw, exists := toolbar["button_flow"]; exists {
		result.ButtonFlow, err = scanToolbarButtonFlow(raw)
		if err != nil {
			return nil, err
		}
	}
	if toolbar["mode"] != "image" {
		if image != nil || len(result.Buttons) != 0 || result.ButtonFlow != nil || hasDefaults {
			*notices = append(*notices, inactiveImageToolbarNotice)
		}
		return nil, nil
	}
	if image == nil || width == nil || height == nil || *width == 0 || *height == 0 {
		return nil, errors.New("toolbar image mode needs image and positive dimensions")
	}
	result.Image = *image
	result.ImageWidthDip, result.ImageHeightDip = *width, *height
	if result.ButtonFlow == nil {
		for _, key := range slices.Sorted(maps.Keys(result.Buttons)) {
			button := result.Buttons[key]
			if (button.XDip == nil) != (button.YDip == nil) {
				*notices = append(*notices, fmt.Sprintf("toolbar.buttons.%s 只写了一个坐标且没有 button_flow，这个按钮不会显示", key))
			}
		}
	}
	return &result, nil
}

func scanToolbarImageButton(key string, raw any, states map[string]bool, notices *[]string) (SkinToolbarImageButton, error) {
	table, ok := raw.(map[string]any)
	if !ok {
		return SkinToolbarImageButton{}, errors.New("invalid toolbar button")
	}
	button := SkinToolbarImageButton{Images: make(map[string]string)}
	var err error
	button.Visible, err = tomlOptionalBool(table, "visible")
	if err != nil {
		return button, errors.New("invalid toolbar visible")
	}
	if raw, exists := table["images"]; exists {
		images, ok := raw.(map[string]any)
		if !ok {
			return button, errors.New("invalid toolbar images")
		}
		if len(states) == 0 {
			return button, errors.New("toolbar button has no image states")
		}
		for _, state := range slices.Sorted(maps.Keys(images)) {
			image, err := toolbarImageValue(images, state)
			if err != nil {
				return button, err
			}
			if states[state] {
				button.Images[state] = *image
			} else {
				*notices = append(*notices, fmt.Sprintf("toolbar.buttons.%s.images 里的 %s 不是这个按钮的状态，已忽略", key, state))
			}
		}
	}
	button.XDip, err = toolbarNumber(table, "x_dip", 2000, false)
	if err != nil {
		return button, err
	}
	button.YDip, err = toolbarNumber(table, "y_dip", 2000, false)
	if err != nil {
		return button, err
	}
	button.Look, err = scanToolbarImageLook(table)
	if err != nil {
		return button, err
	}
	button.Image, err = toolbarImageValue(table, "image")
	return button, err
}

func scanToolbarImageLook(table map[string]any) (SkinToolbarButtonLook, error) {
	var look SkinToolbarButtonLook
	var err error
	look.WidthDip, err = toolbarNumber(table, "width_dip", 500, true)
	if err != nil {
		return look, err
	}
	look.HeightDip, err = toolbarNumber(table, "height_dip", 500, true)
	if err != nil {
		return look, err
	}
	look.IconSizeDip, err = toolbarNumber(table, "icon_size_dip", 500, true)
	if err != nil {
		return look, err
	}
	look.Background, err = toolbarImageValue(table, "background")
	return look, err
}

func scanToolbarButtonFlow(raw any) (*SkinToolbarButtonFlow, error) {
	table, ok := raw.(map[string]any)
	if !ok {
		return nil, errors.New("invalid toolbar button_flow")
	}
	flow := SkinToolbarButtonFlow{Direction: ToolbarFlowHorizontal}
	if raw, present := table["direction"]; present {
		direction, _ := raw.(string)
		switch ToolbarFlowDirection(direction) {
		case ToolbarFlowHorizontal, ToolbarFlowVertical:
			flow.Direction = ToolbarFlowDirection(direction)
		default:
			return nil, errors.New("invalid toolbar button_flow direction")
		}
	}
	for _, field := range []struct {
		key   string
		max   float64
		value *float64
	}{{"x_dip", 2000, &flow.XDip}, {"y_dip", 2000, &flow.YDip}, {"gap_dip", 500, &flow.GapDip}} {
		value, err := toolbarNumber(table, field.key, field.max, false)
		if err != nil {
			return nil, err
		}
		if value != nil {
			*field.value = *value
		}
	}
	return &flow, nil
}

func toolbarNumber(table map[string]any, key string, max float64, positive bool) (*float64, error) {
	value, err := tomlOptionalNumber(table, key, 0, max)
	if err != nil || (positive && value != nil && *value <= 0) {
		return nil, fmt.Errorf("invalid toolbar %s", key)
	}
	return value, nil
}

func toolbarImageValue(table map[string]any, key string) (*string, error) {
	raw, present := table[key]
	if !present {
		return nil, nil
	}
	value, ok := raw.(string)
	if !ok || !validSkinToolbarImagePath(value) {
		return nil, fmt.Errorf("invalid toolbar %s", key)
	}
	return &value, nil
}

func (toolbar SkinToolbarImage) appendImagePaths(paths []string) []string {
	paths = append(paths, toolbar.Image)
	if toolbar.ButtonDefaults.Background != nil {
		paths = append(paths, *toolbar.ButtonDefaults.Background)
	}
	for _, key := range slices.Sorted(maps.Keys(toolbar.Buttons)) {
		button := toolbar.Buttons[key]
		if button.Look.Background != nil {
			paths = append(paths, *button.Look.Background)
		}
		if button.Image != nil {
			paths = append(paths, *button.Image)
		}
		for _, state := range slices.Sorted(maps.Keys(button.Images)) {
			paths = append(paths, button.Images[state])
		}
	}
	return paths
}
