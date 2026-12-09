//go:build !android

package main

import (
	"context"
	"encoding/json"

	"msime/core/base/sjson"
	"msime/core/input/quickphrase"
	"msime/core/wire"
)

func registerQuickPhraseMethods(core *wire.Core) {
	core.Handle(wire.Method{Name: "input_quickphrase_expand"}, func(_ context.Context, params json.RawMessage) (any, error) {
		var request struct {
			sjson.DenyUnknownFields
			Text string `json:"text"`
		}
		if sjson.Unmarshal(params, &request) != nil {
			return nil, wire.Fail("input_invalid", nil)
		}
		return quickphrase.Expand(request.Text), nil
	})
}
