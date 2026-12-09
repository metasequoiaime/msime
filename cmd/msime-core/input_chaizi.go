//go:build !android

package main

import (
	"context"
	"encoding/json"

	"msime/core/base/sjson"
	"msime/core/input/chaizi"
	"msime/core/wire"
)

func registerChaiziMethods(core *wire.Core) {
	core.Handle(wire.Method{Name: "input_chaizi_query"}, func(_ context.Context, params json.RawMessage) (any, error) {
		var request struct {
			sjson.DenyUnknownFields
			Code              string `json:"code"`
			TraditionalOutput bool   `json:"traditional_output"`
		}
		if sjson.Unmarshal(params, &request) != nil {
			return nil, wire.Fail("input_invalid", nil)
		}
		return chaizi.Query(request.Code, request.TraditionalOutput), nil
	})
}
