package svc

import (
	"context"

	"msime/core/account"
	"msime/core/base/pathtrust"
	"msime/core/base/sjson"
)

type accountSessionAdoptAction struct {
	_            sjson.DenyUnknownFields
	Operation    string  `json:"operation"`
	Path         *string `json:"path"`
	IdentityPath *string `json:"identity_path"`
	Item         string  `json:"item"`
	From         string  `json:"from"`
}

func accountSessionAdoptCall(ctx context.Context, directory string, raw []byte) []byte {
	var action accountSessionAdoptAction
	if sjson.Unmarshal(raw, &action) != nil || action.Operation != "session_adopt" {
		return Err(account.Invalid.Code(), nil)
	}
	if (action.Item != "account" && action.Item != "anonymous") || (action.From != "settings" && action.From != "keyboard") {
		return Err(account.Invalid.Code(), nil)
	}
	if action.IdentityPath != nil && action.Item != "anonymous" {
		return Err(account.Invalid.Code(), nil)
	}
	if action.Path != nil && (len(*action.Path) > 16384 || !pathtrust.IsAbs(*action.Path)) {
		return Err(account.Invalid.Code(), nil)
	}
	if action.IdentityPath != nil && (len(*action.IdentityPath) > 16384 || !pathtrust.IsAbs(*action.IdentityPath)) {
		return Err(account.Invalid.Code(), nil)
	}

	var published *account.SavedSession
	var err error
	if action.Path != nil {
		published, err = account.ReadPublishedSession(*action.Path)
		if err != nil {
			return Err(accountAccessTokenError(err), nil)
		}
	}
	var identity *account.AnonymousIdentity
	if action.IdentityPath != nil {
		identity, err = account.ReadPublishedIdentity(*action.IdentityPath)
		if err != nil {
			return Err(accountAccessTokenError(err), nil)
		}
	}
	from := account.SessionAdoptSettings
	if action.From == "keyboard" {
		from = account.SessionAdoptKeyboard
	}
	var outcome account.SessionAdoptOutcome
	if action.Item == "account" {
		session := account.NewSession(nil, account.NewFileSessionStorage(directory, account.NativeLayout))
		outcome, err = session.AdoptSession(ctx, published, from)
	} else {
		session := account.NewSession(nil, account.NewAnonymousSessionStorage(directory))
		outcome, err = session.AdoptAnonymousSession(ctx, published, from, directory, identity, action.IdentityPath != nil)
	}
	if err != nil {
		return Err(accountAccessTokenError(err), nil)
	}
	value := map[string]any{"outcome": outcome.String()}
	if outcome == account.SessionLocalUnreadable {
		value["local_unreadable"] = true
	}
	return OK(value)
}
