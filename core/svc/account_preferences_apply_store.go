package svc

import (
	"msime/core/account"
	"msime/core/base/serde"
	"msime/core/prefs"
)

func accountPreferencesApplyStoreCall(r *Request, d *Deps, raw []byte, store uint64) []byte {
	var action struct {
		_                    serde.Serde         `serde:"PreferencesApply,deny_unknown_fields"`
		Operation            string              `serde:"operation"`
		PreferencesDirectory string              `serde:"preferences_directory"`
		UserID               string              `serde:"user_id"`
		Preferences          account.Preferences `serde:"preferences"`
	}
	if serde.Parse(raw, &action) != nil || !accountPreferencesDirectoryValid(action.PreferencesDirectory) {
		return Err(account.Invalid.Code(), nil)
	}
	if d.Network == nil {
		return Err(account.Unavailable.Code(), nil)
	}
	api, err := account.NewClient(d.Network)
	if err != nil {
		return Err(accountAccessTokenError(err), nil)
	}
	defer api.Close()
	signedIn, _, _, err := newHostSessionPairWithAPI(r.Ctx, d, store, api)
	if err != nil {
		return Err(accountAccessTokenError(err), nil)
	}
	preferencesStore := prefs.NewPreferencesStore(action.PreferencesDirectory)
	revision, next, err := signedIn.PrepareDesktopSettingsApply(r.Ctx, preferencesStore, preferencesStore.Edition(), action.UserID, action.Preferences)
	if err != nil {
		return Err(accountPreferencesErrorCode(err), nil)
	}
	saved, err := preferencesStore.Save(revision, next)
	if err != nil {
		return Err(accountPreferencesStoreError(err), nil)
	}
	if !saved.Preferences.ClipboardHistory {
		if err := preferencesStore.ClearDisabledClipboardHistory(); err != nil {
			return Err("storage", nil)
		}
	}
	return OK(saved)
}
