package svc

import (
	"msime/core/account"
	"msime/core/base/serde"
	"msime/core/base/text"
)

func accountDiagnosticsManagementCall(r *Request, d *Deps, request accountRequest) []byte {
	var action struct {
		_         serde.Serde `serde:"DiagnosticsManagement,deny_unknown_fields"`
		Operation string      `serde:"operation"`
		UserID    string      `serde:"user_id"`
	}
	if serde.Parse(request.Action, &action) != nil || action.UserID == "" || !text.IsBoundedText(action.UserID, 128) {
		return Err(account.Invalid.Code(), nil)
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
	signedIn := account.NewSession(api, account.NewFileSessionStorage(directory, account.NativeLayout))
	anonymous := account.NewSession(api, account.NewAnonymousSessionStorage(directory))
	result, _, err := account.WithSharedAccessToken(r.Ctx, signedIn, anonymous, &action.UserID, func(api *account.BackendClient, token string) (any, error) {
		switch action.Operation {
		case "diagnostics_state":
			return api.DiagnosticsState(r.Ctx, token)
		case "diagnostics_regenerate_token":
			replacement, err := api.DiagnosticsRegenerateToken(r.Ctx, token)
			return map[string]string{"token": replacement}, err
		case "diagnostics_delete":
			return nil, api.DiagnosticsDelete(r.Ctx, token)
		default:
			return nil, account.Invalid
		}
	})
	if err != nil {
		return accountDetailedError(err)
	}
	return OK(result)
}
