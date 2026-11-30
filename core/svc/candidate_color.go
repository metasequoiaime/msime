package svc

import (
	"bytes"
	"encoding/json"

	"msime/core/base/sjson"
	"msime/core/prefs"
	"msime/core/theme"
	"msime/core/wire"
)

const candidateColorRequestLimit = 1024

func init() { addArea("candidate_color", candidateColorRegister) }

func candidateColorRegister(c *wire.Core, _ *Deps) {
	Handle(c, Spec{Name: "candidate_color_update", Shape: wire.ShapeBuf, Args: []wire.Arg{{Name: "request", Enc: wire.EncJSON}}}, candidateColorUpdate)
}

func candidateColorUpdate(r *Request) []byte {
	if len(r.Params) == 0 || len(r.Params) > candidateColorRequestLimit {
		return Err("invalid candidate color request", nil)
	}
	var raw struct {
		_       sjson.DenyUnknownFields
		Current json.RawMessage `json:"current"`
		Value   json.RawMessage `json:"value"`
	}
	if err := sjson.Unmarshal(r.Params, &raw); err != nil || len(raw.Value) == 0 {
		return Err("invalid candidate color request", nil)
	}
	current := theme.System
	if len(raw.Current) != 0 && !bytes.Equal(bytes.TrimSpace(raw.Current), []byte("null")) {
		if err := sjson.Unmarshal(raw.Current, &current); err != nil {
			return Err("invalid candidate color request", nil)
		}
	}
	var value *string
	if !bytes.Equal(bytes.TrimSpace(raw.Value), []byte("null")) {
		var text string
		if err := sjson.Unmarshal(raw.Value, &text); err != nil {
			return Err("invalid candidate color request", nil)
		}
		value = &text
	}
	update, err := prefs.SelectedTextUpdateFor(current, value)
	if err != nil {
		return Err(err.Error(), nil)
	}
	return OK(update)
}
