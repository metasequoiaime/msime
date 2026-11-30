package svc

import (
	"encoding/json"
	"errors"
	"path/filepath"
	"runtime"
	"strconv"
	"sync"
	"syscall"
	"unicode/utf8"

	"msime/core/base/pathtrust"
	"msime/core/base/sjson"
	"msime/core/keychord"
	"msime/core/prefs"
	"msime/core/prefs/settingsdoc"
	"msime/core/wire"
)

// This file is the prefs area: the preference C export rows of crates/host-api/src/dispatch/table.rs over core/prefs, core/prefs/settingsdoc and core/keychord. Each handler decodes its row as builtin::decode does (DecodeRow), then does what the export does after its bytes are taken, with the same bounds and error texts, and answers as the export's response closure does (crates/host-api/src/lib.rs response): {"ok":true,"value":v} with v as serde_json::to_value writes it (keys sorted at every level), or {"ok":false,"error":text}.
//
//   - check_toggle_hotkey {request} (table.rs:111, ffi/host.rs:1038-1083)
//   - default_preferences (table.rs:131, ffi/host.rs:426-433)
//   - export_settings {directory} (table.rs:148, ffi/host.rs:725-753)
//   - import_settings {directory, expected_revision, document} (table.rs:156, ffi/host.rs:755-801)
//   - load_preferences {directory} (table.rs:164, ffi/host.rs:896-937)
//   - recover_preferences {directory} (table.rs:200, ffi/host.rs:3115-3125)
//   - repair_preferences {directory} (table.rs:204, ffi/host.rs:3128-3138)
//   - restore_default_preferences {directory, expected_revision} (table.rs:215, ffi/host.rs:691-723)
//   - save_preferences {directory, expected_revision, snapshot} (table.rs:216, ffi/host.rs:3195-3255)
//   - text_trackpad_options (table.rs:241, ffi/host.rs:434-445)
//   - toggle_hotkey_chords {request} (table.rs:243, ffi/host.rs:1000-1036)
//   - touch_quick_symbols {value} (table.rs:244, ffi/host.rs:13-37)
//   - try_load_preferences {directory} (table.rs:248, ffi/host.rs:3089-3110)
//
// The rows are compiled into every Rust target, so the area registers them on every GOOS. settings.save_preferences, the settings host's name for save_preferences, is prefs_settings_save.go's (darwin and windows) and P2-44's (Linux).
//
// Persisted state: inventory entries preferences (<state_root>/preferences.json and preferences.lock, read and written through prefs.PreferencesStore), preferences-corrupt-backup (written by Recover and RecoverMalformed before a repair) and clipboard-history-desktop (<state_root>/clipboard_history.json, removed by ClearDisabledClipboardHistory after a save or restore that leaves the history off). This file adds no file access of its own.
//
// 有状态路由须等 Go HTTP 出口一并迁移后切换；InstallNetwork 由同一 core 的网络服务注入，不为 Rust 客户端增加快照同步接口。
// load_preferences 的未知键诊断尚无 Go 接收端；路径列表只消费一次。读取缓存按注册实例保存，无锁目录记忆仍由 docfile 按进程保存。

// The bounds the exports check on their buffers before reading them.
const (
	// prefsDirectoryLimit is the bound of every directory buffer (ffi/host.rs:706, :738, :774, :912, :3101, :3150, :3215).
	prefsDirectoryLimit = 16384
	// prefsRequestLimit is the bound of the touch_quick_symbols, toggle_hotkey_chords and check_toggle_hotkey requests (ffi/host.rs:22, :1022, :1063).
	prefsRequestLimit = 64 * 1024
	// prefsSnapshotLimit is PREFERENCES_DOCUMENT_LIMIT (crates/host-api/src/lib.rs:102), the bound of a saved snapshot.
	prefsSnapshotLimit = 1 << 20
)

// The error texts the exports answer with before they reach the store.
const (
	prefsDirectoryBuffer   = "invalid preferences directory buffer"
	prefsDirectoryEncoding = "invalid preferences directory encoding"
	prefsDirectoryRelative = "preferences directory must be absolute"
	prefsSaveBuffer        = "invalid preferences save buffer"
	prefsSnapshotInvalid   = "invalid preferences snapshot"
	prefsFormatUnsupported = "unsupported preferences format"
	prefsSettingsConflict  = "settings_conflict"
	prefsTouchSymbols      = "invalid_touch_symbols"
	prefsHotkeyBuffer      = "invalid toggle hotkey request buffer"
	prefsHotkeyRequest     = "invalid toggle hotkey request"
	prefsKeybindings       = "invalid keybindings"
)

// prefsRow is one row of the area: its spec, the args DecodeRow reads, and what the export does with the decoded args: a value, or an error text.
type prefsRow struct {
	spec Spec
	args []RowArg
	call func(state *prefsContext, args []any) (any, string)
}

// prefsRowSpec is a row's Spec as the C export rows describe it (table.rs): never a job, no store, no cancel target, the envelope returned; writes says writes_preferences.
func prefsRowSpec(name, shape string, args []RowArg, writes bool) Spec {
	s := Spec{Name: name, Shape: shape, Args: RowArgs(args)}
	if writes {
		s.Flags = FlagWritesPreferences
	}
	return s
}

// prefsRows are the area's rows in table.rs order.
var prefsRows = func() []prefsRow {
	directory := []RowArg{{Name: "directory", Kind: KindText}}
	request := []RowArg{{Name: "request", Kind: KindJSON}}
	value := []RowArg{{Name: "value", Kind: KindJSON}}
	restore := []RowArg{{Name: "directory", Kind: KindText}, {Name: "expected_revision", Kind: KindU64}}
	save := []RowArg{{Name: "directory", Kind: KindText}, {Name: "expected_revision", Kind: KindU64}, {Name: "snapshot", Kind: KindJSON}}
	importArgs := []RowArg{{Name: "directory", Kind: KindText}, {Name: "expected_revision", Kind: KindU64}, {Name: "document", Kind: KindText}}
	return []prefsRow{
		{prefsRowSpec("check_toggle_hotkey", wire.ShapeBuf, request, false), request, prefsCheckToggleHotkey},
		{prefsRowSpec("default_preferences", wire.ShapeVoid, nil, false), nil, prefsDefaultPreferences},
		{prefsRowSpec("export_settings", wire.ShapeBuf, directory, false), directory, prefsExportSettings},
		{prefsRowSpec("import_settings", wire.ShapeMulti, importArgs, true), importArgs, prefsImportSettings},
		{prefsRowSpec("load_preferences", wire.ShapeBuf, directory, false), directory, prefsLoadPreferences},
		{prefsRowSpec("recover_preferences", wire.ShapeBuf, directory, true), directory, func(state *prefsContext, args []any) (any, string) { return prefsRecover(state, args, false) }},
		{prefsRowSpec("repair_preferences", wire.ShapeBuf, directory, true), directory, func(state *prefsContext, args []any) (any, string) { return prefsRecover(state, args, true) }},
		{prefsRowSpec("restore_default_preferences", wire.ShapeMulti, restore, true), restore, prefsRestoreDefaults},
		{prefsRowSpec("save_preferences", wire.ShapeMulti, save, true), save, prefsSavePreferences},
		{prefsRowSpec("text_trackpad_options", wire.ShapeVoid, nil, false), nil, prefsTextTrackpadOptions},
		{prefsRowSpec("toggle_hotkey_chords", wire.ShapeBuf, request, false), request, prefsToggleHotkeyChords},
		{prefsRowSpec("touch_quick_symbols", wire.ShapeBuf, value, false), value, prefsTouchQuickSymbols},
		{prefsRowSpec("try_load_preferences", wire.ShapeBuf, directory, false), directory, prefsTryLoadPreferences},
	}
}()

// prefsSaveRow is the save_preferences row, which settings.save_preferences calls as dispatch::call does.
var prefsSaveRow = func() prefsRow {
	for _, row := range prefsRows {
		if row.spec.Name == "save_preferences" {
			return row
		}
	}
	panic("svc: the prefs area has no save_preferences row")
}()

func init() {
	addArea("prefs", prefsRegister)
}

// prefsRegister adds every row.
func prefsRegister(c *wire.Core, d *Deps) {
	state := newPrefsContext(d)
	for _, row := range prefsRows {
		Handle(c, row.spec, func(r *Request) []byte {
			return prefsInvoke(state, row, r.Method, r.Params)
		})
	}
}

// prefsInvoke is builtin::invoke for a row that returns an envelope over the export's response: params the row cannot decode are dispatch_invalid_params for method, an export error is {"ok":false,"error":text}, and a value is {"ok":true,"value":value}.
func prefsInvoke(state *prefsContext, row prefsRow, method string, params []byte) []byte {
	args, err := DecodeRow(row.spec.Shape, row.args, params)
	if err != nil {
		return InvalidParams(method, err.Error())
	}
	value, failure := row.call(state, args)
	if failure != "" {
		return Err(failure, nil)
	}
	return OK(value)
}

// prefsValue is serde_json::to_value(v) as the envelope writes it: v through sjson, then read back as a serde_json::Value, so every object has its keys sorted. A failure is the error text the export answers with (e.to_string()).
func prefsValue(v any) (any, string) {
	raw, err := sjson.Marshal(v)
	if err != nil {
		return nil, err.Error()
	}
	sorted, err := CanonicalJSON(raw)
	if err != nil {
		return nil, err.Error()
	}
	return json.RawMessage(sorted), ""
}

// prefsDirectory is the directory check every store row makes before it reads its directory (ffi.rs parse_absolute_path): at most 16384 bytes, UTF-8 and absolute as Path::is_absolute judges.
func prefsDirectory(text string) (string, string) {
	if len(text) > prefsDirectoryLimit {
		return "", prefsDirectoryBuffer
	}
	if !utf8.ValidString(text) {
		return "", prefsDirectoryEncoding
	}
	if !pathtrust.IsAbs(text) {
		return "", prefsDirectoryRelative
	}
	return text, ""
}

// prefsErrorText is PreferencesError's to_string as Rust writes it. Every kind's message is Go's own except Io, whose wrapped std::io::Error Rust writes as prefsIoText does.
func prefsErrorText(err error) string {
	var e *prefs.PreferencesError
	if errors.As(err, &e) && e.Kind == prefs.PreferencesIo && e.Err != nil {
		return (&prefs.PreferencesError{Kind: prefs.PreferencesIo}).Error() + prefsIoText(e.Err)
	}
	return err.Error()
}

// prefsIoText is std::io::Error's Display for the error at the end of err's chain: an OS error is "<strerror> (os error N)", where Go's unix error table holds strerror with its first letter lowered (mkerrors.sh) and Windows' holds FormatMessage's text as Rust reads it; any other error is the message Rust's io::Error::new carries, which core/prefs keeps as the innermost error's text (for example "preferences directory is not a real directory").
func prefsIoText(err error) string {
	for {
		next := errors.Unwrap(err)
		if next == nil {
			break
		}
		err = next
	}
	var errno syscall.Errno
	if !errors.As(err, &errno) {
		return err.Error()
	}
	text := errno.Error()
	if runtime.GOOS != "windows" && text != "" && text[0] >= 'a' && text[0] <= 'z' {
		text = string(text[0]-'a'+'A') + text[1:]
	}
	return text + " (os error " + strconv.FormatUint(uint64(errno), 10) + ")"
}

// prefsDefaultPreferences is msime_client_default_preferences: Preferences::default.
func prefsDefaultPreferences(_ *prefsContext, _ []any) (any, string) {
	return prefsValue(prefs.DefaultPreferences())
}

// prefsTrackpadRange is the {minimum, maximum} json! writes for one step bound.
type prefsTrackpadRange struct {
	Maximum uint16 `json:"maximum"`
	Minimum uint16 `json:"minimum"`
}

// prefsTextTrackpadOptions is msime_client_text_trackpad_options: the trackpad defaults and the two step ranges.
func prefsTextTrackpadOptions(_ *prefsContext, _ []any) (any, string) {
	return prefsValue(map[string]any{
		"defaults":      prefs.DefaultTextTrackpadPreferences(),
		"horizontal_dp": prefsTrackpadRange{Minimum: prefs.TextTrackpadHorizontalMinDp, Maximum: prefs.TextTrackpadHorizontalMaxDp},
		"vertical_dp":   prefsTrackpadRange{Minimum: prefs.TextTrackpadVerticalMinDp, Maximum: prefs.TextTrackpadVerticalMaxDp},
	})
}

// prefsTouchSymbolsRequest is the Request of msime_client_touch_quick_symbols (ffi/host.rs:27-31).
type prefsTouchSymbolsRequest struct {
	_       Serde    `serde:"Request,deny_unknown_fields"`
	Symbols []string `serde:"symbols"`
}

// prefsTouchQuickSymbols is msime_client_touch_quick_symbols: {symbols}, at most 64 KiB, normalized as normalize_touch_quick_symbols does; any request it cannot read is invalid_touch_symbols.
func prefsTouchQuickSymbols(_ *prefsContext, args []any) (any, string) {
	bytes := args[0].([]byte)
	if len(bytes) > prefsRequestLimit {
		return nil, prefsTouchSymbols
	}
	var request prefsTouchSymbolsRequest
	if Parse(bytes, &request) != nil {
		return nil, prefsTouchSymbols
	}
	return prefsValue(prefs.NormalizeTouchQuickSymbols(request.Symbols))
}

// prefsChordsRequest is the Request of msime_client_toggle_hotkey_chords (ffi/host.rs:1014-1019): keybindings is a serde_json::Value, Null when missing.
type prefsChordsRequest struct {
	_           Serde           `serde:"Request,deny_unknown_fields"`
	Keybindings json.RawMessage `serde:"keybindings,default"`
}

// prefsChord is toggle_hotkey_chord (ffi/host.rs:1085-1095): null for no chord, else the canonical key name and the four modifiers, keys in the order json! sorts them.
func prefsChord(chord keychord.Chord, ok bool) any {
	if !ok {
		return nil
	}
	return map[string]any{
		"key":   chord.Key.String(),
		"ctrl":  chord.Modifiers.Ctrl,
		"alt":   chord.Modifiers.Alt,
		"shift": chord.Modifiers.Shift,
		"meta":  chord.Modifiers.Meta,
	}
}

// prefsToggleHotkeyChords is msime_client_toggle_hotkey_chords: the chords of the four toggle hotkeys of {keybindings} (the factory keybindings when it is null or missing). The voice input chord is the stored spelling parsed as it is (KeyChord::from_str), the other three through their accessors.
func prefsToggleHotkeyChords(_ *prefsContext, args []any) (any, string) {
	bytes := args[0].([]byte)
	if len(bytes) > prefsRequestLimit {
		return nil, prefsHotkeyBuffer
	}
	var request prefsChordsRequest
	if Parse(bytes, &request) != nil {
		return nil, prefsHotkeyRequest
	}
	keys := prefs.DefaultKeybindingPreferences()
	if len(request.Keybindings) > 0 && string(request.Keybindings) != "null" {
		// serde_json::from_value reads the Value tree, in which a repeated key already kept its last value.
		tree, err := CanonicalJSON(request.Keybindings)
		if err != nil || sjson.Unmarshal(tree, &keys) != nil {
			return nil, prefsKeybindings
		}
	}
	voice, err := keychord.Parse(keys.ToggleVoiceInput)
	return prefsValue(map[string]any{
		"english_candidates": prefsChord(keys.EnglishCandidatesChord()),
		"full_width":         prefsChord(keys.FullWidthChord()),
		"punctuation":        prefsChord(keys.PunctuationChord()),
		"voice_input":        prefsChord(voice, err == nil),
	})
}

// prefsCheckRequest is the Request of msime_client_check_toggle_hotkey (ffi/host.rs:1052-1060); field and keybindings are kept raw and read with the prefs types.
type prefsCheckRequest struct {
	_           Serde           `serde:"Request,deny_unknown_fields"`
	Field       json.RawMessage `serde:"field"`
	Chord       string          `serde:"chord"`
	Keybindings json.RawMessage `serde:"keybindings,default"`
	VoiceCtrlF9 bool            `serde:"voice_ctrl_f9"`
}

// prefsCheckToggleHotkey is msime_client_check_toggle_hotkey: KeybindingPreferences::check_toggle_hotkey of {field, chord, keybindings?, voice_ctrl_f9}, answered as {ok: true, chord}, {ok: false, kind: invalid} or {ok: false, kind: conflict, owner}.
func prefsCheckToggleHotkey(_ *prefsContext, args []any) (any, string) {
	bytes := args[0].([]byte)
	if len(bytes) > prefsRequestLimit {
		return nil, prefsHotkeyBuffer
	}
	var request prefsCheckRequest
	if Parse(bytes, &request) != nil {
		return nil, prefsHotkeyRequest
	}
	var slot prefs.ToggleHotkeySlot
	if sjson.Unmarshal(request.Field, &slot) != nil {
		return nil, prefsHotkeyRequest
	}
	keys := prefs.DefaultKeybindingPreferences()
	if len(request.Keybindings) > 0 && sjson.Unmarshal(request.Keybindings, &keys) != nil {
		return nil, prefsHotkeyRequest
	}
	chord, rejection := keys.CheckToggleHotkey(slot, request.Chord, request.VoiceCtrlF9)
	switch {
	case rejection == nil:
		return prefsValue(map[string]any{"ok": true, "chord": chord})
	case rejection.Invalid != nil:
		return prefsValue(map[string]any{"ok": false, "kind": "invalid"})
	}
	return prefsValue(map[string]any{"ok": false, "kind": "conflict", "owner": rejection.Owner.ID()})
}

// prefsContext 的读取缓存只属于这次注册；其它 core 即使读取同一目录，也必须调用自己的网络安装器。
type prefsContext struct {
	d         *Deps
	mu        sync.Mutex
	directory string
	loaded    *prefs.LoadedPreferences
}

func newPrefsContext(d *Deps) *prefsContext { return &prefsContext{d: d} }

// prefsLoadPreferences is msime_client_load_preferences: PreferencesStore::load_reusing with the process's last read of the same directory, which is taken out while the file is read (another read at the same time reads in full) and put back after a successful one.
func prefsLoadPreferences(state *prefsContext, args []any) (any, string) {
	directory, failure := prefsDirectory(args[0].(string))
	if failure != "" {
		return nil, failure
	}
	state.mu.Lock()
	previous := state.loaded
	if state.directory != directory {
		previous = nil
	}
	state.directory, state.loaded = "", nil
	state.mu.Unlock()
	loaded, err := state.d.preferencesStore(directory).LoadReusing(previous)
	if err != nil {
		return nil, prefsErrorText(err)
	}
	// Rust reports the unknown key paths as the diagnostic line "unknown preference keys"; the Go core has no diagnostic sink yet, so they are only taken, once per document as in Rust.
	loaded.TakeUnknownKeyPaths()
	value, failure := prefsValue(loaded.Snapshot)
	if failure != "" {
		return nil, failure
	}
	state.mu.Lock()
	state.directory, state.loaded = directory, loaded
	state.mu.Unlock()
	return value, ""
}

// prefsTryLoadPreferences is msime_client_try_load_preferences: PreferencesStore::try_load, null while another holds the lock.
func prefsTryLoadPreferences(state *prefsContext, args []any) (any, string) {
	directory, failure := prefsDirectory(args[0].(string))
	if failure != "" {
		return nil, failure
	}
	snapshot, ok, err := state.d.preferencesStore(directory).TryLoad()
	if err != nil {
		return nil, prefsErrorText(err)
	}
	if !ok {
		return json.RawMessage("null"), ""
	}
	return prefsValue(snapshot)
}

// prefsRecoveryAnswer is the json! recover_preferences_in writes (ffi/host.rs:3170-3189).
type prefsRecoveryAnswer struct {
	BackupName string                    `json:"backup_name"`
	BackupPath string                    `json:"backup_path"`
	Recovered  bool                      `json:"recovered"`
	Salvaged   bool                      `json:"salvaged"`
	Snapshot   prefs.PreferencesSnapshot `json:"snapshot"`
}

// prefsRecover is recover_preferences_in (ffi/host.rs:3149-3191): PreferencesStore::recover_malformed for recover_preferences, PreferencesStore::recover for repair_preferences, answered as {recovered: false, snapshot} or {recovered: true, snapshot, backup_path, backup_name, salvaged}.
func prefsRecover(state *prefsContext, args []any, unreadable bool) (any, string) {
	directory, failure := prefsDirectory(args[0].(string))
	if failure != "" {
		return nil, failure
	}
	store := state.d.preferencesStore(directory)
	var outcome prefs.RecoveryOutcome
	var err error
	if unreadable {
		outcome, err = store.Recover()
	} else {
		outcome, err = store.RecoverMalformed()
	}
	if err != nil {
		return nil, prefsErrorText(err)
	}
	if !outcome.Recovered {
		return prefsValue(map[string]any{"recovered": false, "snapshot": outcome.Snapshot})
	}
	return prefsValue(prefsRecoveryAnswer{
		BackupName: filepath.Base(outcome.BackupPath),
		BackupPath: outcome.BackupPath,
		Recovered:  true,
		Salvaged:   outcome.Salvaged,
		Snapshot:   outcome.Snapshot,
	})
}

// prefsRestoreDefaults is msime_client_restore_default_preferences: PreferencesStore::restore_defaults by compare-and-swap, then the default clipboard history cleared when the restored preferences leave it off.
func prefsRestoreDefaults(state *prefsContext, args []any) (any, string) {
	directory, failure := prefsDirectory(args[0].(string))
	if failure != "" {
		return nil, failure
	}
	store := state.d.preferencesStore(directory)
	restored, err := store.RestoreDefaults(args[1].(uint64))
	if err != nil {
		return nil, prefsErrorText(err)
	}
	if !restored.Preferences.ClipboardHistory {
		if err := store.ClearDisabledClipboardHistory(); err != nil {
			return nil, prefsErrorText(err)
		}
	}
	return prefsValue(restored)
}

// prefsSubmitted is the Submitted snapshot of msime_client_save_preferences (ffi/host.rs:3225-3233): strict, the preferences kept as the tree Preferences::from_submission reads.
type prefsSubmitted struct {
	_             Serde           `serde:"Submitted,deny_unknown_fields"`
	FormatVersion uint32          `serde:"format_version"`
	Revision      uint64          `serde:"revision"`
	Preferences   json.RawMessage `serde:"preferences"`
}

// prefsSavePreferences is msime_client_save_preferences: the snapshot (at most PREFERENCES_DOCUMENT_LIMIT bytes) read strictly, format 1 only, its preferences through Preferences::from_submission (a JSON failure is invalid preferences snapshot), saved by compare-and-swap, then the default clipboard history cleared when the saved preferences leave it off.
func prefsSavePreferences(state *prefsContext, args []any) (any, string) {
	text, snapshot := args[0].(string), args[2].([]byte)
	if len(text) > prefsDirectoryLimit || len(snapshot) > prefsSnapshotLimit {
		return nil, prefsSaveBuffer
	}
	directory, failure := prefsDirectory(text)
	if failure != "" {
		return nil, failure
	}
	var submitted prefsSubmitted
	if Parse(snapshot, &submitted) != nil {
		return nil, prefsSnapshotInvalid
	}
	if submitted.FormatVersion != 1 {
		return nil, prefsFormatUnsupported
	}
	var tree any
	if err := sjson.Unmarshal(submitted.Preferences, &tree); err != nil {
		return nil, prefsSnapshotInvalid
	}
	preferences, err := prefs.PreferencesFromSubmission(tree)
	if err != nil {
		if prefs.PreferencesErrorKindOf(err) == prefs.PreferencesJSON {
			return nil, prefsSnapshotInvalid
		}
		return nil, prefsErrorText(err)
	}
	store := state.d.preferencesStore(directory)
	saved, err := store.Save(args[1].(uint64), preferences)
	if err != nil {
		return nil, prefsErrorText(err)
	}
	if !saved.Preferences.ClipboardHistory {
		if err := store.ClearDisabledClipboardHistory(); err != nil {
			return nil, prefsErrorText(err)
		}
	}
	return prefsValue(saved)
}

// prefsExportSettings is msime_client_export_settings: the directory's current preferences as the text of a settings file (settings_document::export_document).
func prefsExportSettings(state *prefsContext, args []any) (any, string) {
	directory, failure := prefsDirectory(args[0].(string))
	if failure != "" {
		return nil, failure
	}
	snapshot, err := state.d.preferencesStore(directory).Load()
	if err != nil {
		return nil, prefsErrorText(err)
	}
	document, err := settingsdoc.ExportDocument(snapshot.Preferences)
	if err != nil {
		return nil, err.Error()
	}
	return document, ""
}

// prefsImportSettings is msime_client_import_settings: a document above settings_document::MAX_DOCUMENT_BYTES is settings_document_invalid; otherwise the current preferences are read, the document turned into preferences for the store's edition (a failure answers its SettingsDocumentError code), and saved by compare-and-swap, a conflict answering settings_conflict. The clipboard history switch does not come from the file, so nothing is cleared.
func prefsImportSettings(state *prefsContext, args []any) (any, string) {
	text, document := args[0].(string), args[2].(string)
	if len(text) > prefsDirectoryLimit {
		return nil, prefsDirectoryBuffer
	}
	if len(document) > settingsdoc.MaxDocumentBytes {
		return nil, settingsdoc.NotSettingsDocument.Code()
	}
	directory, failure := prefsDirectory(text)
	if failure != "" {
		return nil, failure
	}
	store := state.d.preferencesStore(directory)
	current, err := store.Load()
	if err != nil {
		return nil, prefsErrorText(err)
	}
	imported, err := settingsdoc.ImportDocument([]byte(document), current.Preferences, store.Edition())
	if err != nil {
		var code settingsdoc.Error
		if errors.As(err, &code) {
			return nil, code.Code()
		}
		return nil, err.Error()
	}
	saved, err := store.Save(args[1].(uint64), imported)
	if err != nil {
		if prefs.PreferencesErrorKindOf(err) == prefs.PreferencesConflict {
			return nil, prefsSettingsConflict
		}
		return nil, prefsErrorText(err)
	}
	return prefsValue(saved)
}
