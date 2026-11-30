package svc

import (
	"encoding/json"

	"msime/core/base/pathtrust"
	"msime/core/base/serde"
	"msime/core/dictionary/collections"
	"msime/core/dictionary/mutate"
	"msime/core/dictionary/snapshot"
)

type dictionaryWriteEntry struct {
	_      serde.Serde       `serde:"Entry,deny_unknown_fields"`
	Kind   dictionaryKind    `serde:"kind"`
	Key    string            `serde:"key"`
	Value  string            `serde:"value"`
	Weight int64             `serde:"weight"`
	Source *dictionarySource `serde:"source"`
}
type dictionarySource string

func (dictionarySource) SerdeVariants() []string { return []string{"user", "bundled"} }
func (entry *dictionaryWriteEntry) row() *mutate.Row {
	if entry == nil {
		return nil
	}
	source := ""
	if entry.Source != nil {
		source = string(*entry.Source)
	}
	return &mutate.Row{Entry: mutate.Entry{Kind: string(entry.Kind), Key: entry.Key, Value: entry.Value, Weight: entry.Weight}, Source: source}
}

type dictionaryEditAction struct {
	_           serde.Serde           `serde:"Edit,deny_unknown_fields"`
	Operation   string                `serde:"operation"`
	Previous    *dictionaryWriteEntry `serde:"previous"`
	Replacement *dictionaryWriteEntry `serde:"replacement"`
	RequestID   string                `serde:"request_id"`
}
type dictionaryImportAction struct {
	_         serde.Serde    `serde:"Import,deny_unknown_fields"`
	Operation string         `serde:"operation"`
	Kind      dictionaryKind `serde:"kind"`
	Format    string         `serde:"format"`
	Text      string         `serde:"text"`
	RequestID string         `serde:"request_id"`
}
type dictionaryResetAction struct {
	_         serde.Serde `serde:"Reset,deny_unknown_fields"`
	Operation string      `serde:"operation"`
}

func dictionaryMutationCall(optionsRaw, actionRaw []byte, engine mutate.Engine) ([]byte, bool) {
	var operation struct {
		Operation string `json:"operation"`
	}
	if json.Unmarshal(actionRaw, &operation) != nil {
		return nil, false
	}
	if operation.Operation != "edit" && operation.Operation != "import" && operation.Operation != "reset" {
		return nil, false
	}
	var options dictionaryHostOptions
	var edit dictionaryEditAction
	var imported dictionaryImportAction
	var reset dictionaryResetAction
	valid := serde.Parse(optionsRaw, &options) == nil && options.edition() != nil
	switch operation.Operation {
	case "edit":
		valid = valid && serde.Parse(actionRaw, &edit) == nil
	case "import":
		valid = valid && serde.Parse(actionRaw, &imported) == nil
	case "reset":
		valid = valid && serde.Parse(actionRaw, &reset) == nil
	}
	if !valid {
		return Err("invalid dictionary request", nil), true
	}
	if options.APIVersion != 1 {
		return Err("unsupported host API version", nil), true
	}
	if options.Preferences.Validate() != nil {
		return Err("invalid dictionary options", nil), true
	}
	paths := options.readPaths()
	switch operation.Operation {
	case "edit":
		if err := mutate.Apply(engine, paths, edit.Previous.row(), edit.Replacement.row(), edit.RequestID); err != nil {
			return Err(mutate.SafeError(err), nil), true
		}
		return OK(map[string]any{"applied": true}), true
	case "import":
		result, err := mutate.Import(engine, paths, string(imported.Kind), imported.Format, imported.Text, imported.RequestID)
		if err != nil {
			return Err(mutate.SafeError(err), nil), true
		}
		return OK(result), true
	case "reset":
		if engine == nil {
			return Err("engine_unavailable", nil), true
		}
		writer, err := engine.OpenDictionaryWriter(paths)
		if err != nil {
			return Err(mutate.SafeError(err), nil), true
		}
		defer writer.Close()
		state := ""
		if options.PreferencesDirectory != nil && pathtrust.IsAbs(*options.PreferencesDirectory) {
			state = *options.PreferencesDirectory
		}
		if state != "" {
			if snapshot.DiscardPendingLearning(state) != nil {
				return Err(string(mutate.ErrReset), nil), true
			}
		}
		if writer.Reset() != nil {
			return Err(string(mutate.ErrReset), nil), true
		}
		result := map[string]any{"reset": true, "collections_requeued": 0}
		if state != "" {
			view, err := collections.RequeueEnabledAfterReset(state)
			if err != nil {
				result["collections_requeued"] = nil
				result["collections_error"] = "learned-data reset collections unavailable"
			} else if view.Queued != nil {
				result["collections_requeued"] = *view.Queued
			}
		}
		return OK(result), true
	}
	return nil, false
}
