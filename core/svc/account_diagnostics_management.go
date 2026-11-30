package svc

import (
	"msime/core/account"
	"msime/core/base/serde"
	"msime/core/base/text"
)

type accountDiagnosticsManagementAction struct {
	_         serde.Serde `serde:"DiagnosticsManagement,deny_unknown_fields"`
	Operation string      `serde:"operation"`
	UserID    string      `serde:"user_id"`
}

func accountValidateDiagnosticsManagement(raw []byte) error {
	var action accountDiagnosticsManagementAction
	if serde.Parse(raw, &action) != nil ||
		(action.Operation != "diagnostics_state" && action.Operation != "diagnostics_regenerate_token" && action.Operation != "diagnostics_delete") ||
		action.UserID == "" || !text.IsBoundedText(action.UserID, 128) {
		return account.Invalid
	}
	return nil
}

func accountDiagnosticsManagementCall(r *Request, d *Deps, request accountRequest) []byte {
	if err := accountValidateDiagnosticsManagement(request.Action); err != nil {
		return Err(account.Invalid.Code(), nil)
	}
	var action accountDiagnosticsManagementAction
	_ = serde.Parse(request.Action, &action)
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
