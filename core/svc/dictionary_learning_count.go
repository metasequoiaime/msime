package svc

import (
	"encoding/json"

	"msime/core/base/pathtrust"
	"msime/core/base/serde"
)

// dictionaryLearningCountCall 由 Go 编排学习记录计数；Engine 只负责读状态。
func dictionaryLearningCountCall(optionsRaw, actionRaw []byte, engine DictionaryLearningCountEngine) ([]byte, bool) {
	var operation struct {
		Operation string `json:"operation"`
	}
	if json.Unmarshal(actionRaw, &operation) != nil || operation.Operation != "learning_count" {
		return nil, false
	}
	var options dictionaryHostOptions
	if serde.Parse(optionsRaw, &options) != nil || options.APIVersion != 1 || options.Preferences.Validate() != nil || options.edition() == nil {
		return Err("invalid dictionary request", nil), true
	}
	if options.Resources == "" || options.UserData == "" || options.Cache == "" || options.Dictionaries == "" || !pathtrust.IsAbs(options.UserData) || !pathtrust.IsAbs(options.Dictionaries) {
		return Err("invalid dictionary buffer", nil), true
	}
	if engine == nil {
		return Err("engine_unavailable", nil), true
	}
	count, habits, err := engine.DictionaryLearningCount(options.Resources, options.UserData, options.Cache, options.Dictionaries)
	if err != nil {
		return Err("dictionary read rejected", nil), true
	}
	return OK(map[string]any{"count": count, "habits": habits}), true
}
