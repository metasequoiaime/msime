package svc

import (
	"context"

	"msime/core/account"
)

func accountDiagnosticsUploadStoreCall(r *Request, d *Deps, raw []byte, store uint64) []byte {
	upload, err := accountPreparedDiagnosticUpload(raw)
	if err != nil {
		return accountDiagnosticsUploadError(err)
	}
	if d.Network == nil {
		return Err(account.Unavailable.Code(), nil)
	}
	api, err := account.NewClient(d.Network)
	if err != nil {
		return accountDetailedError(err)
	}
	defer api.Close()
	signedIn, anonymous, _, err := newHostSessionPairWithAPI(r.Ctx, d, store, api)
	if err != nil {
		return accountDetailedError(err)
	}
	access, err := account.SharedAccessTokenIn(r.Ctx, signedIn, anonymous, nil, nil)
	if err != nil {
		return accountDetailedError(err)
	}
	receipt, err := api.SendDiagnosticUpload(context.WithoutCancel(r.Ctx), upload, access.AccessToken)
	if err != nil {
		return accountDetailedError(err)
	}
	return OK(map[string]any{
		"id": receipt.ID, "mcp_url": receipt.MCPURL, "token": receipt.Token, "expires_at": receipt.ExpiresAt,
		"counts": upload.Counts, "user_id": access.UserID, "anonymous": access.Anonymous,
	})
}
