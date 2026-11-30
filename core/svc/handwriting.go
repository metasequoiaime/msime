package svc

import (
	"encoding/json"
	"path/filepath"
	"strings"

	"msime/core/wire"
)

const handwritingRequestLimit = 262_144

func init() { addArea("handwriting", handwritingRegister) }

type handwritingRequest struct {
	Model   string                  `json:"model"`
	Request handwritingPanelRequest `json:"request"`
}

type handwritingPanelRequest struct {
	Language string              `json:"language"`
	Strokes  []handwritingStroke `json:"strokes"`
}

func handwritingRegister(c *wire.Core, d *Deps) {
	Handle(c, Spec{Name: "handwriting", Shape: wire.ShapeBuf, Args: []wire.Arg{{Name: "request", Enc: wire.EncJSON}}}, func(r *Request) []byte {
		return handwritingRequestCall(r, d)
	})
}

func handwritingRequestCall(r *Request, d *Deps) []byte {
	if len(r.Params) > handwritingRequestLimit {
		return Err("invalid_handwriting_buffer", nil)
	}
	var request handwritingRequest
	if err := json.Unmarshal(r.Params, &request); err != nil {
		return Err("invalid_handwriting_request", nil)
	}
	if request.Request.Language == "" {
		request.Request.Language = "zh-CN"
	}
	if len(request.Model) == 0 || len(request.Model) > 4096 || strings.ContainsRune(request.Model, '\x00') || !filepath.IsAbs(request.Model) {
		return Err("invalid_handwriting_model", nil)
	}
	if request.Request.Language != "zh-CN" {
		return Err("unsupported_handwriting_language", nil)
	}
	strokes, ok := handwritingPanelStrokes(request.Request.Strokes)
	if !ok {
		return Err("invalid_stroke", nil)
	}
	if d.HandwritingEngine == nil {
		return Err("engine_unavailable", nil)
	}
	candidates, err := d.HandwritingEngine.HandwritingLocal(request.Model, strokes)
	if err != nil {
		return Err("handwriting_unavailable", nil)
	}
	return OK(map[string]any{"candidates": candidates})
}

func handwritingPanelStrokes(strokes []handwritingStroke) ([][]HandwritingPoint, bool) {
	if len(strokes) == 0 || len(strokes) > 64 {
		return nil, false
	}
	result := make([][]HandwritingPoint, len(strokes))
	for i, stroke := range strokes {
		if len(stroke.Points) == 0 || len(stroke.Points) > 4096 {
			return nil, false
		}
		result[i] = make([]HandwritingPoint, len(stroke.Points))
		for j, point := range stroke.Points {
			if !validHandwritingPoint(point) {
				return nil, false
			}
			result[i][j] = HandwritingPoint{X: point.X, Y: point.Y}
		}
	}
	return result, true
}
