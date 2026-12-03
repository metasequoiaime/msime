package svc

import (
	"bytes"

	"msime/core/account"
	"msime/core/base/pathtrust"
	"msime/core/base/sjson"
	"msime/core/ioskeyboard"
	"msime/core/prefs"
	"msime/core/wire"
)

const accountIOSSettingsRequestLimit = 4 * 1024 * 1024

func init() { addArea("account_ios_settings", accountIOSSettingsRegister) }

type accountIOSSettingsExportRequest struct {
	_                    sjson.DenyUnknownFields
	PreferencesDirectory string                    `json:"preferences_directory"`
	IOSNative            ioskeyboard.Preferences   `json:"ios_native"`
	Schema               *account.PreferenceSchema `json:"schema"`
	Cloud                *account.Preferences      `json:"cloud"`
}

type accountIOSSettingsApplyRequest struct {
	_                    sjson.DenyUnknownFields
	PreferencesDirectory string                   `json:"preferences_directory"`
	Cloud                *account.Preferences     `json:"cloud"`
	Step                 string                   `json:"step"`
	IOSNative            *ioskeyboard.Preferences `json:"ios_native"`
	SavedNative          *ioskeyboard.Preferences `json:"saved_native"`
}

func accountIOSSettingsRegister(c *wire.Core, d *Deps) {
	Handle(c, Spec{Name: "account_ios_settings_export", Shape: wire.ShapeBuf, Args: []wire.Arg{{Name: "request", Enc: wire.EncJSON}}}, func(r *Request) []byte { return accountIOSSettingsExport(r, d) })
	Handle(c, Spec{Name: "account_ios_settings_apply", Shape: wire.ShapeBuf, Args: []wire.Arg{{Name: "request", Enc: wire.EncJSON}}}, func(r *Request) []byte { return accountIOSSettingsApply(r, d) })
}

func accountIOSSettingsDirectoryValid(directory string) bool {
	return len(directory) <= 16*1024 && pathtrust.IsAbs(directory)
}

func accountIOSSettingsExport(r *Request, d ...*Deps) []byte {
	if len(r.Params) == 0 || len(r.Params) > accountIOSSettingsRequestLimit {
		return Err(account.Invalid.Code(), nil)
	}
	if len(d) > 0 && d[0] != nil && d[0].AccountIOSSettingsEngine != nil {
		answer, err := d[0].AccountIOSSettingsEngine.AccountIOSSettingsExport(r.Params)
		if err != nil {
			return Err(account.Unavailable.Code(), nil)
		}
		return answer
	}
	var request accountIOSSettingsExportRequest
	if sjson.Unmarshal(r.Params, &request) != nil || request.Schema == nil {
		return Err(account.Invalid.Code(), nil)
	}
	if !accountIOSSettingsDirectoryValid(request.PreferencesDirectory) {
		return Err(account.Invalid.Code(), nil)
	}
	store := prefs.NewPreferencesStore(request.PreferencesDirectory)
	local, err := store.Load()
	if err != nil {
		return Err(account.Storage.Code(), nil)
	}
	settings, err := account.LocalIOSAccountPreferences(request.IOSNative, local.Preferences, local.Preferences.CustomTheme.Keyboard)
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

func accountIOSSettingsApply(r *Request, d ...*Deps) []byte {
	if len(r.Params) == 0 || len(r.Params) > accountIOSSettingsRequestLimit {
		return Err(account.Invalid.Code(), nil)
	}
	if len(d) > 0 && d[0] != nil && d[0].AccountIOSSettingsEngine != nil {
		answer, err := d[0].AccountIOSSettingsEngine.AccountIOSSettingsApply(r.Params)
		if err != nil {
			return Err(account.Unavailable.Code(), nil)
		}
		return answer
	}
	var request accountIOSSettingsApplyRequest
	if sjson.Unmarshal(r.Params, &request) != nil || request.Cloud == nil {
		return Err(account.Invalid.Code(), nil)
	}
	if !accountIOSSettingsDirectoryValid(request.PreferencesDirectory) {
		return Err(account.Invalid.Code(), nil)
	}
	store := prefs.NewPreferencesStore(request.PreferencesDirectory)
	cloud := *request.Cloud
	account.FilterDownloadedSettings(store.Edition(), cloud.Settings)
	plan, err := account.IOSPreferencePlanFromCloud(cloud)
	if err != nil {
		return Err(err.(account.Error).Code(), nil)
	}
	switch request.Step {
	case "plan":
		if request.IOSNative == nil {
			return Err(account.Invalid.Code(), nil)
		}
		requested, err := plan.RequestedNative(*request.IOSNative)
		if err != nil {
			return Err(err.(account.Error).Code(), nil)
		}
		return OK(map[string]any{"ios_native": requested})
	case "commit":
		if request.SavedNative == nil {
			return Err(account.Invalid.Code(), nil)
		}
		local, err := store.Load()
		if err != nil {
			return Err(account.Storage.Code(), nil)
		}
		next := local.Preferences
		if err := plan.ApplyShared(*request.SavedNative, &next); err != nil {
			return Err(err.(account.Error).Code(), nil)
		}
		before, err := sjson.Marshal(local.Preferences)
		if err != nil {
			return Err("storage", nil)
		}
		after, err := sjson.Marshal(next)
		if err != nil {
			return Err("storage", nil)
		}
		if bytes.Equal(before, after) {
			return OK(map[string]any{"preferences": local})
		}
		saved, err := store.Save(local.Revision, next)
		if err != nil {
			if prefs.PreferencesErrorKindOf(err) == prefs.PreferencesConflict {
				return Err("conflict", nil)
			}
			return Err("storage", nil)
		}
		return OK(map[string]any{"preferences": saved})
	default:
		return Err(account.Invalid.Code(), nil)
	}
}
