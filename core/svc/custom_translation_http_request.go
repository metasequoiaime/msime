package svc

import (
	"encoding/json"

	"msime/core/base/sjson"
	"msime/core/prefs"
	"msime/core/providers/translation"
	"msime/core/wire"
)

const customTranslationRequestLimit = 16384

func init() { addArea("custom_translation_http_request", customTranslationHTTPRegister) }

func customTranslationHTTPRegister(c *wire.Core, _ *Deps) {
	Handle(c, Spec{Name: "custom_translation_http_request", Shape: wire.ShapeBuf, Args: []wire.Arg{{Name: "request", Enc: wire.EncJSON}}}, customTranslationHTTP)
}

func customTranslationHTTP(r *Request) []byte {
	if len(r.Params) == 0 || len(r.Params) > customTranslationRequestLimit {
		return Err("invalid custom translation request buffer", nil)
	}
	var raw struct {
		_      sjson.DenyUnknownFields
		Config json.RawMessage `json:"config"`
		Text   json.RawMessage `json:"text"`
		Source json.RawMessage `json:"source_language"`
		Target json.RawMessage `json:"target_language"`
	}
	if err := sjson.Unmarshal(r.Params, &raw); err != nil || len(raw.Config) == 0 || len(raw.Text) == 0 || len(raw.Source) == 0 || len(raw.Target) == 0 {
		return Err("invalid custom translation request", nil)
	}
	var config prefs.CustomTranslationPreferences
	var value, source, target string
	if sjson.Unmarshal(raw.Config, &config) != nil || sjson.Unmarshal(raw.Text, &value) != nil || sjson.Unmarshal(raw.Source, &source) != nil || sjson.Unmarshal(raw.Target, &target) != nil {
		return Err("invalid custom translation request", nil)
	}
	descriptor, failure := translation.BuildCustomDescriptor(config, value, source, target)
	if failure != "" {
		return Err(failure, nil)
	}
	return OK(descriptor)
}
