package svc

import (
	"context"

	"msime/core/account"
	"msime/core/base/sjson"
)

func accountDataSummaryStoreCall(ctx context.Context, d *Deps, raw []byte, store uint64) []byte {
	var action accountDataSummaryAction
	if sjson.Unmarshal(raw, &action) != nil || action.Operation != "data_summary" {
		return Err(account.Invalid.Code(), nil)
	}
	if d.Network == nil {
		return Err(account.Unavailable.Code(), nil)
	}
	access, err := communityStoreAccessToken(ctx, d.Rust, store, nil)
	if err != nil {
		return Err(accountAccessTokenError(err), nil)
	}
	api, err := account.NewClient(d.Network)
	if err != nil {
		return Err(accountAccessTokenError(err), nil)
	}
	defer api.Close()
	summary, err := api.DataSummary(ctx, access.AccessToken)
	if err != nil {
		return Err(accountAccessTokenError(err), nil)
	}
	return OK(map[string]any{"bytes": summary.Bytes, "sections": summary.Sections, "anonymous_voice": "unknown"})
}
