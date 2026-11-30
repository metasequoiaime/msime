package svc

import (
	_ "embed"
	"encoding/json"

	"msime/core/base/sjson"
	"msime/core/prefs"
	"msime/core/theme"
	"msime/core/wire"
)

const keyboardSkinDesignRequestLimit = 1 << 20

//go:embed data/keyboard-skin-presets.json
var keyboardSkinDesignCatalogJSON []byte

type keyboardSkinDesignCatalog struct {
	Default     prefs.TouchKeyboardSkinDesign `json:"default"`
	Templates   []keyboardSkinTemplate        `json:"templates"`
	Backgrounds []keyboardSkinBackground      `json:"backgrounds"`
}

type keyboardSkinTemplate struct {
	Title  string                        `json:"title"`
	Design prefs.TouchKeyboardSkinDesign `json:"design"`
}

type keyboardSkinBackground struct {
	Title            string  `json:"title"`
	Start            uint32  `json:"start"`
	End              *uint32 `json:"end"`
	KeyBackground    uint32  `json:"keyBackground"`
	KeyForeground    uint32  `json:"keyForeground"`
	Accent           uint32  `json:"accent"`
	ActionBackground uint32  `json:"actionBackground"`
}

var keyboardSkinDesignCatalogValue = func() keyboardSkinDesignCatalog {
	var catalog keyboardSkinDesignCatalog
	if err := json.Unmarshal(keyboardSkinDesignCatalogJSON, &catalog); err != nil {
		panic("embedded keyboard skin catalog is invalid: " + err.Error())
	}
	return catalog
}()

func init() { addArea("keyboard_skin_design", keyboardSkinDesignRegister) }

func keyboardSkinDesignRegister(c *wire.Core, _ *Deps) {
	Handle(c, Spec{
		Name:  "keyboard_skin_design",
		Shape: wire.ShapeBuf,
		Args:  []wire.Arg{{Name: "request", Enc: wire.EncJSON}},
	}, keyboardSkinDesign)
}

type keyboardSkinOperation struct {
	Operation string `json:"operation"`
}

func keyboardSkinDesign(r *Request) []byte {
	if len(r.Params) == 0 || len(r.Params) > keyboardSkinDesignRequestLimit {
		return Err("keyboard_skin_invalid", nil)
	}
	var operation keyboardSkinOperation
	if err := sjson.Unmarshal(r.Params, &operation); err != nil {
		return Err("keyboard_skin_invalid", nil)
	}
	switch operation.Operation {
	case "catalog":
		var request struct {
			sjson.DenyUnknownFields
			Operation string `json:"operation"`
		}
		if sjson.Unmarshal(r.Params, &request) != nil || request.Operation != operation.Operation {
			return Err("keyboard_skin_invalid", nil)
		}
		return OK(keyboardSkinDesignCatalogValue)
	case "reset":
		var request struct {
			sjson.DenyUnknownFields
			Operation string `json:"operation"`
		}
		if sjson.Unmarshal(r.Params, &request) != nil || request.Operation != operation.Operation {
			return Err("keyboard_skin_invalid", nil)
		}
		return keyboardSkinDesignValue(prefs.DefaultTouchKeyboardSkinDesign())
	case "template":
		var request struct {
			sjson.DenyUnknownFields
			Operation string `json:"operation"`
			Index     uint   `json:"index"`
		}
		if sjson.Unmarshal(r.Params, &request) != nil || request.Operation != operation.Operation || int(request.Index) >= len(keyboardSkinDesignCatalogValue.Templates) {
			return Err("keyboard_skin_invalid", nil)
		}
		return keyboardSkinDesignValue(keyboardSkinDesignCatalogValue.Templates[request.Index].Design)
	case "background":
		var request struct {
			sjson.DenyUnknownFields
			Operation string                         `json:"operation"`
			Index     uint                           `json:"index"`
			Design    *prefs.TouchKeyboardSkinDesign `json:"design"`
		}
		if sjson.Unmarshal(r.Params, &request) != nil || request.Operation != operation.Operation || request.Design == nil || int(request.Index) >= len(keyboardSkinDesignCatalogValue.Backgrounds) || !request.Design.Validate() {
			return Err("keyboard_skin_invalid", nil)
		}
		background := keyboardSkinDesignCatalogValue.Backgrounds[request.Index]
		design := *request.Design
		design.Background = background.Start
		design.GradientEnd = background.End
		design.Photo = nil
		design.KeyBackground = background.KeyBackground
		design.KeyForeground = background.KeyForeground
		design.Accent = background.Accent
		design.ActionBackground = background.ActionBackground
		return keyboardSkinDesignValue(design)
	case "optimize_contrast":
		var request struct {
			sjson.DenyUnknownFields
			Operation string                         `json:"operation"`
			Design    *prefs.TouchKeyboardSkinDesign `json:"design"`
		}
		if sjson.Unmarshal(r.Params, &request) != nil || request.Operation != operation.Operation || request.Design == nil || !request.Design.Validate() {
			return Err("keyboard_skin_invalid", nil)
		}
		design := *request.Design
		black := keyboardSkinContrast(0, design.Background)
		if value := keyboardSkinContrast(0, design.KeyBackground); value < black {
			black = value
		}
		white := keyboardSkinContrast(0xFFFFFF, design.Background)
		if value := keyboardSkinContrast(0xFFFFFF, design.KeyBackground); value < white {
			white = value
		}
		design.KeyForeground = theme.ReadableText(design.KeyBackground)
		if black >= white {
			design.Accent = 0
		} else {
			design.Accent = 0xFFFFFF
		}
		return keyboardSkinDesignValue(design)
	default:
		return Err("keyboard_skin_invalid", nil)
	}
}

func keyboardSkinDesignValue(design prefs.TouchKeyboardSkinDesign) []byte {
	if !design.Validate() {
		return Err("keyboard_skin_invalid", nil)
	}
	return OK(design)
}

func keyboardSkinContrast(first, second uint32) float64 {
	a := theme.Luminance(first)
	b := theme.Luminance(second)
	return (max(a, b) + 0.05) / (min(a, b) + 0.05)
}
