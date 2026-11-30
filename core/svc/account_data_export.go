package svc

import (
	"msime/core/account"
	"msime/core/base/pathtrust"
	"msime/core/base/sjson"
)

func accountDataExportCall(r *Request, d *Deps, request accountRequest) []byte {
	var action struct {
		_           sjson.DenyUnknownFields
		Operation   string `json:"operation"`
		Destination string `json:"destination"`
	}
	if sjson.Unmarshal(request.Action, &action) != nil || action.Operation != "data_export" ||
		len(action.Destination) > 16384 || !pathtrust.IsAbs(action.Destination) {
		return Err(account.Invalid.Code(), nil)
	}
	if request.LegacyDirectory != nil {
		account.AdoptLegacyAccountSession(*request.LegacyDirectory, *request.Directory)
	}
	api, err := newAccountClient(d.Network, request.ClientAgent)
	if err != nil {
		return accountDetailedError(err)
	}
	defer api.Close()
	session := account.NewSession(api, account.NewFileSessionStorage(*request.Directory, account.NativeLayout))
	exported, err := session.DataExport(r.Ctx, action.Destination)
	if err != nil {
		return accountDetailedError(err)
	}
	return OK(exported)
}
