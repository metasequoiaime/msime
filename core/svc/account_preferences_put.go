package svc

import (
	"msime/core/account"
	"msime/core/base/serde"
	"msime/core/base/text"
	"msime/core/prefs"
)

func accountPreferencesPutCall(r *Request, d *Deps, request accountRequest) []byte {
	var action struct {
		_         serde.Serde                             `serde:"PreferencesPut,deny_unknown_fields"`
		Operation string                                  `serde:"operation"`
		Document  map[string]prefs.AccountPreferenceValue `serde:"document"`
		Revision  int64                                   `serde:"revision"`
		UserID    *string                                 `serde:"user_id,default"`
	}
	if serde.Parse(request.Action, &action) != nil ||
		action.UserID != nil && (*action.UserID == "" || !text.IsBoundedText(*action.UserID, 128)) {
		return Err(account.Invalid.Code(), nil)
	}
	value := account.Preferences{Revision: action.Revision, Settings: action.Document}
	if err := account.ValidatePreferences(value); err != nil {
		return accountDetailedError(err)
	}
	directory := *request.Directory
	if request.LegacyDirectory != nil {
		account.AdoptLegacyAccountSession(*request.LegacyDirectory, directory)
	}
	api, err := newAccountClient(d.Network, request.ClientAgent)
	if err != nil {
		return accountDetailedError(err)
	}
	defer api.Close()
	session := account.NewSession(api, account.NewFileSessionStorage(directory, account.NativeLayout))
	saved, err := session.PutPreferencesChecked(r.Ctx, value, action.UserID)
	if err != nil {
		return accountDetailedError(err)
	}
	return OK(saved)
}
