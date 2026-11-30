package svc

import (
	"encoding/json"

	"msime/core/base/sjson"
	"msime/core/prefs"
	"msime/core/providers/translation"
	"msime/core/wire"
)

const niutransTranslationRequestLimit = 65536

func init() { addArea("niutrans_translation_http_request", niutransTranslationHTTPRegister) }

func niutransTranslationHTTPRegister(c *wire.Core, _ *Deps) {
	Handle(c, Spec{Name: "niutrans_translation_http_request", Shape: wire.ShapeBuf, Args: []wire.Arg{{Name: "request", Enc: wire.EncJSON}}}, niutransTranslationHTTP)
}

func niutransTranslationHTTP(r *Request) []byte {
	if len(r.Params) == 0 || len(r.Params) > niutransTranslationRequestLimit {
		return Err("invalid NiuTrans request buffer", nil)
	}
	var raw struct {
		_      sjson.DenyUnknownFields
		Config json.RawMessage `json:"config"`
		Text   json.RawMessage `json:"text"`
		Source json.RawMessage `json:"source_language"`
		Target json.RawMessage `json:"target_language"`
		Time   json.RawMessage `json:"timestamp"`
	}
	if err := sjson.Unmarshal(r.Params, &raw); err != nil || len(raw.Config) == 0 || len(raw.Text) == 0 || len(raw.Source) == 0 || len(raw.Target) == 0 || len(raw.Time) == 0 {
		return Err("invalid NiuTrans request", nil)
	}
	var config prefs.NiuTransPreferences
	var value, source, target, timestamp string
	if sjson.Unmarshal(raw.Config, &config) != nil || sjson.Unmarshal(raw.Text, &value) != nil || sjson.Unmarshal(raw.Source, &source) != nil || sjson.Unmarshal(raw.Target, &target) != nil || sjson.Unmarshal(raw.Time, &timestamp) != nil {
		return Err("invalid NiuTrans request", nil)
	}
	descriptor, failure := translation.BuildNiuTransDescriptor(config, value, source, target, timestamp)
	if failure != "" {
		return Err(failure, nil)
	}
	return OK(descriptor)
}
