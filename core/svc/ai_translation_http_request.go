package svc

import (
	"bytes"
	"encoding/json"

	"msime/core/base/sjson"
	"msime/core/prefs"
	"msime/core/providers/ai"
	"msime/core/wire"
)

const aiTranslationHTTPRequestLimit = 65536

func init() { addArea("ai_translation_http_request", aiTranslationHTTPRequestRegister) }

func aiTranslationHTTPRequestRegister(c *wire.Core, _ *Deps) {
	Handle(c, Spec{Name: "ai_translation_http_request", Shape: wire.ShapeBuf, Args: []wire.Arg{{Name: "request", Enc: wire.EncJSON}}}, aiTranslationHTTPRequest)
}

func aiTranslationHTTPRequest(r *Request) []byte {
	if len(r.Params) == 0 || len(r.Params) > aiTranslationHTTPRequestLimit {
		return Err("invalid AI translation request buffer", nil)
	}
	var raw struct {
		_      sjson.DenyUnknownFields
		Config json.RawMessage `json:"config"`
		Input  json.RawMessage `json:"input"`
	}
	if err := sjson.Unmarshal(r.Params, &raw); err != nil || len(raw.Config) == 0 || len(raw.Input) == 0 || bytes.Equal(bytes.TrimSpace(raw.Config), []byte("null")) || bytes.Equal(bytes.TrimSpace(raw.Input), []byte("null")) {
		return Err("invalid AI translation request document", nil)
	}
	var config prefs.AiAssistantPreferences
	var input ai.TranslationRequest
	if err := sjson.Unmarshal(raw.Config, &config); err != nil {
		return Err("invalid AI translation request document", nil)
	}
	if err := sjson.Unmarshal(raw.Input, &input); err != nil {
		return Err("invalid AI translation request document", nil)
	}
	var members map[string]any
	if err := sjson.Unmarshal(raw.Input, &members); err != nil || members["text"] == nil || members["source_language"] == nil || members["target_language"] == nil {
		return Err("invalid AI translation request document", nil)
	}
	descriptor, failure := ai.BuildTranslationHTTPDescriptor(config, input)
	if failure != "" {
		return Err(failure, nil)
	}
	return OK(descriptor)
}
