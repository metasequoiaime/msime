//go:build !android

package main

import (
	"context"
	"encoding/json"

	"msime/core/base/sjson"
	inputurl "msime/core/input/url"
	"msime/core/wire"
)

type inputURLRawRequest struct {
	sjson.DenyUnknownFields
	Raw string `json:"raw"`
}

type inputURLKeyRequest struct {
	sjson.DenyUnknownFields
	Raw string `json:"raw"`
	Key uint32 `json:"key"`
}

type inputURLTextRequest struct {
	sjson.DenyUnknownFields
	Text string `json:"text"`
}

func registerURLMethods(core *wire.Core) {
	core.Handle(wire.Method{Name: "input_url_entry_keys"}, func(_ context.Context, params json.RawMessage) (any, error) {
		var request inputURLRawRequest
		if sjson.Unmarshal(params, &request) != nil {
			return nil, wire.Fail("input_invalid", nil)
		}
		return inputurl.EntryKeys(request.Raw), nil
	})
	core.Handle(wire.Method{Name: "input_url_opens"}, func(_ context.Context, params json.RawMessage) (any, error) {
		var request inputURLKeyRequest
		if sjson.Unmarshal(params, &request) != nil || request.Key > 255 {
			return nil, wire.Fail("input_invalid", nil)
		}
		return inputurl.Opens(request.Raw, byte(request.Key)), nil
	})
	core.Handle(wire.Method{Name: "input_url_wubi_continues"}, func(_ context.Context, params json.RawMessage) (any, error) {
		var request inputURLKeyRequest
		if sjson.Unmarshal(params, &request) != nil || request.Key > 255 {
			return nil, wire.Fail("input_invalid", nil)
		}
		return inputurl.WubiContinues(request.Raw, byte(request.Key)), nil
	})
	core.Handle(wire.Method{Name: "input_url_accepts"}, func(_ context.Context, params json.RawMessage) (any, error) {
		var request struct {
			sjson.DenyUnknownFields
			Key uint32 `json:"key"`
		}
		if sjson.Unmarshal(params, &request) != nil || request.Key > 255 {
			return nil, wire.Fail("input_invalid", nil)
		}
		return inputurl.Accepts(byte(request.Key)), nil
	})
	core.Handle(wire.Method{Name: "input_url_scheme_completions"}, func(_ context.Context, params json.RawMessage) (any, error) {
		var request inputURLRawRequest
		if sjson.Unmarshal(params, &request) != nil {
			return nil, wire.Fail("input_invalid", nil)
		}
		return inputurl.SchemeCompletions(request.Raw), nil
	})
	core.Handle(wire.Method{Name: "input_url_email_completions"}, func(_ context.Context, params json.RawMessage) (any, error) {
		var request inputURLTextRequest
		if sjson.Unmarshal(params, &request) != nil {
			return nil, wire.Fail("input_invalid", nil)
		}
		return inputurl.EmailCompletions(request.Text), nil
	})
	core.Handle(wire.Method{Name: "input_url_tld_completions"}, func(_ context.Context, params json.RawMessage) (any, error) {
		var request inputURLTextRequest
		if sjson.Unmarshal(params, &request) != nil {
			return nil, wire.Fail("input_invalid", nil)
		}
		return inputurl.TLDCompletions(request.Text), nil
	})
}
