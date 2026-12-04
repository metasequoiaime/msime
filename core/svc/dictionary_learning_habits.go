package svc

import (
	"encoding/json"

	"msime/core/base/pathtrust"
	"msime/core/base/serde"
	"msime/core/dictionary/snapshot"
)

func dictionaryLearningHabitsCall(optionsRaw, actionRaw []byte, engine DictionaryLearningHabitsEngine) ([]byte, bool) {
	var operation struct {
		Operation string `json:"operation"`
	}
	if json.Unmarshal(actionRaw, &operation) != nil || operation.Operation != "export_habits" {
		return nil, false
	}
	var action struct {
		Operation   string `json:"operation"`
		Destination string `json:"destination"`
	}
	var options dictionaryHostOptions
	if serde.Parse(optionsRaw, &options) != nil || json.Unmarshal(actionRaw, &action) != nil || action.Operation != "export_habits" || options.APIVersion != 1 || options.Preferences.Validate() != nil || options.edition() == nil {
		return Err("invalid dictionary request", nil), true
	}
	if engine == nil {
		return Err("engine_unavailable", nil), true
	}
	if options.UserData == "" || options.Dictionaries == "" || !pathtrust.IsAbs(options.UserData) || !pathtrust.IsAbs(options.Dictionaries) || !pathtrust.IsAbs(action.Destination) {
		return Err("invalid habits path", nil), true
	}
	value, err := snapshot.ExportHabitsFromEngine(action.Destination, func(emit func([]byte) bool) (uint64, error) {
		return engine.DictionaryLearningHabits(options.Resources, options.UserData, options.Cache, options.Dictionaries, emit)
	})
	if err != nil {
		return Err(err.Error(), nil), true
	}
	return OK(value), true
}
