//go:build windows

package svc

import (
	"path/filepath"
	"strings"

	"msime/core/base/sjson"
	"msime/core/wire"
)

const windowsHandwritingRequestLimit = 262_144

type windowsHandwritingAction struct {
	_         sjson.DenyUnknownFields
	Operation string                         `json:"operation"`
	Request   windowsHandwritingPanelRequest `json:"request"`
	Model     *string                        `json:"model"`
}

type windowsHandwritingPanelRequest struct {
	Language *string             `json:"language"`
	Strokes  []handwritingStroke `json:"strokes"`
}

func init() { addArea("windows_handwriting", windowsHandwritingRegister) }

func windowsHandwritingRegister(c *wire.Core, d *Deps) {
	Handle(c, Spec{
		Name:  "windows_handwriting",
		Shape: wire.ShapeBuf,
		Args:  []wire.Arg{{Name: "request", Enc: wire.EncJSON}},
	}, func(r *Request) []byte { return windowsHandwritingCall(r, d) })
}

func windowsHandwritingCall(r *Request, d *Deps) []byte {
	if len(r.Params) == 0 || len(r.Params) > windowsHandwritingRequestLimit {
		return Err("invalid_handwriting_buffer", nil)
	}
	var action windowsHandwritingAction
	if sjson.Unmarshal(r.Params, &action) != nil {
		return Err("invalid_handwriting_request", nil)
	}
	if action.Operation != "recognize" || action.Model == nil {
		return Err("engine_unavailable", nil)
	}
	if len(*action.Model) > 4096 || strings.ContainsRune(*action.Model, '\x00') || !filepath.IsAbs(*action.Model) {
		return Err("invalid_handwriting_model", nil)
	}
	language := "zh-CN"
	if action.Request.Language != nil {
		language = *action.Request.Language
	}
	if language != "zh-CN" {
		return Err("engine_unavailable", nil)
	}
	strokes, ok := handwritingPanelStrokes(action.Request.Strokes)
	if !ok {
		return Err("invalid_stroke", nil)
	}
	if d.HandwritingEngine == nil {
		return Err("engine_unavailable", nil)
	}
	candidates, err := d.HandwritingEngine.HandwritingLocal(*action.Model, strokes)
	if err != nil {
		return Err("handwriting_unavailable", nil)
	}
	return OK(map[string]any{"candidates": candidates})
}
