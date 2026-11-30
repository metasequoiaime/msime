package svc

import (
	"msime/core/base/pathtrust"
	"msime/core/base/sjson"
	"msime/core/clipboard/history"
	"msime/core/prefs"
	"msime/core/wire"
)

const (
	clipboardHistoryRequestLimit   = 131072
	clipboardHistoryDirectoryLimit = 16384
)

type clipboardHistoryCaptureRequest struct {
	_         sjson.DenyUnknownFields
	Directory *string `json:"directory"`
	Text      *string `json:"text"`
}

func init() { addArea("clipboard_history", clipboardHistoryRegister) }

func clipboardHistoryRegister(c *wire.Core, _ *Deps) {
	Handle(c, Spec{Name: "capture_clipboard_history", Shape: wire.ShapeBuf, Args: []wire.Arg{{Name: "request", Enc: wire.EncJSON}}}, captureClipboardHistory)
	Handle(c, Spec{Name: "load_clipboard_history", Shape: wire.ShapeBuf, Args: []wire.Arg{{Name: "directory", Enc: wire.EncText}}}, loadClipboardHistory)
	Handle(c, Spec{Name: "remove_clipboard_history", Shape: wire.ShapeBuf, Args: []wire.Arg{{Name: "request", Enc: wire.EncJSON}}}, removeClipboardHistory)
}

func captureClipboardHistory(r *Request) []byte {
	if len(r.Params) > clipboardHistoryRequestLimit {
		return Err("invalid history capture buffer", nil)
	}
	var request clipboardHistoryCaptureRequest
	if sjson.Unmarshal(r.Params, &request) != nil || request.Directory == nil || request.Text == nil {
		return Err("invalid history capture document", nil)
	}
	if !clipboardHistoryValidDirectory(*request.Directory) || len(*request.Text) > history.MaxTextBytes {
		return Err("invalid history capture parameters", nil)
	}
	captured, err := prefs.NewPreferencesStore(*request.Directory).CaptureClipboardText(*request.Text)
	if err != nil {
		return Err("clipboard history capture failed", nil)
	}
	return OK(map[string]bool{"captured": captured})
}

func loadClipboardHistory(r *Request) []byte {
	var directory string
	if failure := r.Parse(&directory); failure != nil {
		return failure
	}
	if len(directory) > clipboardHistoryDirectoryLimit {
		return Err("invalid history directory buffer", nil)
	}
	if !pathtrust.IsAbs(directory) {
		return Err("history directory must be absolute", nil)
	}
	runtime, err := prefs.NewPreferencesStore(directory).LoadForRuntime()
	if err != nil {
		return Err("history preferences unavailable", nil)
	}
	if !runtime.Snapshot.Preferences.ClipboardHistory {
		return OK(map[string]any{"enabled": false, "entries": []string{}})
	}
	store := history.OpenWithLimit(pathtrust.Join(directory, "clipboard_history.json"), int(runtime.Snapshot.Preferences.ClipboardHistoryLimit))
	if err := store.Load(); err != nil {
		return Err("clipboard history unavailable", nil)
	}
	entries := make([]string, 0, len(store.Entries()))
	for _, entry := range store.Entries() {
		entries = append(entries, entry.Text)
	}
	return OK(map[string]any{"enabled": true, "entries": entries})
}

func removeClipboardHistory(r *Request) []byte {
	if len(r.Params) > clipboardHistoryRequestLimit {
		return Err("invalid history removal buffer", nil)
	}
	var request clipboardHistoryCaptureRequest
	if sjson.Unmarshal(r.Params, &request) != nil || request.Directory == nil || request.Text == nil {
		return Err("invalid history removal document", nil)
	}
	if !clipboardHistoryValidDirectory(*request.Directory) {
		return Err("invalid history directory", nil)
	}
	if len(*request.Text) == 0 || len(*request.Text) > history.MaxTextBytes {
		return Err("invalid history entry", nil)
	}
	runtime, err := prefs.NewPreferencesStore(*request.Directory).LoadForRuntime()
	if err != nil {
		return Err("history preferences unavailable", nil)
	}
	if !runtime.Snapshot.Preferences.ClipboardHistory {
		return Err("clipboard history disabled", nil)
	}
	store := history.OpenWithLimit(pathtrust.Join(*request.Directory, "clipboard_history.json"), int(runtime.Snapshot.Preferences.ClipboardHistoryLimit))
	removed, err := store.Remove(*request.Text)
	if err != nil {
		return Err("clipboard history removal failed", nil)
	}
	return OK(map[string]bool{"removed": removed})
}

func clipboardHistoryValidDirectory(directory string) bool {
	return len(directory) <= clipboardHistoryDirectoryLimit && pathtrust.IsAbs(directory)
}
