package svc

import (
	"encoding/json"

	"msime/core/base/serde"
)

type dictionaryQueueEditUnsupportedAction struct {
	_           serde.Serde      `serde:"QueueEdit,deny_unknown_fields"`
	Operation   string           `serde:"operation"`
	Previous    *json.RawMessage `serde:"previous"`
	Replacement *json.RawMessage `serde:"replacement"`
	RequestID   string           `serde:"request_id"`
}

type dictionaryImportPersonalUnsupportedAction struct {
	_         serde.Serde `serde:"ImportPersonal,deny_unknown_fields"`
	Operation string      `serde:"operation"`
	Text      string      `serde:"text"`
	RequestID string      `serde:"request_id"`
}

type dictionaryFailureUnsupportedAction struct {
	_         serde.Serde `serde:"Failure,deny_unknown_fields"`
	Operation string      `serde:"operation"`
	RequestID string      `serde:"request_id"`
}

func dictionaryStaticRustErrorCall(optionsRaw, actionRaw []byte) ([]byte, bool) {
	var operation struct {
		Operation string `json:"operation"`
	}
	if json.Unmarshal(actionRaw, &operation) != nil {
		return nil, false
	}
	var valid bool
	switch operation.Operation {
	case "queue_edit":
		var action dictionaryQueueEditUnsupportedAction
		valid = serde.Parse(actionRaw, &action) == nil
	case "import_personal":
		var action dictionaryImportPersonalUnsupportedAction
		valid = serde.Parse(actionRaw, &action) == nil
	case "retry", "dismiss_failure":
		var action dictionaryFailureUnsupportedAction
		valid = serde.Parse(actionRaw, &action) == nil
	default:
		return nil, false
	}
	if !valid {
		return Err("invalid dictionary request", nil), true
	}
	var options dictionaryHostOptions
	if err := serde.Parse(optionsRaw, &options); err != nil {
		return Err("invalid dictionary request", nil), true
	}
	if options.APIVersion != 1 {
		return Err("unsupported host API version", nil), true
	}
	if options.Preferences.Validate() != nil {
		return Err("invalid dictionary options", nil), true
	}
	if operation.Operation == "queue_edit" || operation.Operation == "import_personal" {
		return Err("personal dictionary operation requires the mobile queue", nil), true
	}
	return Err("dictionary failure actions require the Android personal dictionary API", nil), true
}
