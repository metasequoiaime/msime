package svc

import (
	"bytes"

	"msime/core/account"
	"msime/core/base/pathtrust"
	"msime/core/base/sjson"
	"msime/core/prefs"
	"msime/core/wire"
)

const accountHarmonySettingsRequestLimit = 4 * 1024 * 1024

func init() { addArea("account_harmony_settings", accountHarmonySettingsRegister) }

type accountHarmonySettingsExportRequest struct {
	_                    sjson.DenyUnknownFields
	PreferencesDirectory string                        `json:"preferences_directory"`
	Feedback             *account.HostKeyboardFeedback `json:"feedback"`
	Schema               *account.PreferenceSchema     `json:"schema"`
	Cloud                *account.Preferences          `json:"cloud"`
}

type accountHarmonySettingsApplyRequest struct {
	_                    sjson.DenyUnknownFields
	PreferencesDirectory string                        `json:"preferences_directory"`
	Cloud                *account.Preferences          `json:"cloud"`
	Schema               *account.PreferenceSchema     `json:"schema"`
	Feedback             *account.HostKeyboardFeedback `json:"feedback"`
}

func accountHarmonySettingsRegister(c *wire.Core, _ *Deps) {
	Handle(c, Spec{Name: "account_harmony_settings_export", Shape: wire.ShapeBuf, Args: []wire.Arg{{Name: "request", Enc: wire.EncJSON}}}, accountHarmonySettingsExport)
	Handle(c, Spec{Name: "account_harmony_settings_apply", Shape: wire.ShapeBuf, Args: []wire.Arg{{Name: "request", Enc: wire.EncJSON}}}, accountHarmonySettingsApply)
}

func accountHarmonySettingsDirectoryValid(directory string) bool {
	return len(directory) <= 16*1024 && pathtrust.IsAbs(directory)
}

func accountHarmonySettingsExport(r *Request) []byte {
	if len(r.Params) == 0 || len(r.Params) > accountHarmonySettingsRequestLimit {
		return Err(account.Invalid.Code(), nil)
	}
	var request accountHarmonySettingsExportRequest
	if sjson.Unmarshal(r.Params, &request) != nil || request.Schema == nil {
		return Err(account.Invalid.Code(), nil)
	}
	if !accountHarmonySettingsDirectoryValid(request.PreferencesDirectory) {
		return Err(account.Invalid.Code(), nil)
	}
	store := prefs.NewPreferencesStore(request.PreferencesDirectory)
	local, err := store.Load()
	if err != nil {
		return Err(account.Storage.Code(), nil)
	}
	settings, err := account.ExportHarmonySettings(local.Preferences, request.Feedback)
	if err != nil {
		return Err(err.(account.Error).Code(), nil)
	}
	account.FilterUploadedSettings(store.Edition(), settings)
	for key := range settings {
		if _, ok := request.Schema.Fields[key]; !ok {
			delete(settings, key)
		}
	}
	if len(settings) == 0 {
		return Err(account.Unavailable.Code(), nil)
	}
	result := map[string]any{"settings": settings}
	if request.Cloud != nil {
		merged, err := account.MergePreferences(*request.Cloud, settings, *request.Schema)
		if err != nil {
			return Err(err.(account.Error).Code(), nil)
		}
		result["merged"] = merged
	}
	return OK(result)
}

func accountHarmonySettingsApply(r *Request) []byte {
	if len(r.Params) == 0 || len(r.Params) > accountHarmonySettingsRequestLimit {
		return Err(account.Invalid.Code(), nil)
	}
	var request accountHarmonySettingsApplyRequest
	if sjson.Unmarshal(r.Params, &request) != nil || request.Cloud == nil || request.Schema == nil {
		return Err(account.Invalid.Code(), nil)
	}
	if !accountHarmonySettingsDirectoryValid(request.PreferencesDirectory) {
		return Err(account.Invalid.Code(), nil)
	}
	store := prefs.NewPreferencesStore(request.PreferencesDirectory)
	cloud := *request.Cloud
	account.FilterDownloadedSettings(store.Edition(), cloud.Settings)
	if account.NeedsHarmonyFeedback(cloud, *request.Schema) && request.Feedback == nil {
		return Err(account.Invalid.Code(), nil)
	}
	local, err := store.Load()
	if err != nil {
		return Err(account.Storage.Code(), nil)
	}
	applied, err := account.ApplyHarmonySettings(local.Preferences, cloud, *request.Schema, request.Feedback)
	if err != nil {
		return Err(err.(account.Error).Code(), nil)
	}
	before, err := sjson.Marshal(local.Preferences)
	if err != nil {
		return Err("storage", nil)
	}
	after, err := sjson.Marshal(applied.Preferences)
	if err != nil {
		return Err("storage", nil)
	}
	snapshot := local
	if !bytes.Equal(before, after) {
		snapshot, err = store.Save(local.Revision, applied.Preferences)
		if err != nil {
			if prefs.PreferencesErrorKindOf(err) == prefs.PreferencesConflict {
				return Err("conflict", nil)
			}
			return Err("storage", nil)
		}
	}
	return OK(map[string]any{"preferences": snapshot, "feedback": applied.Feedback, "skipped": applied.Skipped})
}
