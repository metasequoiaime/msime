package svc

import (
	"encoding/json"

	"msime/core/base/pathtrust"
	"msime/core/base/sjson"
	"msime/core/clipboard/history"
	"msime/core/prefs"
	"msime/core/wire"
)

const desktopClipboardHistoryRequestLimit = 131072

type desktopClipboardHistoryRequest struct {
	_         sjson.DenyUnknownFields
	Directory string          `json:"directory"`
	Action    json.RawMessage `json:"action"`
}

type desktopClipboardHistoryOperation struct {
	Operation string `json:"operation"`
}

type desktopClipboardHistoryEntryAction struct {
	_         sjson.DenyUnknownFields
	Operation string `json:"operation"`
	Text      string `json:"text"`
	Pinned    bool   `json:"pinned"`
}

func init() { addArea("desktop_clipboard_history", desktopClipboardHistoryRegister) }

func desktopClipboardHistoryRegister(c *wire.Core, _ *Deps) {
	Handle(c, Spec{Name: "desktop_clipboard_history", Shape: wire.ShapeBuf, Args: []wire.Arg{{Name: "request", Enc: wire.EncJSON}}}, desktopClipboardHistory)
}

func desktopClipboardHistory(r *Request) []byte {
	if len(r.Params) == 0 || len(r.Params) > desktopClipboardHistoryRequestLimit {
		return Err("clipboard_history_invalid", nil)
	}
	var request desktopClipboardHistoryRequest
	if sjson.Unmarshal(r.Params, &request) != nil || !desktopClipboardHistoryValidDirectory(request.Directory) || len(request.Action) == 0 {
		return Err("clipboard_history_invalid", nil)
	}
	var operation desktopClipboardHistoryOperation
	if sjson.Unmarshal(request.Action, &operation) != nil || operation.Operation == "" {
		return Err("clipboard_history_invalid", nil)
	}
	store := prefs.NewPreferencesStore(request.Directory)
	limit := history.DefaultLimit
	if runtimeSnapshot, err := store.LoadForRuntime(); err == nil {
		limit = int(runtimeSnapshot.Snapshot.Preferences.ClipboardHistoryLimit)
	}
	historyStore := history.OpenWithLimit(pathtrust.Join(request.Directory, "clipboard_history.json"), limit)
	switch operation.Operation {
	case "list":
		if !desktopClipboardHistoryDecodeEmpty(request.Action, "list") {
			return Err("clipboard_history_invalid", nil)
		}
	case "sync":
		if !desktopClipboardHistoryDecodeEmpty(request.Action, "sync") {
			return Err("clipboard_history_invalid", nil)
		}
		enabled, err := desktopClipboardHistoryEnabled(store)
		if err != nil {
			return Err("clipboard_history_unavailable", nil)
		}
		if !enabled {
			return Err("clipboard_history_disabled", nil)
		}
		// Windows 原生剪贴板读取仍由 Rust 宿主处理，桌面壳在 macOS 和 Linux
		// 通过 capture_clipboard_history 捕获变化。
		return Err("clipboard_history_unavailable", nil)
	case "clear":
		if !desktopClipboardHistoryDecodeEmpty(request.Action, "clear") {
			return Err("clipboard_history_invalid", nil)
		}
		if err := historyStore.Clear(); err != nil {
			return Err("clipboard_history_unavailable", nil)
		}
	case "set_pinned":
		var action desktopClipboardHistoryEntryAction
		if sjson.Unmarshal(request.Action, &action) != nil || action.Operation != operation.Operation || !desktopClipboardHistoryValidText(action.Text) {
			return Err("clipboard_history_invalid", nil)
		}
		if _, err := historyStore.SetPinned(action.Text, action.Pinned); err != nil {
			return Err("clipboard_history_unavailable", nil)
		}
	case "remove":
		var action struct {
			_         sjson.DenyUnknownFields
			Operation string `json:"operation"`
			Text      string `json:"text"`
		}
		if sjson.Unmarshal(request.Action, &action) != nil || action.Operation != operation.Operation || !desktopClipboardHistoryValidText(action.Text) {
			return Err("clipboard_history_invalid", nil)
		}
		if _, err := historyStore.Remove(action.Text); err != nil {
			return Err("clipboard_history_unavailable", nil)
		}
	default:
		return Err("clipboard_history_invalid", nil)
	}
	enabled, err := desktopClipboardHistoryEnabled(store)
	if err != nil {
		return Err("clipboard_history_unavailable", nil)
	}
	entries := []history.Entry{}
	if enabled {
		if err := historyStore.Load(); err != nil {
			return Err("clipboard_history_unavailable", nil)
		}
		entries = append(entries, historyStore.Entries()...)
	}
	return OK(map[string]any{"enabled": enabled, "entries": entries})
}

func desktopClipboardHistoryEnabled(store *prefs.PreferencesStore) (bool, error) {
	snapshot, err := store.Load()
	if err != nil {
		return false, err
	}
	return snapshot.Preferences.ClipboardHistory, nil
}

func desktopClipboardHistoryDecodeEmpty(raw []byte, operation string) bool {
	var action struct {
		_         sjson.DenyUnknownFields
		Operation string `json:"operation"`
	}
	return sjson.Unmarshal(raw, &action) == nil && action.Operation == operation
}

func desktopClipboardHistoryValidDirectory(directory string) bool {
	return len(directory) <= 16384 && pathtrust.IsAbs(directory)
}

func desktopClipboardHistoryValidText(value string) bool {
	return value != "" && len(value) <= history.MaxTextBytes
}
