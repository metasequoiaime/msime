package svc

import (
	"msime/core/account"
	"msime/core/base/serde"
	"msime/core/prefs"
)

func accountPreferencesApplyCall(r *Request, d *Deps, request accountRequest) []byte {
	var action struct {
		_                    serde.Serde         `serde:"PreferencesApply,deny_unknown_fields"`
		Operation            string              `serde:"operation"`
		PreferencesDirectory string              `serde:"preferences_directory"`
		UserID               string              `serde:"user_id"`
		Preferences          account.Preferences `serde:"preferences"`
	}
	if serde.Parse(request.Action, &action) != nil || !accountPreferencesDirectoryValid(action.PreferencesDirectory) {
		return Err(account.Invalid.Code(), nil)
	}

	directory := *request.Directory
	if request.LegacyDirectory != nil {
		account.AdoptLegacyAccountSession(*request.LegacyDirectory, directory)
	}
	api, err := newAccountClient(d.Network, request.ClientAgent)
	if err != nil {
		return Err(accountAccessTokenError(err), nil)
	}
	defer api.Close()
	session := account.NewSession(api, account.NewFileSessionStorage(directory, account.NativeLayout))

	store := prefs.NewPreferencesStore(action.PreferencesDirectory)
	revision, next, err := session.PrepareDesktopSettingsApply(r.Ctx, store, store.Edition(), action.UserID, action.Preferences)
	if err != nil {
		return Err(accountPreferencesErrorCode(err), nil)
	}
	saved, err := store.Save(revision, next)
	if err != nil {
		return Err(accountPreferencesStoreError(err), nil)
	}
	if !saved.Preferences.ClipboardHistory {
		if err := store.ClearDisabledClipboardHistory(); err != nil {
			return Err("storage", nil)
		}
	}
	return OK(saved)
}
