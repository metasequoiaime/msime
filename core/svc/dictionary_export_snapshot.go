package svc

import (
	"encoding/json"
	"msime/core/base/pathtrust"
	"msime/core/base/serde"
	"msime/core/dictionary/query"
	"msime/core/dictionary/snapshot"
)

func dictionaryExportSnapshotCall(optionsRaw, actionRaw []byte, reader query.Engine, state DictionaryStateStreamEngine) ([]byte, bool) {
	var operation struct {
		Operation string `json:"operation"`
	}
	if json.Unmarshal(actionRaw, &operation) != nil || operation.Operation != "export_snapshot" {
		return nil, false
	}
	var action struct {
		Operation       string `json:"operation"`
		Destination     string `json:"destination"`
		IncludeLearning bool   `json:"include_learning"`
	}
	var options dictionaryHostOptions
	if serde.Parse(optionsRaw, &options) != nil || json.Unmarshal(actionRaw, &action) != nil || options.APIVersion != 1 || options.Preferences.Validate() != nil || options.edition() == nil {
		return Err("invalid dictionary request", nil), true
	}
	if !pathtrust.IsAbs(action.Destination) || reader == nil {
		return Err("invalid snapshot destination", nil), true
	}
	paths := options.readPaths()
	value, err := snapshot.ExportLocalSnapshot(action.Destination, action.IncludeLearning, reader, paths, func(emit func([]byte) bool) error {
		if state == nil {
			return nil
		}
		return state.DictionaryStateStream(options.Resources, options.UserData, options.Cache, options.Dictionaries, emit)
	})
	if err != nil {
		return Err(err.Error(), nil), true
	}
	return OK(value), true
}
