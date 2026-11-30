//go:build linux && !android

package svc

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"slices"
	"sync"

	"msime/core/base/pathtrust"
	"msime/core/base/sjson"
	"msime/core/platform/linux"
	"msime/core/prefs"
	"msime/core/prefs/runtimeopts"
	"msime/core/router"
	"msime/core/skin/catalog"
	"msime/core/wire"
)

// Linux 发布只串行化运行时文档，不扩大偏好锁的范围；与 Rust 的 PUBLISHING 相同。
var linuxRuntimePublishing sync.Mutex

type linuxRuntimeTarget struct {
	options, preferences, skins string
}

type linuxRuntimeHost struct {
	d       *Deps
	catalog runtimeopts.CatalogSource
}

func init() {
	addArea("linux_runtime", linuxRuntimeRegister)
	addPostHooks("linux_runtime", linuxRuntimePostHooks)
}

func linuxRuntimeNewHost(d *Deps) *linuxRuntimeHost {
	return &linuxRuntimeHost{d: d}
}

func (h *linuxRuntimeHost) scan(ctx context.Context, root string) (*catalog.SkinCatalog, error) {
	if h.catalog != nil {
		return h.catalog.SkinCatalog(ctx, root)
	}
	return runtimeopts.ScanCatalog(ctx, root)
}

func linuxRuntimeRegister(c *wire.Core, d *Deps) {
	h := linuxRuntimeNewHost(d)
	Handle(c, Spec{Name: "settings.save_preferences", Flags: FlagWritesPreferences, Shape: wire.ShapeMulti, Args: prefsSaveRow.spec.Args}, h.save)
}

func linuxRuntimeTargetFor(p HostParams, paths HostPaths, getenv func(string) string) *linuxRuntimeTarget {
	options := getenv("MSIME_IBUS_OPTIONS")
	if !pathtrust.IsAbs(options) {
		options = p.HostOptionsPath
	}
	if options == "" && getenv("MSIME_CLIENT_STATE_DIR") == "" {
		candidates := []string{pathtrust.Join(paths.StateDirectory, "runtime-options.json")}
		ed := linux.HostPathsEdition(p.Edition)
		if locator, ok := linux.HostPathsUserLocator(ed, getenv); ok {
			candidates = append(candidates, locator)
		}
		for _, candidate := range candidates {
			if st, err := os.Stat(candidate); err == nil && st.Mode().IsRegular() {
				options = candidate
				break
			}
		}
	}
	if options == "" {
		return nil
	}
	return &linuxRuntimeTarget{options: options, preferences: paths.PreferencesDirectory, skins: pathtrust.Join(paths.StateDirectory, "skins")}
}

func (h *linuxRuntimeHost) target() *linuxRuntimeTarget {
	p, ok := h.d.HostParams()
	if !ok {
		return nil
	}
	paths, err := linux.HostPathsResolve(linux.HostPathsRequest{Edition: p.Edition, HostOptionsPath: p.HostOptionsPath, Getenv: h.d.Getenv, ParseJSON: ParseValue})
	if err != nil {
		return nil
	}
	return linuxRuntimeTargetFor(p, HostPaths{PreferencesDirectory: paths.PreferencesDirectory, StateDirectory: paths.StateDirectory}, h.d.Getenv)
}

func (h *linuxRuntimeHost) targetOf(directory string) *linuxRuntimeTarget {
	t := h.target()
	if t == nil || !slices.Equal(pathtrust.Components(t.preferences), pathtrust.Components(directory)) {
		return nil
	}
	return t
}

func (h *linuxRuntimeHost) publish(ctx context.Context, target *linuxRuntimeTarget, preferences prefs.Preferences) error {
	linuxRuntimePublishing.Lock()
	defer linuxRuntimePublishing.Unlock()
	skins, err := h.scan(ctx, target.skins)
	if err != nil {
		return err
	}
	_, err = runtimeopts.Sync(target.options, &runtimeopts.Catalog{Root: target.skins, Skins: skins}, preferences)
	return err
}

type linuxRuntimeSaveParams struct {
	_                Serde           `serde:"SaveParams,deny_unknown_fields"`
	Directory        string          `serde:"directory"`
	ExpectedRevision U53             `serde:"expected_revision"`
	Snapshot         json.RawMessage `serde:"snapshot"`
}

func (h *linuxRuntimeHost) save(r *Request) []byte {
	state := newPrefsContext(h.d)
	var params linuxRuntimeSaveParams
	if Parse(r.Params, &params) != nil || len(params.Directory) > prefsDirectoryLimit || !pathtrust.IsAbs(params.Directory) {
		return prefsInvoke(state, prefsSaveRow, prefsSaveRow.spec.Name, r.Params)
	}
	target := h.targetOf(params.Directory)
	if target == nil {
		return prefsInvoke(state, prefsSaveRow, prefsSaveRow.spec.Name, r.Params)
	}
	return h.saveTo(r.Ctx, target, uint64(params.ExpectedRevision), params.Snapshot)
}

func (h *linuxRuntimeHost) saveTo(ctx context.Context, target *linuxRuntimeTarget, revision uint64, raw []byte) []byte {
	canonical, err := CanonicalJSON(raw)
	if err != nil {
		return Err(prefsSnapshotInvalid, nil)
	}
	if len(canonical) > prefsSnapshotLimit {
		return Err(prefsSaveBuffer, nil)
	}
	var submitted prefsSubmitted
	if Parse(canonical, &submitted) != nil {
		return Err(prefsSnapshotInvalid, nil)
	}
	if submitted.FormatVersion != 1 {
		return Err(prefsFormatUnsupported, nil)
	}
	var value any
	if sjson.Unmarshal(submitted.Preferences, &value) != nil {
		return Err(prefsSnapshotInvalid, nil)
	}
	preferences, err := prefs.PreferencesFromSubmission(value)
	if err != nil {
		if prefs.PreferencesErrorKindOf(err) == prefs.PreferencesJSON {
			return Err(prefsSnapshotInvalid, nil)
		}
		return Err(prefsErrorText(err), nil)
	}
	saved, err := runtimeopts.SaveSynced(h.d.preferencesStore(target.preferences), revision, preferences, func(p prefs.Preferences) error { return h.publish(ctx, target, p) })
	if err != nil {
		var synced *runtimeopts.SyncedSaveError
		if errors.As(err, &synced) && synced.RuntimeOptions {
			return Err(runtimeopts.ErrorCode(synced.Err), nil)
		}
		return Err(prefsErrorText(err), nil)
	}
	v, failure := prefsValue(saved)
	if failure != "" {
		return Err(failure, nil)
	}
	return OK(v)
}

func linuxRuntimeWrittenDirectory(method string, params any) string {
	var directory any
	object, _ := params.(map[string]any)
	switch method {
	case "account":
		action, _ := object["action"].(map[string]any)
		if action["operation"] != "preferences_apply" {
			return ""
		}
		directory = action["preferences_directory"]
	case "recover_preferences", "repair_preferences":
		directory = params
	default:
		directory = object["directory"]
	}
	text, ok := directory.(string)
	if !ok || len(text) > prefsDirectoryLimit || !pathtrust.IsAbs(text) {
		return ""
	}
	return text
}

func linuxRuntimeChangesSkins(method string, params any) bool {
	object, _ := params.(map[string]any)
	switch method {
	case "candidate_skin_editor":
		return object["operation"] == "create"
	case "community":
		action, _ := object["action"].(map[string]any)
		operation, _ := action["operation"].(string)
		return slices.Contains([]string{"candidate_skin_install", "candidate_skin_add_preview", "candidate_skin_add_license", "candidate_skin_sync"}, operation)
	}
	return true
}

func linuxRuntimeOK(envelope []byte) (json.RawMessage, bool) {
	parsed, err := wire.ParseEnvelope(envelope)
	return parsed.Value, err == nil && parsed.OK
}

func (h *linuxRuntimeHost) publishSnapshot(ctx context.Context, target *linuxRuntimeTarget, raw json.RawMessage, envelope []byte) []byte {
	var snapshot map[string]json.RawMessage
	if sjson.Unmarshal(raw, &snapshot) != nil {
		return envelope
	}
	var preferences prefs.Preferences
	if sjson.Unmarshal(snapshot["preferences"], &preferences) != nil {
		return envelope
	}
	if err := h.publish(ctx, target, preferences); err != nil {
		return Err(runtimeopts.ErrorCode(err), nil)
	}
	return envelope
}

func (h *linuxRuntimeHost) afterWritten(ctx context.Context, method string, params, envelope []byte) []byte {
	value, ok := linuxRuntimeOK(envelope)
	if !ok {
		return envelope
	}
	arguments, err := ParseValue(params)
	if err != nil {
		return envelope
	}
	directory := linuxRuntimeWrittenDirectory(method, arguments)
	if directory == "" {
		return envelope
	}
	target := h.targetOf(directory)
	if target == nil {
		return envelope
	}
	return h.publishSnapshot(ctx, target, value, envelope)
}

func (h *linuxRuntimeHost) afterRecovered(ctx context.Context, method string, params, envelope []byte) []byte {
	value, ok := linuxRuntimeOK(envelope)
	if !ok {
		return envelope
	}
	arguments, err := ParseValue(params)
	if err != nil {
		return envelope
	}
	directory := linuxRuntimeWrittenDirectory(method, arguments)
	if directory == "" {
		return envelope
	}
	target := h.targetOf(directory)
	if target == nil {
		return envelope
	}
	var result struct {
		Snapshot json.RawMessage `json:"snapshot"`
	}
	if sjson.Unmarshal(value, &result) != nil {
		return envelope
	}
	published := h.publishSnapshot(ctx, target, result.Snapshot, envelope)
	var snapshot struct {
		Preferences struct {
			ClipboardHistory *bool `json:"clipboard_history"`
		} `json:"preferences"`
	}
	if sjson.Unmarshal(result.Snapshot, &snapshot) == nil && snapshot.Preferences.ClipboardHistory != nil && !*snapshot.Preferences.ClipboardHistory {
		if err := h.d.preferencesStore(target.preferences).ClearDisabledClipboardHistory(); err != nil {
			return Err(prefsErrorText(err), nil)
		}
	}
	return published
}

func (h *linuxRuntimeHost) afterSkins(ctx context.Context, method string, params, envelope []byte) []byte {
	if _, ok := linuxRuntimeOK(envelope); !ok {
		return envelope
	}
	arguments, _ := ParseValue(params)
	if !linuxRuntimeChangesSkins(method, arguments) {
		return envelope
	}
	if target := h.target(); target != nil {
		linuxRuntimePublishing.Lock()
		defer linuxRuntimePublishing.Unlock()
		if skins, err := h.scan(ctx, target.skins); err == nil {
			_, _ = runtimeopts.PublishSkinCatalog(target.options, target.skins, skins)
		}
	}
	return envelope
}

func linuxRuntimePostHooks(d *Deps) []router.Hook {
	h := linuxRuntimeNewHost(d)
	var hooks []router.Hook
	for _, method := range []string{"save_preferences", "restore_default_preferences", "import_settings", "account"} {
		hooks = append(hooks, router.Hook{Method: method, Scope: router.GoRouted, Fn: h.afterWritten})
	}
	for _, method := range []string{"recover_preferences", "repair_preferences"} {
		hooks = append(hooks, router.Hook{Method: method, Scope: router.GoRouted, Fn: h.afterRecovered})
	}
	for _, method := range []string{"skin_import", "skin_delete", "community_skin_install", "candidate_skin_editor", "community", "skin.catalog"} {
		hooks = append(hooks, router.Hook{Method: method, Scope: router.GoRouted, Fn: h.afterSkins})
	}
	return hooks
}
