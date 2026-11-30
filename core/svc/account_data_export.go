package svc

import (
	"msime/core/account"
	"msime/core/base/pathtrust"
	"msime/core/base/sjson"
)

func accountDataExportCall(r *Request, d *Deps, request accountRequest) []byte {
	if err := accountValidateDataExport(request.Action); err != nil {
		return Err(account.Invalid.Code(), nil)
	}
	var action struct {
		_           sjson.DenyUnknownFields
		Operation   string `json:"operation"`
		Destination string `json:"destination"`
	}
	_ = sjson.Unmarshal(request.Action, &action)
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

func accountValidateDataExport(raw []byte) error {
	var action struct {
		_           sjson.DenyUnknownFields
		Operation   string `json:"operation"`
		Destination string `json:"destination"`
	}
	if sjson.Unmarshal(raw, &action) != nil || action.Operation != "data_export" ||
		len(action.Destination) > 16384 || !pathtrust.IsAbs(action.Destination) {
		return account.Invalid
	}
	return nil
}
