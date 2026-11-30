package svc

import (
	"encoding/json"
	"errors"

	"msime/core/base/pathtrust"
	"msime/core/base/sjson"
	"msime/core/clipboard/history"
	"msime/core/prefs"
	"msime/core/wire"
)

const mobileClipboardHistoryRequestLimit = 512 * 1024

type mobileClipboardHistoryRequest struct {
	_                    sjson.DenyUnknownFields
	Directory            *string         `json:"directory"`
	PreferencesDirectory *string         `json:"preferences_directory"`
	Action               json.RawMessage `json:"action"`
}

type mobileClipboardHistoryAction struct {
	Operation *string `json:"operation"`
}

type mobileClipboardHistoryEmptyAction struct {
	_         sjson.DenyUnknownFields
	Operation *string `json:"operation"`
}

type mobileClipboardHistoryTextAction struct {
	_         sjson.DenyUnknownFields
	Operation *string `json:"operation"`
	Text      *string `json:"text"`
}

type mobileClipboardHistoryCaptureAction struct {
	_         sjson.DenyUnknownFields
	Operation *string `json:"operation"`
	Text      *string `json:"text"`
}

type mobileClipboardHistoryPinnedAction struct {
	_         sjson.DenyUnknownFields
	Operation *string `json:"operation"`
	Text      *string `json:"text"`
	Pinned    *bool   `json:"pinned"`
}

type mobileClipboardHistoryCategoryAction struct {
	_         sjson.DenyUnknownFields
	Operation *string `json:"operation"`
	Text      *string `json:"text"`
	ID        *string `json:"id"`
}

type mobileClipboardHistoryCategoryNameAction struct {
	_         sjson.DenyUnknownFields
	Operation *string `json:"operation"`
	ID        *string `json:"id"`
	Name      *string `json:"name"`
}

type mobileClipboardHistoryNameAction struct {
	_         sjson.DenyUnknownFields
	Operation *string `json:"operation"`
	Name      *string `json:"name"`
}

type mobileClipboardHistoryManyAction struct {
	_         sjson.DenyUnknownFields
	Operation *string   `json:"operation"`
	Texts     *[]string `json:"texts"`
}

type mobileClipboardHistoryEntry struct {
	_           sjson.DenyUnknownFields
	Text        *string `json:"text"`
	TimestampMs *uint64 `json:"timestampMs"`
	Pinned      *bool   `json:"pinned"`
	CategoryID  *string `json:"categoryId"`
}

type mobileClipboardHistoryRestoreAction struct {
	_         sjson.DenyUnknownFields
	Operation *string                        `json:"operation"`
	Entries   *[]mobileClipboardHistoryEntry `json:"entries"`
}

type mobileClipboardHistoryReplaceAction struct {
	_           sjson.DenyUnknownFields
	Operation   *string `json:"operation"`
	Text        *string `json:"text"`
	Replacement *string `json:"replacement"`
}

func init() { addArea("mobile_clipboard_history", mobileClipboardHistoryRegister) }

func mobileClipboardHistoryRegister(c *wire.Core, _ *Deps) {
	Handle(c, Spec{Name: "mobile_clipboard_history", Shape: wire.ShapeBuf, Args: []wire.Arg{{Name: "request", Enc: wire.EncJSON}}}, mobileClipboardHistory)
}

func mobileClipboardHistory(r *Request) []byte {
	if len(r.Params) > mobileClipboardHistoryRequestLimit {
		return Err("invalid mobile clipboard request buffer", nil)
	}
	var request mobileClipboardHistoryRequest
	if sjson.Unmarshal(r.Params, &request) != nil || request.Directory == nil || request.Action == nil {
		return Err("invalid mobile clipboard request document", nil)
	}
	if !mobileClipboardHistoryValidDirectory(*request.Directory) {
		return Err("invalid mobile clipboard directory", nil)
	}
	preferencesDirectory := *request.Directory
	if request.PreferencesDirectory != nil {
		preferencesDirectory = *request.PreferencesDirectory
		if !mobileClipboardHistoryValidDirectory(preferencesDirectory) {
			return Err("invalid mobile clipboard preferences directory", nil)
		}
	}
	limit := mobileClipboardHistoryLimit(preferencesDirectory)
	path := pathtrust.Join(pathtrust.Join(*request.Directory, "MSIME"), "clipboard_history.json")
	store := history.OpenWithLimit(path, limit)

	var header mobileClipboardHistoryAction
	if sjson.Unmarshal(request.Action, &header) != nil || header.Operation == nil {
		return Err("invalid mobile clipboard request document", nil)
	}
	switch *header.Operation {
	case "categories":
		var action mobileClipboardHistoryEmptyAction
		if !mobileClipboardHistoryDecodeAction(request.Action, &action) {
			return Err("invalid mobile clipboard request document", nil)
		}
		categories, err := store.Categories()
		if err != nil {
			return Err("mobile clipboard categories unavailable", nil)
		}
		return OK(map[string]any{"categories": categories, "maxCategories": history.MaxCategories, "maxNameCharacters": history.MaxCategoryNameCharacters})
	case "add_category":
		var action mobileClipboardHistoryNameAction
		if !mobileClipboardHistoryDecodeAction(request.Action, &action) || action.Name == nil {
			return Err("invalid mobile clipboard request document", nil)
		}
		if _, err := store.AddCategory(*action.Name); err != nil {
			if errors.Is(err, history.ErrInvalidInput) {
				return Err("invalid clipboard category name or category limit reached", nil)
			}
			return Err("mobile clipboard categories unavailable", nil)
		}
		return OK(map[string]any{"updated": true})
	case "rename_category":
		var action mobileClipboardHistoryCategoryNameAction
		if !mobileClipboardHistoryDecodeAction(request.Action, &action) || action.ID == nil || action.Name == nil {
			return Err("invalid mobile clipboard request document", nil)
		}
		updated, err := store.RenameCategory(*action.ID, *action.Name)
		if err != nil {
			return Err("mobile clipboard category rename failed", nil)
		}
		return OK(map[string]any{"updated": updated})
	case "remove_category":
		var action mobileClipboardHistoryCategoryNameAction
		if !mobileClipboardHistoryDecodeAction(request.Action, &action) || action.ID == nil {
			return Err("invalid mobile clipboard request document", nil)
		}
		updated, err := store.RemoveCategory(*action.ID)
		if err != nil {
			return Err("mobile clipboard category removal failed", nil)
		}
		return OK(map[string]any{"updated": updated})
	case "set_category":
		var action mobileClipboardHistoryCategoryAction
		if !mobileClipboardHistoryDecodeAction(request.Action, &action) || action.Text == nil {
			return Err("invalid mobile clipboard request document", nil)
		}
		if len(*action.Text) == 0 || len(*action.Text) > history.MaxMobileTextBytes {
			return Err("invalid mobile clipboard entry", nil)
		}
		updated, err := store.SetCategory(*action.Text, action.ID)
		if err != nil {
			return Err("mobile clipboard category update failed", nil)
		}
		return OK(map[string]any{"updated": updated})
	case "export_text":
		var action mobileClipboardHistoryEmptyAction
		if !mobileClipboardHistoryDecodeAction(request.Action, &action) {
			return Err("invalid mobile clipboard request document", nil)
		}
		if err := store.Load(); err != nil {
			return Err("mobile clipboard history unavailable", nil)
		}
		return OK(map[string]any{"text": store.ExportText(), "count": len(store.Entries()), "limit": store.Limit()})
	case "load":
		var action mobileClipboardHistoryEmptyAction
		if !mobileClipboardHistoryDecodeAction(request.Action, &action) {
			return Err("invalid mobile clipboard request document", nil)
		}
		if err := store.Load(); err != nil {
			return Err("mobile clipboard history unavailable", nil)
		}
		categories, err := store.Categories()
		if err != nil {
			return Err("mobile clipboard categories unavailable", nil)
		}
		return OK(map[string]any{"entries": store.Entries(), "limit": store.Limit(), "categories": categories})
	case "capture":
		var action mobileClipboardHistoryCaptureAction
		if !mobileClipboardHistoryDecodeAction(request.Action, &action) || action.Text == nil {
			return Err("invalid mobile clipboard request document", nil)
		}
		if !history.MobileTextIsValid(*action.Text) {
			return OK(map[string]any{"captured": false, "reason": "invalid"})
		}
		captured, err := store.PushMobile(*action.Text)
		if err != nil {
			return Err("mobile clipboard capture failed", nil)
		}
		return OK(map[string]any{"captured": captured, "reason": mobileClipboardHistoryReason(captured, "full"), "limit": store.Limit(), "entries": store.Entries()})
	case "set_pinned":
		var action mobileClipboardHistoryPinnedAction
		if !mobileClipboardHistoryDecodeAction(request.Action, &action) || action.Text == nil || action.Pinned == nil {
			return Err("invalid mobile clipboard request document", nil)
		}
		if len(*action.Text) == 0 || len(*action.Text) > history.MaxMobileTextBytes {
			return Err("invalid mobile clipboard entry", nil)
		}
		updated, err := store.SetPinned(*action.Text, *action.Pinned)
		if err != nil {
			return Err("mobile clipboard pin update failed", nil)
		}
		return OK(map[string]any{"updated": updated, "limit": store.Limit(), "entries": store.Entries()})
	case "remove":
		var action mobileClipboardHistoryTextAction
		if !mobileClipboardHistoryDecodeAction(request.Action, &action) || action.Text == nil {
			return Err("invalid mobile clipboard request document", nil)
		}
		if len(*action.Text) == 0 || len(*action.Text) > history.MaxMobileTextBytes {
			return Err("invalid mobile clipboard entry", nil)
		}
		removed, err := store.Remove(*action.Text)
		if err != nil {
			return Err("mobile clipboard removal failed", nil)
		}
		return OK(map[string]any{"removed": removed, "limit": store.Limit(), "entries": store.Entries()})
	case "remove_many":
		var action mobileClipboardHistoryManyAction
		if !mobileClipboardHistoryDecodeAction(request.Action, &action) || action.Texts == nil || len(*action.Texts) == 0 || len(*action.Texts) > history.MaxEntries || mobileClipboardHistoryInvalidTexts(*action.Texts) {
			return Err("invalid mobile clipboard entries", nil)
		}
		removed, err := store.RemoveMany(*action.Texts)
		if err != nil {
			return Err("mobile clipboard removal failed", nil)
		}
		return OK(map[string]any{"removed": removed, "limit": store.Limit(), "entries": store.Entries()})
	case "restore_many":
		var action mobileClipboardHistoryRestoreAction
		if !mobileClipboardHistoryDecodeAction(request.Action, &action) || action.Entries == nil || len(*action.Entries) > history.MaxEntries {
			return Err("invalid mobile clipboard entries", nil)
		}
		entries := make([]history.Entry, 0, len(*action.Entries))
		for _, entry := range *action.Entries {
			if entry.Text == nil || entry.TimestampMs == nil || entry.Pinned == nil {
				return Err("invalid mobile clipboard request document", nil)
			}
			entries = append(entries, history.Entry{Text: *entry.Text, TimestampMs: *entry.TimestampMs, Pinned: *entry.Pinned, CategoryID: entry.CategoryID})
		}
		if err := store.RestoreMany(entries); err != nil {
			return Err("mobile clipboard restore failed", nil)
		}
		return OK(map[string]any{"restored": true, "limit": store.Limit(), "entries": store.Entries()})
	case "replace":
		var action mobileClipboardHistoryReplaceAction
		if !mobileClipboardHistoryDecodeAction(request.Action, &action) || action.Text == nil || action.Replacement == nil {
			return Err("invalid mobile clipboard request document", nil)
		}
		if len(*action.Text) == 0 || len(*action.Text) > history.MaxMobileTextBytes {
			return Err("invalid mobile clipboard entry", nil)
		}
		outcome, err := store.Replace(*action.Text, *action.Replacement)
		if err != nil {
			return Err("mobile clipboard replace failed", nil)
		}
		var reason any
		switch outcome {
		case history.NotFound:
			reason = "not_found"
		case history.Invalid:
			reason = "invalid"
		}
		return OK(map[string]any{"replaced": reason == nil, "merged": outcome == history.Merged, "reason": reason, "limit": store.Limit(), "entries": store.Entries()})
	case "clear_if_disabled":
		var action mobileClipboardHistoryEmptyAction
		if !mobileClipboardHistoryDecodeAction(request.Action, &action) {
			return Err("invalid mobile clipboard request document", nil)
		}
		cleared, err := prefs.NewPreferencesStore(preferencesDirectory).ClearDisabledClipboardHistoryAt(path)
		if err != nil {
			return Err("mobile clipboard retention check failed", nil)
		}
		return OK(map[string]any{"cleared": cleared})
	case "clear":
		var action mobileClipboardHistoryEmptyAction
		if !mobileClipboardHistoryDecodeAction(request.Action, &action) {
			return Err("invalid mobile clipboard request document", nil)
		}
		if err := store.Clear(); err != nil {
			return Err("mobile clipboard clear failed", nil)
		}
		return OK(map[string]any{"cleared": true, "limit": store.Limit(), "entries": []history.Entry{}})
	default:
		return Err("invalid mobile clipboard request document", nil)
	}
}

func mobileClipboardHistoryDecodeAction(data []byte, target any) bool {
	return sjson.Unmarshal(data, target) == nil
}

func mobileClipboardHistoryValidDirectory(directory string) bool {
	return len(directory) <= 16*1024 && pathtrust.IsAbs(directory)
}

func mobileClipboardHistoryLimit(directory string) int {
	snapshot, err := prefs.NewPreferencesStore(directory).Load()
	if err != nil {
		return history.DefaultLimit
	}
	return int(snapshot.Preferences.ClipboardHistoryLimit)
}

func mobileClipboardHistoryInvalidTexts(texts []string) bool {
	for _, text := range texts {
		if len(text) == 0 || len(text) > history.MaxMobileTextBytes {
			return true
		}
	}
	return false
}

func mobileClipboardHistoryReason(ok bool, reason string) any {
	if ok {
		return nil
	}
	return reason
}
