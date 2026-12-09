//go:build !android

package main

import (
	"context"
	"encoding/json"

	"msime/core/base/sjson"
	"msime/core/input/expression"
	"msime/core/wire"
)

func registerExpressionMethods(core *wire.Core) {
	core.Handle(wire.Method{Name: "input_expression_query"}, func(_ context.Context, params json.RawMessage) (any, error) {
		var request struct {
			sjson.DenyUnknownFields
			Code string `json:"code"`
		}
		if sjson.Unmarshal(params, &request) != nil {
			return nil, wire.Fail("input_invalid", nil)
		}
		return expression.Query(request.Code), nil
	})
}
