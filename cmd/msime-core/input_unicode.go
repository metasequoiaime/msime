//go:build !android

package main

import (
	"context"
	"encoding/json"

	"msime/core/base/sjson"
	"msime/core/input/unicodequery"
	"msime/core/wire"
)

func registerUnicodeMethods(core *wire.Core) {
	core.Handle(wire.Method{Name: "input_unicode_query"}, func(_ context.Context, params json.RawMessage) (any, error) {
		var request struct {
			sjson.DenyUnknownFields
			Code string `json:"code"`
		}
		if sjson.Unmarshal(params, &request) != nil {
			return nil, wire.Fail("input_invalid", nil)
		}
		result, ok := unicodequery.Query(request.Code)
		if !ok {
			return []any{}, nil
		}
		return []unicodequery.Result{result}, nil
	})
}
