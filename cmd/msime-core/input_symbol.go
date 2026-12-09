//go:build !android

package main

import (
	"context"
	"encoding/json"

	"msime/core/base/sjson"
	"msime/core/input/symbol"
	"msime/core/wire"
)

func registerSymbolMethods(core *wire.Core) {
	core.Handle(wire.Method{Name: "input_symbol_query"}, func(_ context.Context, params json.RawMessage) (any, error) {
		var request struct {
			sjson.DenyUnknownFields
			Code string `json:"code"`
		}
		if sjson.Unmarshal(params, &request) != nil {
			return nil, wire.Fail("input_invalid", nil)
		}
		return symbol.Query(request.Code), nil
	})
}
