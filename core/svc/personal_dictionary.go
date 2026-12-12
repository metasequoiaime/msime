package svc

import (
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"msime/core/base/pathtrust"
	"msime/core/base/serde"
	"msime/core/base/sjson"
	"msime/core/dictionary/collections"
	importx "msime/core/dictionary/import"
	"msime/core/dictionary/personal"
	"msime/core/dictionary/query"
	"msime/core/dictionary/snapshot"
	"msime/core/wire"
)

const personalDictionaryRequestLimit = 1_048_576

type personalDictionaryOptions struct {
	Resources            string `json:"resources"`
	UserData             string `json:"user_data"`
	Cache                string `json:"cache"`
	Dictionaries         string `json:"dictionaries"`
	PreferencesDirectory string `json:"preferences_directory"`
}

type personalDictionaryRequest struct {
	Options personalDictionaryOptions `json:"options"`
	Action  json.RawMessage           `json:"action"`
}

type personalDictionaryAction struct {
	Operation string `json:"operation"`
}

type personalDictionaryFailureAction struct {
	Operation string `json:"operation"`
	RequestID string `json:"request_id"`
}

type personalDictionaryExportAction struct {
	Operation string `json:"operation"`
	Kind      string `json:"kind"`
	Format    string `json:"format"`
	Offset    uint32 `json:"offset"`
	Limit     uint32 `json:"limit"`
}

type personalDictionaryImportPersonalAction struct {
	_         sjson.DenyUnknownFields
	Operation string `json:"operation"`
	Text      string `json:"text"`
	RequestID string `json:"request_id"`
}

type personalDictionaryImportFile struct {
	_       sjson.DenyUnknownFields
	Format  string                    `json:"format"`
	Version uint32                    `json:"version"`
	Entries []personalDictionaryEntry `json:"entries"`
}

type personalDictionaryImportTextAction struct {
	_         sjson.DenyUnknownFields
	Operation string `json:"operation"`
	Kind      string `json:"kind"`
	Format    string `json:"format"`
	Text      string `json:"text"`
	RequestID string `json:"request_id"`
}
type personalDictionaryEntry struct {
	Kind   string `json:"kind"`
	Key    string `json:"key"`
	Value  string `json:"value"`
	Weight int64  `json:"weight"`
	Source string `json:"source,omitempty"`
}
type personalDictionaryListAction struct {
	Operation string  `json:"operation"`
	Offset    uint32  `json:"offset"`
	Limit     uint32  `json:"limit"`
	Kind      *string `json:"kind"`
	Query     string  `json:"query"`
	UserOnly  bool    `json:"user_only"`
}
type personalDictionaryEditAction struct {
	Operation   string                   `json:"operation"`
	Previous    *personalDictionaryEntry `json:"previous"`
	Replacement *personalDictionaryEntry `json:"replacement"`
	RequestID   string                   `json:"request_id"`
}

func init() { addArea("personal_dictionary", personalDictionaryRegister) }

func personalDictionaryRegister(c *wire.Core, d *Deps) {
	Handle(c, Spec{Name: "personal_dictionary_request", Shape: wire.ShapeBuf, Args: []wire.Arg{{Name: "request", Enc: wire.EncJSON}}}, func(r *Request) []byte {
		return personalDictionaryRequestCall(r, d)
	})
	Handle(c, Spec{Name: "personal_dictionary_sync", Shape: wire.ShapeBuf, Args: []wire.Arg{{Name: "request", Enc: wire.EncJSON}}}, func(r *Request) []byte {
		return personalDictionarySyncBoundary(r, d)
	})
}

func personalDictionarySyncBoundary(r *Request, d *Deps) []byte {
	if len(r.Params) == 0 || len(r.Params) > personalDictionaryRequestLimit {
		return Err("invalid dictionary buffer", nil)
	}
	if d.PersonalDictionarySyncEngine != nil {
		answer, err := d.PersonalDictionarySyncEngine.PersonalDictionarySync(r.Params)
		if err != nil {
			return Err("engine_unavailable", nil)
		}
		return answer
	}
	var request map[string]any
	if sjson.Unmarshal(r.Params, &request) != nil || request == nil {
		return Err("invalid dictionary buffer", nil)
	}
	var options dictionaryHostOptions
	if serde.Parse(r.Params, &options) == nil && options.APIVersion == 1 && options.Preferences.Validate() == nil && options.PreferencesDirectory != nil && pathtrust.IsAbs(*options.PreferencesDirectory) {
		if d.PersonalDictionaryEngine == nil {
			return Err("dictionary access unavailable", nil)
		}
		store := personal.New(filepath.Join(*options.PreferencesDirectory, "PersonalDictionary"))
		state, err := store.Read()
		if err != nil {
			return Err("dictionary access unavailable", nil)
		}
		if state.PendingCount() == 0 && state.RequestedKind == "" && state.RequestedQuery == "" {
			refreshed, refreshErr := personalDictionaryRefreshPage(store, options, d.PersonalDictionaryEngine)
			if refreshErr != nil {
				return Err("dictionary access unavailable", nil)
			}
			return personalDictionarySyncResult(refreshed, 0)
		} else if d.AcquireMaintenanceLease != nil {
			lease, leaseErr := d.AcquireMaintenanceLease(options.UserData, options.Dictionaries, 0)
			if leaseErr != nil {
				if strings.Contains(strings.ToLower(leaseErr.Error()), "busy") {
					return Err("dictionary maintenance busy", nil)
				}
				return Err("dictionary access unavailable", nil)
			}
			defer lease.Close()
			synced, applied, syncErr := store.Synchronize(
				personalDictionaryApplyBatch(options, d.PersonalDictionaryEngine),
				func(offset, limit uint32) ([]personal.Word, bool, error) {
					return personalDictionarySyncPage(options, d.PersonalDictionaryEngine, offset, limit, state.RequestedKind, state.RequestedQuery)
				},
			)
			if syncErr == nil {
				return personalDictionarySyncResult(synced, applied)
			}
			if errors.Is(syncErr, personal.ErrBusy) {
				return Err("personal dictionary busy", nil)
			}
			return Err("personal dictionary unavailable", nil)
		} else if d.PersonalDictionaryEngine != nil {
			return Err("dictionary access unavailable", nil)
		}
	}
	return Err("invalid dictionary buffer", nil)
}

func personalDictionaryRefreshPage(store *personal.Store, options dictionaryHostOptions, engine PersonalDictionaryEngine) (personal.State, error) {
	return store.RefreshPage(func(offset, limit uint32) ([]personal.Word, bool, error) {
		entries, more, err := engine.UserDictionaryList(options.Resources, options.UserData, options.Cache, options.Dictionaries, offset, limit)
		return personalWords(entries), more, err
	})
}

func personalWords(entries []PersonalDictionaryEntry) []personal.Word {
	words := make([]personal.Word, len(entries))
	for i, entry := range entries {
		words[i] = personal.Word{Kind: entry.Kind, Key: entry.Key, Value: entry.Value, Weight: entry.Weight}
	}
	return words
}

func personalDictionarySyncResult(state personal.State, applied int) []byte {
	failed := 0
	for _, request := range state.Requests {
		if request.Status == "failed" {
			failed++
		}
	}
	var snapshotError any
	if state.SnapshotError != "" {
		snapshotError = state.SnapshotError
	}
	return OK(map[string]any{"synchronized": true, "applied_count": applied, "pending_count": state.PendingCount(), "failed_count": failed, "snapshot_error": snapshotError})
}

func personalDictionaryApplyBatch(options dictionaryHostOptions, engine PersonalDictionaryEngine) personal.ApplyBatch {
	return func(requests []personal.Request) ([]personal.ApplyResult, error) {
		existing, err := personalDictionaryExisting(options, engine)
		if err != nil {
			return nil, err
		}
		results := make([]personal.ApplyResult, len(requests))
		for index, request := range requests {
			if request.Replacement != nil && request.Previous == nil && strings.HasPrefix(request.ID, "collections-") {
				if _, ok := existing[request.Replacement.Identity()]; ok {
					results[index].Outcome = personal.AppliedAlreadyPresent
					continue
				}
			}
			previous := personalDictionaryEngineEntry(request.Previous)
			replacement := personalDictionaryEngineEntry(request.Replacement)
			err := engine.UserDictionaryEdit(options.Resources, options.UserData, options.Cache, options.Dictionaries, previous, replacement, request.ID)
			if err != nil {
				if strings.Contains(strings.ToLower(err.Error()), "busy") {
					return nil, personal.ErrBusy
				}
				results[index].Error = trimPersonalSyncError(err.Error())
				continue
			}
			results[index].Outcome = personal.AppliedWritten
			if request.Previous != nil {
				delete(existing, request.Previous.Identity())
			}
			if request.Replacement != nil {
				existing[request.Replacement.Identity()] = struct{}{}
			}
		}
		return results, nil
	}
}

func personalDictionaryEngineEntry(entry *personal.Word) *PersonalDictionaryEntry {
	if entry == nil {
		return nil
	}
	return &PersonalDictionaryEntry{Kind: entry.Kind, Key: entry.Key, Value: entry.Value, Weight: entry.Weight}
}

func personalDictionaryExisting(options dictionaryHostOptions, engine PersonalDictionaryEngine) (map[string]struct{}, error) {
	existing := make(map[string]struct{})
	for offset := uint32(0); ; {
		entries, more, err := engine.UserDictionaryList(options.Resources, options.UserData, options.Cache, options.Dictionaries, offset, 1000)
		if err != nil {
			return nil, err
		}
		for _, entry := range entries {
			existing[(personal.Word{Kind: entry.Kind, Key: entry.Key, Value: entry.Value, Weight: entry.Weight}).Identity()] = struct{}{}
		}
		if !more || len(entries) == 0 {
			return existing, nil
		}
		offset += uint32(len(entries))
		if offset > 1_000_000 {
			return nil, errors.New("personal dictionary list too large")
		}
	}
}

func personalDictionarySyncPage(options dictionaryHostOptions, engine PersonalDictionaryEngine, offset, limit uint32, kind, query string) ([]personal.Word, bool, error) {
	query = strings.TrimSpace(query)
	if kind == "" && query == "" {
		entries, more, err := engine.UserDictionaryList(options.Resources, options.UserData, options.Cache, options.Dictionaries, offset, limit)
		return personalWords(entries), more, err
	}
	entries := make([]personal.Word, 0, limit)
	var skipped uint32
	for scanned := uint32(0); scanned <= 20_000; {
		page, more, err := engine.UserDictionaryList(options.Resources, options.UserData, options.Cache, options.Dictionaries, scanned, 500)
		if err != nil {
			return nil, false, err
		}
		for _, entry := range page {
			if kind != "" && entry.Kind != kind {
				continue
			}
			if query != "" && !personalDictionaryEntryMatches(entry, query) {
				continue
			}
			if skipped < offset {
				skipped++
				continue
			}
			if uint32(len(entries)) >= limit {
				return entries, true, nil
			}
			entries = append(entries, personal.Word{Kind: entry.Kind, Key: entry.Key, Value: entry.Value, Weight: entry.Weight})
		}
		scanned += uint32(len(page))
		if !more || len(page) == 0 {
			return entries, false, nil
		}
	}
	return entries, true, nil
}

func personalDictionaryEntryMatches(entry PersonalDictionaryEntry, query string) bool {
	if !isASCII(query) {
		return strings.Contains(entry.Value, query)
	}
	return strings.HasPrefix(entry.Key, query)
}

func isASCII(value string) bool {
	for _, r := range value {
		if r > 0x7f {
			return false
		}
	}
	return true
}

func trimPersonalSyncError(value string) string {
	if len(value) > 500 {
		return value[:500]
	}
	return value
}

func personalDictionaryRequestCall(r *Request, d *Deps) []byte {
	if len(r.Params) == 0 || len(r.Params) > personalDictionaryRequestLimit {
		return Err("invalid dictionary buffer", nil)
	}
	var request personalDictionaryRequest
	if sjson.Unmarshal(r.Params, &request) != nil || len(request.Action) == 0 {
		return personalDictionaryNativeRequest(r, d)
	}
	var operation personalDictionaryAction
	if json.Unmarshal(request.Action, &operation) != nil {
		return personalDictionaryNativeRequest(r, d)
	}
	var envelope struct {
		Options json.RawMessage `json:"options"`
		Action  json.RawMessage `json:"action"`
	}
	if sjson.Unmarshal(r.Params, &envelope) == nil {
		if operation.Operation == "wubi_codes" {
			if raw, handled := settingsDictionaryWubiCodes(envelope.Options, envelope.Action, d.WubiCodesEngine); handled {
				return raw
			}
		}
		if operation.Operation != "learning_count" || d.DictionaryLearningCountEngine == nil {
			if raw, handled := personalDictionaryStaticRustErrorCall(envelope.Options, envelope.Action, operation.Operation); handled {
				return raw
			}
		}
	}
	if operation.Operation == "updates" {
		if sjson.Unmarshal(r.Params, &envelope) == nil {
			if raw, handled := dictionaryUpdatesLocalCall(envelope.Options, envelope.Action, d); handled {
				return raw
			}
		}
		return personalDictionaryNativeRequest(r, d)
	}
	if operation.Operation == "import_personal" && request.Options.PreferencesDirectory != "" && pathtrust.IsAbs(request.Options.PreferencesDirectory) {
		if raw, handled := personalDictionaryImportPersonalGo(request); handled {
			return raw
		}
		return personalDictionaryNativeRequest(r, d)
	}
	if (operation.Operation == "queue_edit" || operation.Operation == "edit") && request.Options.PreferencesDirectory != "" && pathtrust.IsAbs(request.Options.PreferencesDirectory) {
		if raw, handled := personalDictionaryQueueEditGo(request); handled {
			return raw
		}
		return personalDictionaryNativeRequest(r, d)
	}
	if operation.Operation == "import" && request.Options.PreferencesDirectory != "" && pathtrust.IsAbs(request.Options.PreferencesDirectory) {
		if raw, handled := personalDictionaryImportTextGo(request); handled {
			return raw
		}
		return personalDictionaryNativeRequest(r, d)
	}
	if operation.Operation == "list" && request.Options.PreferencesDirectory != "" && pathtrust.IsAbs(request.Options.PreferencesDirectory) {
		if raw, handled := personalDictionaryMobileListGo(request); handled {
			return raw
		}
		return personalDictionaryNativeRequest(r, d)
	}
	if operation.Operation == "reset" && (d.MobilePersonalDictionary || d.PersonalDictionaryRequestEngine != nil) && request.Options.PreferencesDirectory != "" && pathtrust.IsAbs(request.Options.PreferencesDirectory) {
		return Err("learned-data reset is unavailable on mobile", nil)
	}
	if (operation.Operation == "import_personal" || operation.Operation == "queue_edit" || operation.Operation == "edit" || operation.Operation == "import") && (request.Options.PreferencesDirectory == "" || !pathtrust.IsAbs(request.Options.PreferencesDirectory)) {
		return personalDictionaryNativeRequest(r, d)
	}
	if (operation.Operation == "retry" || operation.Operation == "dismiss_failure" || operation.Operation == "export") && (request.Options.Resources == "" || request.Options.UserData == "" || request.Options.Cache == "" || request.Options.Dictionaries == "" || request.Options.PreferencesDirectory == "" || !pathtrust.IsAbs(request.Options.PreferencesDirectory)) {
		return personalDictionaryNativeRequest(r, d)
	}
	if d.PersonalDictionaryRequestEngine != nil && !personalDictionaryGoOwnedOperation(operation.Operation, d, request.Options.PreferencesDirectory) {
		return personalDictionaryNativeRequest(r, d)
	}
	if operation.Operation == "learning_count" {
		if d.DictionaryLearningCountEngine == nil {
			return Err("engine_unavailable", nil)
		}
		if request.Options.Resources == "" || request.Options.UserData == "" || request.Options.Cache == "" || request.Options.Dictionaries == "" || !pathtrust.IsAbs(request.Options.UserData) || !pathtrust.IsAbs(request.Options.Dictionaries) {
			return Err("invalid dictionary buffer", nil)
		}
		count, habits, err := d.DictionaryLearningCountEngine.DictionaryLearningCount(request.Options.Resources, request.Options.UserData, request.Options.Cache, request.Options.Dictionaries)
		if err != nil {
			return Err("dictionary read rejected", nil)
		}
		return OK(map[string]any{"count": count, "habits": habits})
	}
	if operation.Operation == "export_habits" {
		if d.DictionaryLearningHabitsEngine == nil {
			return Err("engine_unavailable", nil)
		}
		var action struct {
			Operation   string `json:"operation"`
			Destination string `json:"destination"`
		}
		if json.Unmarshal(request.Action, &action) != nil || action.Operation != operation.Operation || !pathtrust.IsAbs(action.Destination) {
			return Err("invalid habits path", nil)
		}
		value, err := snapshot.ExportHabitsFromEngine(action.Destination, func(emit func([]byte) bool) (uint64, error) {
			return d.DictionaryLearningHabitsEngine.DictionaryLearningHabits(request.Options.Resources, request.Options.UserData, request.Options.Cache, request.Options.Dictionaries, emit)
		})
		if err != nil {
			return Err(err.Error(), nil)
		}
		return OK(value)
	}
	if operation.Operation == "export_snapshot" {
		var action struct {
			Operation       string `json:"operation"`
			Destination     string `json:"destination"`
			IncludeLearning bool   `json:"include_learning"`
		}
		if json.Unmarshal(request.Action, &action) != nil || !pathtrust.IsAbs(action.Destination) || d.DictionaryRequestEngine == nil {
			return Err("invalid snapshot destination", nil)
		}
		paths := query.Paths{Resources: request.Options.Resources, UserData: request.Options.UserData, Cache: request.Options.Cache, Dictionaries: request.Options.Dictionaries}
		value, err := snapshot.ExportLocalSnapshot(action.Destination, action.IncludeLearning, d.DictionaryRequestEngine, paths, func(emit func([]byte) bool) error {
			if d.DictionaryStateStreamEngine == nil {
				return nil
			}
			return d.DictionaryStateStreamEngine.DictionaryStateStream(request.Options.Resources, request.Options.UserData, request.Options.Cache, request.Options.Dictionaries, emit)
		})
		if err != nil {
			return Err(err.Error(), nil)
		}
		return OK(value)
	}
	if request.Options.Resources == "" || request.Options.UserData == "" || request.Options.Cache == "" || request.Options.Dictionaries == "" {
		return Err("invalid dictionary buffer", nil)
	}
	paths := request.Options
	switch operation.Operation {
	case "retry", "dismiss_failure":
		var action personalDictionaryFailureAction
		if json.Unmarshal(request.Action, &action) != nil || action.Operation != operation.Operation || action.RequestID == "" {
			return Err("invalid dictionary buffer", nil)
		}
		if request.Options.PreferencesDirectory == "" || !pathtrust.IsAbs(request.Options.PreferencesDirectory) {
			return Err("personal dictionary shared directory unavailable", nil)
		}
		store := personal.New(filepath.Join(request.Options.PreferencesDirectory, "PersonalDictionary"))
		var err error
		if operation.Operation == "retry" {
			err = store.Retry(action.RequestID)
		} else {
			err = store.DismissFailure(action.RequestID)
		}
		if err != nil {
			switch {
			case errors.Is(err, personal.ErrConflict):
				return Err("dictionary_conflict", nil)
			case errors.Is(err, personal.ErrBusy):
				return Err("dictionary_busy", nil)
			default:
				return Err("dictionary access unavailable", nil)
			}
		}
		state, readErr := store.Read()
		if readErr != nil {
			return Err("dictionary access unavailable", nil)
		}
		return OK(map[string]any{"pending_count": state.PendingCount()})
	case "export":
		var action personalDictionaryExportAction
		if json.Unmarshal(request.Action, &action) != nil || action.Operation != operation.Operation || (action.Format != "standard" && action.Format != "windows") || action.Limit == 0 || action.Limit > 1000 || action.Offset > 1_000_000 {
			return Err("invalid dictionary buffer", nil)
		}
		if request.Options.PreferencesDirectory == "" || !pathtrust.IsAbs(request.Options.PreferencesDirectory) {
			return Err("personal dictionary shared directory unavailable", nil)
		}
		state, err := personal.New(filepath.Join(request.Options.PreferencesDirectory, "PersonalDictionary")).Read()
		if err != nil {
			return Err("dictionary access unavailable", nil)
		}
		matching := make([]personal.Word, 0, len(state.Entries))
		for _, entry := range state.Entries {
			if entry.Kind == action.Kind {
				matching = append(matching, entry)
			}
		}
		hasMore := uint64(len(matching)) > uint64(action.Offset)+uint64(action.Limit)
		start := min(int(action.Offset), len(matching))
		end := min(start+int(action.Limit), len(matching))
		var builder strings.Builder
		for index, entry := range matching[start:end] {
			if index > 0 {
				builder.WriteByte('\n')
			}
			if action.Format == "windows" {
				fmt.Fprintf(&builder, "%s\t%s\t%d", entry.Key, entry.Value, entry.Weight)
			} else {
				fmt.Fprintf(&builder, "%s\t%s\t%d", entry.Value, entry.Key, entry.Weight)
			}
		}
		if builder.Len() > 0 {
			builder.WriteByte('\n')
		}
		return OK(map[string]any{"text": builder.String(), "has_more": hasMore})
	case "list":
		var action personalDictionaryListAction
		if json.Unmarshal(request.Action, &action) != nil || action.Limit == 0 || action.Limit > 1000 || action.Offset > 1_000_000 {
			return Err("invalid dictionary buffer", nil)
		}
		if d.PersonalDictionaryEngine == nil {
			return Err("engine_unavailable", nil)
		}
		kind := ""
		if action.Kind != nil {
			kind = *action.Kind
		}
		entries, more, err := personalDictionarySyncPage(dictionaryHostOptions{
			Resources: paths.Resources, UserData: paths.UserData, Cache: paths.Cache, Dictionaries: paths.Dictionaries,
		}, d.PersonalDictionaryEngine, action.Offset, action.Limit, kind, action.Query)
		if err != nil {
			return personalDictionaryEngineError(err)
		}
		rows := make([]personalDictionaryEntry, len(entries))
		for i, entry := range entries {
			rows[i] = personalDictionaryEntry{Kind: entry.Kind, Key: entry.Key, Value: entry.Value, Weight: entry.Weight, Source: "user"}
		}
		return OK(map[string]any{"entries": rows, "has_more": more})
	case "edit":
		var action personalDictionaryEditAction
		if json.Unmarshal(request.Action, &action) != nil || action.Operation != "edit" {
			return Err("invalid dictionary buffer", nil)
		}
		previous := personalDictionaryEntryToEngine(action.Previous)
		replacement := personalDictionaryEntryToEngine(action.Replacement)
		if previous == nil && replacement == nil {
			return Err("invalid dictionary entry", nil)
		}
		if d.PersonalDictionaryEngine == nil {
			return Err("engine_unavailable", nil)
		}
		if err := d.PersonalDictionaryEngine.UserDictionaryEdit(paths.Resources, paths.UserData, paths.Cache, paths.Dictionaries, previous, replacement, action.RequestID); err != nil {
			return personalDictionaryEngineError(err)
		}
		return OK(map[string]any{"edited": true})
	case "reset":
		if d.PersonalDictionaryEngine == nil {
			return Err("engine_unavailable", nil)
		}
		if request.Options.PreferencesDirectory != "" {
			if err := snapshot.DiscardPendingLearning(request.Options.PreferencesDirectory); err != nil {
				return Err("learned-data reset rejected", nil)
			}
		}
		if err := d.PersonalDictionaryEngine.UserDictionaryReset(paths.Resources, paths.UserData, paths.Cache, paths.Dictionaries); err != nil {
			return personalDictionaryEngineError(err)
		}
		result := map[string]any{"reset": true}
		if request.Options.PreferencesDirectory == "" {
			result["collections_requeued"] = 0
			return OK(result)
		}
		view, err := collections.RequeueEnabledAfterReset(request.Options.PreferencesDirectory)
		if err != nil {
			result["collections_requeued"] = nil
			result["collections_error"] = "learned-data reset collections unavailable"
			return OK(result)
		}
		queued := 0
		if view.Queued != nil {
			queued = *view.Queued
		}
		result["collections_requeued"] = queued
		return OK(result)
	default:
		return personalDictionaryNativeRequest(r, d)
	}
}

func personalDictionaryGoOwnedOperation(operation string, d *Deps, preferencesDirectory string) bool {
	switch operation {
	case "updates", "import_personal", "queue_edit", "import", "retry", "dismiss_failure", "export":
		return true
	case "learning_count":
		return d.DictionaryLearningCountEngine != nil
	case "list", "edit", "reset":
		return d.PersonalDictionaryEngine != nil && preferencesDirectory == ""
	default:
		return false
	}
}

func personalDictionaryNativeRequest(r *Request, d *Deps) []byte {
	if d.PersonalDictionaryRequestEngine == nil {
		return Err("invalid dictionary buffer", nil)
	}
	answer, err := d.PersonalDictionaryRequestEngine.PersonalDictionaryRequest(r.Params)
	if err != nil {
		return Err("engine_unavailable", nil)
	}
	return answer
}

func personalDictionaryImportTextGo(request personalDictionaryRequest) ([]byte, bool) {
	var action personalDictionaryImportTextAction
	if sjson.Unmarshal(request.Action, &action) != nil || action.Operation != "import" || action.RequestID == "" {
		return nil, false
	}
	kind, ok := personalDictionaryImportKind(action.Kind)
	if !ok {
		return nil, false
	}
	report, err := importx.Parse(kind, action.Format, action.Text, personalDictionaryRequestLimit)
	if err != nil || len(report.Entries) == 0 {
		return nil, false
	}
	words := make([]personal.Word, len(report.Entries))
	for index, entry := range report.Entries {
		words[index] = personal.Word{Kind: personalDictionaryQueueKind(action.Kind), Key: entry.Key, Value: entry.Value, Weight: entry.Weight}
	}
	store := personal.New(filepath.Join(request.Options.PreferencesDirectory, "PersonalDictionary"))
	if err := store.EnqueueImport(words, action.RequestID); err != nil {
		if errors.Is(err, personal.ErrInvalidRequest) || errors.Is(err, personal.ErrConflict) || errors.Is(err, personal.ErrTooMany) {
			return nil, false
		}
		return Err("dictionary access unavailable", nil), true
	}
	state, err := store.Read()
	if err != nil {
		return Err("dictionary access unavailable", nil), true
	}
	return OK(map[string]any{
		"applied":        len(words),
		"failed":         report.Failed,
		"first_failures": report.FirstFailures,
		"pending_count":  state.PendingCount(),
		"queued":         true,
		"truncated":      report.Truncated,
	}), true
}

func personalDictionaryImportKind(value string) (importx.Kind, bool) {
	switch value {
	case "pinyin":
		return importx.KindPinyin, true
	case "wubi":
		return importx.KindWubi, true
	case "wubi98":
		return importx.KindWubi98, true
	case "wubixsj":
		return importx.KindWubixsj, true
	case "quick_phrase":
		return importx.KindQuickPhrase, true
	case "english":
		return importx.KindEnglish, true
	case "cantonese":
		return importx.KindCantonese, true
	default:
		return "", false
	}
}

func personalDictionaryQueueKind(value string) string {
	if value == "quick_phrase" {
		return "quickPhrase"
	}
	return value
}

func personalDictionaryQueueEditGo(request personalDictionaryRequest) ([]byte, bool) {
	var action personalDictionaryEditAction
	if sjson.Unmarshal(request.Action, &action) != nil || (action.Operation != "queue_edit" && action.Operation != "edit") || action.RequestID == "" || action.Previous == nil && action.Replacement == nil {
		return nil, false
	}
	previous := personalDictionaryEntryToPersonal(action.Previous)
	replacement := personalDictionaryEntryToPersonal(action.Replacement)
	store := personal.New(filepath.Join(request.Options.PreferencesDirectory, "PersonalDictionary"))
	if err := store.Enqueue(previous, replacement, action.RequestID); err != nil {
		if errors.Is(err, personal.ErrInvalidRequest) || errors.Is(err, personal.ErrConflict) || errors.Is(err, personal.ErrTooMany) {
			return nil, false
		}
		return Err("dictionary access unavailable", nil), true
	}
	state, err := store.Read()
	if err != nil {
		return Err("dictionary access unavailable", nil), true
	}
	return OK(map[string]any{"pending_count": state.PendingCount(), "queued": true}), true
}

func personalDictionaryMobileListGo(request personalDictionaryRequest) ([]byte, bool) {
	var action personalDictionaryListAction
	if sjson.Unmarshal(request.Action, &action) != nil || action.Operation != "list" || action.Limit == 0 || action.Limit > 1000 || action.Offset > 1_000_000 {
		return nil, false
	}
	kind := ""
	if action.Kind != nil {
		kind = personalDictionaryQueueKind(*action.Kind)
	}
	store := personal.New(filepath.Join(request.Options.PreferencesDirectory, "PersonalDictionary"))
	state, err := store.RequestPage(action.Offset, kind, action.Query)
	if err != nil {
		return personalDictionaryStoreError(err), true
	}
	failed := make([]map[string]any, 0)
	for _, item := range state.Requests {
		if item.Status != "failed" {
			continue
		}
		label := "词条"
		if item.Replacement != nil {
			label = item.Replacement.Value
		} else if item.Previous != nil {
			label = item.Previous.Value
		}
		failed = append(failed, map[string]any{"request_id": item.ID, "label": label, "error": item.Error})
	}
	entries := make([]personalDictionaryEntry, len(state.Entries))
	for index, entry := range state.Entries {
		entries[index] = personalDictionaryEntry{Kind: entry.Kind, Key: entry.Key, Value: entry.Value, Weight: entry.Weight, Source: "user"}
	}
	pageKind := any(nil)
	if state.PageKind != "" {
		pageKind = state.PageKind
	}
	pageQuery := any(nil)
	if state.PageQuery != "" {
		pageQuery = state.PageQuery
	}
	return OK(map[string]any{
		"entries": entries, "has_more": state.HasMore, "pending_count": state.PendingCount(),
		"snapshot_date": state.SnapshotDate, "snapshot_error": nullableString(state.SnapshotError),
		"page_offset": state.PageOffset, "requested_page_offset": state.RequestedPageOffset,
		"page_kind": pageKind, "page_query": pageQuery, "failed_requests": failed,
	}), true
}

func personalDictionaryStoreError(err error) []byte {
	switch {
	case errors.Is(err, personal.ErrBusy):
		return Err("dictionary_busy", nil)
	case errors.Is(err, personal.ErrInvalidRequest), errors.Is(err, personal.ErrInvalidState):
		return Err("invalid dictionary buffer", nil)
	default:
		return Err("dictionary access unavailable", nil)
	}
}

func nullableString(value string) any {
	if value == "" {
		return nil
	}
	return value
}

func personalDictionaryEntryToPersonal(entry *personalDictionaryEntry) *personal.Word {
	if entry == nil {
		return nil
	}
	return &personal.Word{Kind: entry.Kind, Key: entry.Key, Value: entry.Value, Weight: entry.Weight}
}

func personalDictionaryImportPersonalGo(request personalDictionaryRequest) ([]byte, bool) {
	var action personalDictionaryImportPersonalAction
	if sjson.Unmarshal(request.Action, &action) != nil || action.Operation != "import_personal" || len(action.Text) > personalDictionaryRequestLimit || action.RequestID == "" {
		return nil, false
	}
	var file personalDictionaryImportFile
	if sjson.Unmarshal([]byte(action.Text), &file) != nil || file.Format != "msime-personal-dictionary" || file.Version != 1 || len(file.Entries) == 0 || len(file.Entries) > 128 {
		return nil, false
	}
	words := make([]personal.Word, len(file.Entries))
	for index, entry := range file.Entries {
		words[index] = personal.Word{Kind: entry.Kind, Key: entry.Key, Value: entry.Value, Weight: entry.Weight}
	}
	store := personal.New(filepath.Join(request.Options.PreferencesDirectory, "PersonalDictionary"))
	if err := store.EnqueueImport(words, action.RequestID); err != nil {
		if errors.Is(err, personal.ErrInvalidRequest) || errors.Is(err, personal.ErrConflict) || errors.Is(err, personal.ErrTooMany) {
			return nil, false
		}
		return Err("dictionary access unavailable", nil), true
	}
	state, err := store.Read()
	if err != nil {
		return Err("dictionary access unavailable", nil), true
	}
	return OK(map[string]any{"queued": true, "pending_count": state.PendingCount()}), true
}

func personalDictionaryEntryToEngine(entry *personalDictionaryEntry) *PersonalDictionaryEntry {
	if entry == nil {
		return nil
	}
	return &PersonalDictionaryEntry{Kind: entry.Kind, Key: entry.Key, Value: entry.Value, Weight: entry.Weight}
}

func personalDictionaryEngineError(err error) []byte {
	if strings.Contains(strings.ToLower(err.Error()), "busy") {
		return Err("dictionary_busy", nil)
	}
	return Err("dictionary_unavailable", nil)
}
