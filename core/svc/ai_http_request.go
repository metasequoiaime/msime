package svc

import (
	"bytes"
	"encoding/json"

	"msime/core/base/sjson"
	"msime/core/prefs"
	"msime/core/providers/ai"
	"msime/core/wire"
)

const aiHTTPRequestLimit = 65536

func init() { addArea("ai_http_request", aiHTTPRequestRegister) }

func aiHTTPRequestRegister(c *wire.Core, _ *Deps) {
	Handle(c, Spec{Name: "ai_http_request", Shape: wire.ShapeBuf, Args: []wire.Arg{{Name: "request", Enc: wire.EncJSON}}}, aiHTTPRequest)
}

func aiHTTPRequest(r *Request) []byte {
	if len(r.Params) == 0 || len(r.Params) > aiHTTPRequestLimit {
		return Err("invalid AI request buffer", nil)
	}
	var request struct {
		_      sjson.DenyUnknownFields
		Config json.RawMessage `json:"config"`
		Input  json.RawMessage `json:"input"`
	}
	if err := sjson.Unmarshal(r.Params, &request); err != nil {
		return Err("invalid AI request document", nil)
	}
	if len(request.Config) == 0 || len(request.Input) == 0 || bytes.Equal(bytes.TrimSpace(request.Config), []byte("null")) || bytes.Equal(bytes.TrimSpace(request.Input), []byte("null")) {
		return Err("invalid AI request document", nil)
	}
	var config prefs.AiAssistantPreferences
	var input ai.SuggestionRequest
	if err := sjson.Unmarshal(request.Config, &config); err != nil {
		return Err("invalid AI request document", nil)
	}
	if err := sjson.Unmarshal(request.Input, &input); err != nil {
		return Err("invalid AI request document", nil)
	}
	var inputMembers map[string]any
	if err := sjson.Unmarshal(request.Input, &inputMembers); err != nil || inputMembers["segmented_pinyin"] == nil || inputMembers["context"] == nil || inputMembers["candidate_limit"] == nil {
		return Err("invalid AI request document", nil)
	}
	descriptor, failure := ai.BuildHTTPDescriptor(config, input)
	if failure != "" {
		return Err(failure, nil)
	}
	return OK(descriptor)
}
