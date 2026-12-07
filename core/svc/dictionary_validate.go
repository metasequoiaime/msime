package svc

import (
	"msime/core/base/sjson"
	"msime/core/wire"
)

const dictionaryValidateRequestLimit = 65_536

type dictionaryValidateRequest struct {
	sjson.DenyUnknownFields
	Kind   string `json:"kind"`
	Key    string `json:"key"`
	Value  string `json:"value"`
	Weight *int64 `json:"weight"`
}

func init() { addArea("dictionary_validate", dictionaryValidateRegister) }

func dictionaryValidateRegister(c *wire.Core, d *Deps) {
	Handle(c, Spec{
		Name:  "dictionary_validate",
		Shape: wire.ShapeBuf,
		Args:  []wire.Arg{{Name: "request", Enc: wire.EncJSON}},
	}, func(r *Request) []byte { return dictionaryValidate(r, d) })
}

func dictionaryValidate(r *Request, d *Deps) []byte {
	if len(r.Params) == 0 || len(r.Params) > dictionaryValidateRequestLimit {
		return Err("invalid dictionary buffer", nil)
	}
	var request dictionaryValidateRequest
	if err := sjson.Unmarshal(r.Params, &request); err != nil {
		return Err("invalid dictionary entry", nil)
	}
	weight := int64(100_000)
	if request.Weight != nil {
		weight = *request.Weight
	}
	normalized, err := dictionaryValidation(DictionaryValidationEntry{Kind: request.Kind, Key: request.Key, Value: request.Value, Weight: weight})
	if err != nil {
		return Err("invalid dictionary entry", nil)
	}
	if normalized.Kind == "quick_phrase" && !dictionaryQuickPhraseCodeValid(normalized.Key) {
		return Err("invalid dictionary entry: code contains characters this dictionary does not accept", nil)
	}
	return OK(normalized)
}

func dictionaryQuickPhraseCodeValid(code string) bool {
	if code == "" {
		return false
	}
	for _, character := range []byte(code) {
		if character < 'a' || character > 'z' {
			return false
		}
	}
	return true
}
