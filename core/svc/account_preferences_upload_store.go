package svc

import (
	"msime/core/account"
	"msime/core/base/sjson"
	"msime/core/prefs"
)

func accountPreferencesUploadStoreCall(r *Request, d *Deps, raw []byte, store uint64) []byte {
	var action accountPreferencesUploadAction
	if sjson.Unmarshal(raw, &action) != nil || action.Operation != "preferences_upload" || !accountPreferencesDirectoryValid(action.PreferencesDirectory) {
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
	preferences, err := signedIn.UploadDesktopSettings(r.Ctx, preferencesStore, preferencesStore.Edition())
	if err != nil {
		return Err(accountPreferencesErrorCode(err), nil)
	}
	return OK(preferences)
}
