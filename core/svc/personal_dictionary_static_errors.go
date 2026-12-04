package svc

import (
	"msime/core/base/pathtrust"
	"msime/core/base/serde"
)

type personalBrowseStaticAction struct {
	_         serde.Serde          `serde:"Browse,deny_unknown_fields"`
	Operation string               `serde:"operation"`
	Kind      dictionaryLookupKind `serde:"kind"`
	Query     string               `serde:"query,default"`
	Offset    uint64               `serde:"offset"`
	Limit     uint64               `serde:"limit"`
}

type personalCountStaticAction struct {
	_         serde.Serde     `serde:"Count,deny_unknown_fields"`
	Operation string          `serde:"operation"`
	Kind      *dictionaryKind `serde:"kind"`
	UserOnly  bool            `serde:"user_only,default"`
}

type personalExportSnapshotStaticAction struct {
	_               serde.Serde `serde:"ExportSnapshot,deny_unknown_fields"`
	Operation       string      `serde:"operation"`
	Destination     string      `serde:"destination"`
	IncludeLearning bool        `serde:"include_learning,default"`
}

type personalSourceStaticAction struct {
	_         serde.Serde `serde:"SourceAction,deny_unknown_fields"`
	Operation string      `serde:"operation"`
	Source    string      `serde:"source"`
}

type personalDestinationStaticAction struct {
	_           serde.Serde `serde:"DestinationAction,deny_unknown_fields"`
	Operation   string      `serde:"operation"`
	Destination string      `serde:"destination"`
}

type personalNoParamsStaticAction struct {
	_         serde.Serde `serde:"NoParams,deny_unknown_fields"`
	Operation string      `serde:"operation"`
}

func personalDictionaryStaticRustErrorCall(optionsRaw, actionRaw []byte, operation string) ([]byte, bool) {
	valid := false
	switch operation {
	case "browse":
		var action personalBrowseStaticAction
		valid = serde.Parse(actionRaw, &action) == nil
	case "count":
		var action personalCountStaticAction
		valid = serde.Parse(actionRaw, &action) == nil
	case "export_snapshot":
		var action personalExportSnapshotStaticAction
		valid = serde.Parse(actionRaw, &action) == nil
	case "queue_learning_merge", "inspect_snapshot", "inspect_habits", "queue_habits_merge":
		var action personalSourceStaticAction
		valid = serde.Parse(actionRaw, &action) == nil
	case "export_habits":
		var action personalDestinationStaticAction
		valid = serde.Parse(actionRaw, &action) == nil
	case "learning_count", "merge_pending_learning":
		var action personalNoParamsStaticAction
		valid = serde.Parse(actionRaw, &action) == nil
	default:
		return nil, false
	}
	if !valid {
		return nil, false
	}
	var options dictionaryHostOptions
	if serde.Parse(optionsRaw, &options) != nil {
		return nil, false
	}
	if options.APIVersion != 1 {
		return Err("unsupported host API version", nil), true
	}
	if options.Preferences.Validate() != nil {
		return Err("invalid dictionary options", nil), true
	}
	if options.PreferencesDirectory == nil || !pathtrust.IsAbs(*options.PreferencesDirectory) {
		return Err("personal dictionary shared directory unavailable", nil), true
	}
	return Err("dictionary read operations require msime_client_dictionary", nil), true
}
