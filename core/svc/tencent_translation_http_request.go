package svc

import (
	"encoding/json"

	"msime/core/base/sjson"
	"msime/core/prefs"
	"msime/core/providers/translation"
	"msime/core/wire"
)

const tencentTranslationRequestLimit = 65536

func init() { addArea("tencent_translation_http_request", tencentTranslationHTTPRegister) }

func tencentTranslationHTTPRegister(c *wire.Core, _ *Deps) {
	Handle(c, Spec{Name: "tencent_translation_http_request", Shape: wire.ShapeBuf, Args: []wire.Arg{{Name: "request", Enc: wire.EncJSON}}}, tencentTranslationHTTP)
}

func tencentTranslationHTTP(r *Request) []byte {
	if len(r.Params) == 0 || len(r.Params) > tencentTranslationRequestLimit {
		return Err("invalid Tencent request buffer", nil)
	}
	var raw struct {
		_      sjson.DenyUnknownFields
		Config json.RawMessage `json:"config"`
		Texts  json.RawMessage `json:"texts"`
		Source json.RawMessage `json:"source_language"`
		Target json.RawMessage `json:"target_language"`
		Time   json.RawMessage `json:"timestamp"`
	}
	if err := sjson.Unmarshal(r.Params, &raw); err != nil || len(raw.Config) == 0 || len(raw.Texts) == 0 || len(raw.Source) == 0 || len(raw.Target) == 0 || len(raw.Time) == 0 {
		return Err("invalid Tencent request", nil)
	}
	var config prefs.TencentTmtPreferences
	var texts []string
	var source, target string
	var timestamp int64
	if sjson.Unmarshal(raw.Config, &config) != nil || sjson.Unmarshal(raw.Texts, &texts) != nil || sjson.Unmarshal(raw.Source, &source) != nil || sjson.Unmarshal(raw.Target, &target) != nil || sjson.Unmarshal(raw.Time, &timestamp) != nil {
		return Err("invalid Tencent request", nil)
	}
	descriptor, failure := translation.BuildTencentDescriptor(config, texts, source, target, timestamp)
	if failure != "" {
		return Err(failure, nil)
	}
	return OK(descriptor)
}
