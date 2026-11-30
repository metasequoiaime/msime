package svc

import (
	"bytes"
	"slices"

	"msime/core/account"
	"msime/core/base/pathtrust"
	"msime/core/base/sjson"
	"msime/core/prefs"
	"msime/core/wire"
)

const accountSettingsRequestLimit = 4 * 1024 * 1024

func init() { addArea("account_settings", accountSettingsRegister) }

type accountSettingsExportRequest struct {
	_                    sjson.DenyUnknownFields
	PreferencesDirectory string                                  `json:"preferences_directory"`
	Feedback             *account.HostKeyboardFeedback           `json:"feedback"`
	CustomKeyboardSkins  *string                                 `json:"custom_keyboard_skins"`
	AndroidLocal         map[string]prefs.AccountPreferenceValue `json:"android_local"`
	Schema               *account.PreferenceSchema               `json:"schema"`
	Cloud                *account.Preferences                    `json:"cloud"`
}

type accountSettingsApplyRequest struct {
	_                    sjson.DenyUnknownFields
	PreferencesDirectory string                        `json:"preferences_directory"`
	Cloud                *account.Preferences          `json:"cloud"`
	Schema               *account.PreferenceSchema     `json:"schema"`
	Feedback             *account.HostKeyboardFeedback `json:"feedback"`
}

func accountSettingsRegister(c *wire.Core, _ *Deps) {
	Handle(c, Spec{Name: "account_settings_export", Shape: wire.ShapeBuf, Args: []wire.Arg{{Name: "request", Enc: wire.EncJSON}}}, accountSettingsExport)
	Handle(c, Spec{Name: "account_settings_apply", Shape: wire.ShapeBuf, Args: []wire.Arg{{Name: "request", Enc: wire.EncJSON}}}, accountSettingsApply)
}

func accountSettingsDirectoryValid(directory string) bool {
	return len(directory) <= 16384 && pathtrust.IsAbs(directory)
}

func accountSettingsExport(r *Request) []byte {
	if len(r.Params) == 0 || len(r.Params) > accountSettingsRequestLimit {
		return Err("invalid account settings buffer", nil)
	}
	var request accountSettingsExportRequest
	if sjson.Unmarshal(r.Params, &request) != nil {
		return Err("invalid account settings request", nil)
	}
	if !accountSettingsDirectoryValid(request.PreferencesDirectory) {
		return Err("directory must be absolute", nil)
	}
	store := prefs.NewPreferencesStore(request.PreferencesDirectory)
	snapshot, err := store.Load()
	if err != nil {
		return Err(err.Error(), nil)
	}
	settings, err := account.ExportAndroidSettings(snapshot.Preferences, request.Feedback)
	if err != nil {
		return Err(err.Error(), nil)
	}
	if request.CustomKeyboardSkins != nil {
		account.InsertCustomKeyboardSkins(settings, *request.CustomKeyboardSkins)
	}
	if request.AndroidLocal != nil {
		account.InsertAndroidLocalSettings(settings, request.AndroidLocal)
	}
	account.FilterUploadedSettings(store.Edition(), settings)
	if request.Schema != nil {
		for key := range settings {
			if _, ok := request.Schema.Fields[key]; !ok {
				delete(settings, key)
			}
		}
	}
	result := map[string]any{"settings": settings}
	if request.Schema != nil && request.Cloud != nil {
		merged, err := account.MergePreferences(*request.Cloud, settings, *request.Schema)
		if err != nil {
			return Err(err.Error(), nil)
		}
		result["merged"] = merged
	}
	return OK(result)
}

func accountSettingsApply(r *Request) []byte {
	if len(r.Params) == 0 || len(r.Params) > accountSettingsRequestLimit {
		return Err("invalid account settings buffer", nil)
	}
	var request accountSettingsApplyRequest
	if sjson.Unmarshal(r.Params, &request) != nil || request.Cloud == nil || request.Schema == nil {
		return Err("invalid account settings request", nil)
	}
	if !accountSettingsDirectoryValid(request.PreferencesDirectory) {
		return Err("directory must be absolute", nil)
	}
	store := prefs.NewPreferencesStore(request.PreferencesDirectory)
	cloud := *request.Cloud
	account.FilterDownloadedSettings(store.Edition(), cloud.Settings)
	local, err := store.Load()
	if err != nil {
		return Err(err.Error(), nil)
	}
	applied, err := account.ApplyAndroidSettings(local.Preferences, cloud, *request.Schema, request.Feedback)
	if err != nil {
		return Err(err.Error(), nil)
	}
	skins, skippedSkin, err := account.CustomKeyboardSkins(cloud, *request.Schema)
	if err != nil {
		return Err(err.Error(), nil)
	}
	if skippedSkin {
		applied.Skipped = append(applied.Skipped, account.AndroidCustomKeyboardSkinsKey)
	}
	androidLocal, localSkipped, err := account.AndroidLocalSettings(cloud, *request.Schema)
	if err != nil {
		return Err(err.Error(), nil)
	}
	applied.Skipped = append(applied.Skipped, localSkipped...)
	slices.Sort(applied.Skipped)
	saved := local
	before, err := sjson.Marshal(local.Preferences)
	if err != nil {
		return Err(err.Error(), nil)
	}
	after, err := sjson.Marshal(applied.Preferences)
	if err != nil {
		return Err(err.Error(), nil)
	}
	if !bytes.Equal(before, after) {
		saved, err = store.Save(local.Revision, applied.Preferences)
		if err != nil {
			return Err(err.Error(), nil)
		}
	}
	return OK(map[string]any{
		"preferences":           saved,
		"feedback":              applied.Feedback,
		"custom_keyboard_skins": skins,
		"android_local":         androidLocal,
		"skipped":               applied.Skipped,
	})
}
