package svc

import (
	"msime/core/base/sjson"
	"msime/core/providers/skin"
	"msime/core/wire"
)

const aiSkinPlanRequestLimit = 12 * 1024 * 1024

func init() { addArea("ai_skin_plan", aiSkinPlanRegister) }

func aiSkinPlanRegister(c *wire.Core, _ *Deps) {
	Handle(c, Spec{Name: "ai_skin_plan", Shape: wire.ShapeBuf, Args: []wire.Arg{{Name: "request", Enc: wire.EncJSON}}}, aiSkinPlan)
}

func aiSkinPlan(r *Request) []byte {
	if len(r.Params) > aiSkinPlanRequestLimit {
		return Err("ai_skin_invalid", nil)
	}
	var operation struct {
		Operation string `json:"operation"`
	}
	// 先单独读取操作字段，让每个操作分别执行自己的字段校验。
	if err := sjson.Unmarshal(r.Params, &operation); err != nil {
		return Err("ai_skin_invalid", nil)
	}
	switch operation.Operation {
	case "compose":
		var request struct {
			_         sjson.DenyUnknownFields
			Operation string `json:"operation"`
			Prompt    string `json:"prompt"`
			Model     string `json:"model"`
		}
		if err := sjson.Unmarshal(r.Params, &request); err != nil || request.Operation != "compose" {
			return Err("ai_skin_invalid", nil)
		}
		value, ok := skin.ComposeRequest(request.Prompt, request.Model)
		if !ok {
			return Err("ai_skin_invalid", nil)
		}
		return OK(value)
	case "parse":
		var request struct {
			_         sjson.DenyUnknownFields
			Operation string `json:"operation"`
			Text      string `json:"text"`
		}
		if err := sjson.Unmarshal(r.Params, &request); err != nil || request.Operation != "parse" {
			return Err("ai_skin_invalid", nil)
		}
		plans, ok := skin.ParsePlans([]byte(request.Text))
		if !ok {
			return Err("ai_skin_response", nil)
		}
		return OK(plans)
	case "artwork":
		var request struct {
			_         sjson.DenyUnknownFields
			Operation string             `json:"operation"`
			Artwork   skin.AiSkinArtwork `json:"artwork"`
		}
		if err := sjson.Unmarshal(r.Params, &request); err != nil || request.Operation != "artwork" {
			return Err("ai_skin_invalid", nil)
		}
		if !skin.ValidateArtwork(request.Artwork) {
			return Err("ai_skin_response", nil)
		}
		return OK(map[string]bool{"valid": true})
	default:
		return Err("ai_skin_invalid", nil)
	}
}
