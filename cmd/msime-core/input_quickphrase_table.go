//go:build !android

package main

import (
	"context"
	"encoding/json"

	"msime/core/base/sjson"
	"msime/core/input/quickphrase"
	"msime/core/wire"
)

func registerQuickPhraseTableMethods(core *wire.Core) {
	core.Handle(wire.Method{Name: "input_quickphrase_table_merge"}, func(_ context.Context, params json.RawMessage) (any, error) {
		var request struct {
			sjson.DenyUnknownFields
			Prefix   string                  `json:"prefix"`
			Existing []quickphrase.Candidate `json:"existing"`
			Table    []quickphrase.Entry     `json:"table"`
		}
		if sjson.Unmarshal(params, &request) != nil {
			return nil, wire.Fail("input_invalid", nil)
		}
		return quickphrase.Merge(request.Prefix, request.Existing, quickphrase.UsableTable(request.Table)), nil
	})
}
