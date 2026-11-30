package svc

import (
	"msime/core/account"
	"msime/core/base/sjson"
	"msime/core/wire"
)

const communityModerationRequestLimit = 64 * 1024

func init() { addArea("community_moderation", communityModerationRegister) }

type communityModerationEnvelope struct {
	Operation string `json:"operation"`
}

type communityModerationReport struct {
	sjson.DenyUnknownFields
	Operation string `json:"operation"`
	Kind      string `json:"kind"`
	ItemID    string `json:"item_id"`
	Reason    string `json:"reason"`
	Detail    string `json:"detail"`
}

type communityModerationError struct {
	sjson.DenyUnknownFields
	Operation string `json:"operation"`
	Status    uint16 `json:"status"`
	Body      string `json:"body"`
}

func communityModerationRegister(c *wire.Core, _ *Deps) {
	Handle(c, Spec{
		Name:  "community_moderation",
		Shape: wire.ShapeBuf,
		Args:  []wire.Arg{{Name: "request", Enc: wire.EncJSON}},
	}, communityModeration)
}

func communityModeration(r *Request) []byte {
	if len(r.Params) == 0 || len(r.Params) > communityModerationRequestLimit {
		return Err("invalid request buffer", nil)
	}
	var envelope communityModerationEnvelope
	if err := sjson.Unmarshal(r.Params, &envelope); err != nil {
		return Err("invalid request document", nil)
	}
	switch envelope.Operation {
	case "reasons":
		var request struct {
			sjson.DenyUnknownFields
			Operation string `json:"operation"`
		}
		if err := sjson.Unmarshal(r.Params, &request); err != nil {
			return Err("invalid request document", nil)
		}
		return OK(account.CommunityReportReasons())
	case "report":
		return communityModerationReportCall(r.Params)
	case "error":
		return communityModerationErrorCall(r.Params)
	default:
		return Err("invalid request document", nil)
	}
}

func communityModerationReportCall(params []byte) []byte {
	var request communityModerationReport
	if err := sjson.Unmarshal(params, &request); err != nil {
		return Err("invalid request document", nil)
	}
	body, err := account.NewCommunityReport(request.Kind, request.ItemID, request.Reason, request.Detail)
	if err != nil {
		return Err("community_invalid", nil)
	}
	return OK(map[string]any{
		"method": "POST",
		"path":   account.CommunityReportPath,
		"body":   body,
	})
}

func communityModerationErrorCall(params []byte) []byte {
	var request communityModerationError
	if err := sjson.Unmarshal(params, &request); err != nil {
		return Err("invalid request document", nil)
	}
	var members map[string]any
	if err := sjson.Unmarshal(params, &members); err != nil {
		return Err("invalid request document", nil)
	}
	if _, ok := members["status"]; !ok {
		return Err("invalid request document", nil)
	}
	failure := account.ErrorFromHTTPResponse(request.Status, []byte(request.Body))
	return OK(map[string]any{
		"code":    failure.Code(),
		"message": failure.ModerationMessage(),
		"retry":   failure == account.ScreeningUnavailable || failure == account.RateLimited || failure == account.Unavailable,
	})
}
