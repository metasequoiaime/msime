package svc

import (
	"context"

	"msime/core/account"
	"msime/core/base/sjson"
)

type accountSessionsListAction struct {
	_         sjson.DenyUnknownFields
	Operation string `json:"operation"`
}

type accountSessionRevokeAction struct {
	_         sjson.DenyUnknownFields
	Operation string `json:"operation"`
	ID        string `json:"id"`
}

func accountSessionsListCall(ctx context.Context, session *account.Session, raw []byte) []byte {
	var action accountSessionsListAction
	if sjson.Unmarshal(raw, &action) != nil || action.Operation != "sessions_list" {
		return Err(account.Invalid.Code(), nil)
	}
	devices, err := session.Devices(ctx)
	if err != nil {
		return Err(accountAccessTokenError(err), nil)
	}
	return OK(devices)
}

func accountSessionRevokeCall(ctx context.Context, session *account.Session, raw []byte) []byte {
	var action accountSessionRevokeAction
	if sjson.Unmarshal(raw, &action) != nil || action.Operation != "session_revoke" || !account.ValidDeviceSessionID(action.ID) {
		return Err(account.Invalid.Code(), nil)
	}
	signedOut, err := session.RevokeDevice(ctx, action.ID)
	if err != nil {
		return Err(accountAccessTokenError(err), nil)
	}
	return OK(map[string]bool{"signed_out": signedOut})
}
