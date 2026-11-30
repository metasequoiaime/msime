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

func accountDevicesActionValid(operation string, raw []byte) bool {
	switch operation {
	case "sessions_list":
		var action accountSessionsListAction
		return sjson.Unmarshal(raw, &action) == nil && action.Operation == operation
	case "session_revoke":
		var action accountSessionRevokeAction
		return sjson.Unmarshal(raw, &action) == nil && action.Operation == operation && account.ValidDeviceSessionID(action.ID)
	default:
		return false
	}
}

func accountSessionsListCall(ctx context.Context, session *account.Session, raw []byte) []byte {
	if !accountDevicesActionValid("sessions_list", raw) {
		return Err(account.Invalid.Code(), nil)
	}
	devices, err := session.Devices(ctx)
	if err != nil {
		return Err(accountAccessTokenError(err), nil)
	}
	return OK(devices)
}

func accountSessionRevokeCall(ctx context.Context, session *account.Session, raw []byte) []byte {
	if !accountDevicesActionValid("session_revoke", raw) {
		return Err(account.Invalid.Code(), nil)
	}
	var action accountSessionRevokeAction
	if sjson.Unmarshal(raw, &action) != nil {
		return Err(account.Invalid.Code(), nil)
	}
	signedOut, err := session.RevokeDevice(ctx, action.ID)
	if err != nil {
		return Err(accountAccessTokenError(err), nil)
	}
	return OK(map[string]bool{"signed_out": signedOut})
}
