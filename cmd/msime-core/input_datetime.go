//go:build !android

package main

import (
	"context"
	"encoding/json"

	"msime/core/base/sjson"
	"msime/core/input/datetime"
	"msime/core/wire"
)

func registerDateTimeMethods(core *wire.Core) {
	core.Handle(wire.Method{Name: "input_datetime_query"}, func(_ context.Context, params json.RawMessage) (any, error) {
		var request struct {
			sjson.DenyUnknownFields
			Keyword string                  `json:"keyword"`
			Date    *datetime.LocalDateTime `json:"date"`
			Limit   *int                    `json:"limit"`
		}
		if sjson.Unmarshal(params, &request) != nil || request.Date == nil {
			return nil, wire.Fail("input_invalid", nil)
		}
		if !request.Date.Valid() {
			return nil, wire.Fail("input_invalid", nil)
		}
		limit := datetime.ResultLimit
		if request.Limit != nil {
			limit = *request.Limit
		}
		results, ok := datetime.Query(request.Keyword, *request.Date, limit)
		if !ok {
			return []datetime.Result{}, nil
		}
		return results, nil
	})
}
