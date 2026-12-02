package svc

import (
	"msime/core/account"
	"msime/core/base/sjson"
)

func accountDataExportStoreCall(r *Request, d *Deps, raw []byte, store uint64) []byte {
	if err := accountValidateDataExport(raw); err != nil {
		return Err(account.Invalid.Code(), nil)
	}
	var action struct {
		Operation   string `json:"operation"`
		Destination string `json:"destination"`
	}
	if sjson.Unmarshal(raw, &action) != nil {
		return Err(account.Invalid.Code(), nil)
	}
	if d.Network == nil {
		return Err(account.Unavailable.Code(), nil)
	}
	api, err := account.NewClient(d.Network)
	if err != nil {
		return accountDetailedError(err)
	}
	defer api.Close()
	signedIn, _, _, err := newHostSessionPairWithAPI(r.Ctx, d, store, api)
	if err != nil {
		return accountDetailedError(err)
	}
	exported, err := signedIn.DataExport(r.Ctx, action.Destination)
	if err != nil {
		return accountDetailedError(err)
	}
	return OK(exported)
}
