package svc

import (
	"context"

	"msime/core/account"
	"msime/core/base/sjson"
)

type accountQqLinksAction struct {
	_         sjson.DenyUnknownFields
	Operation string `json:"operation"`
}

type accountQqLinkRedeemAction struct {
	_         sjson.DenyUnknownFields
	Operation string `json:"operation"`
	Code      string `json:"code"`
}

type accountQqLinkDeleteAction struct {
	_         sjson.DenyUnknownFields
	Operation string `json:"operation"`
	ID        string `json:"id"`
}

func accountQqActionValid(operation string, raw []byte) bool {
	switch operation {
	case "qq_links":
		var action accountQqLinksAction
		return sjson.Unmarshal(raw, &action) == nil && action.Operation == operation
	case "qq_link_redeem":
		var action accountQqLinkRedeemAction
		return sjson.Unmarshal(raw, &action) == nil && action.Operation == operation && account.ValidQqLinkCode(account.NormalizeQqLinkCode(action.Code))
	case "qq_link_delete":
		var action accountQqLinkDeleteAction
		return sjson.Unmarshal(raw, &action) == nil && action.Operation == operation && account.ValidQqLinkID(action.ID)
	default:
		return false
	}
}

func accountQqLinksCall(ctx context.Context, session *account.Session, raw []byte) []byte {
	if !accountQqActionValid("qq_links", raw) {
		return Err(account.Invalid.Code(), nil)
	}
	links, err := session.QQLinks(ctx)
	if err != nil {
		return Err(accountAccessTokenError(err), nil)
	}
	return OK(links)
}

func accountQqLinkRedeemCall(ctx context.Context, session *account.Session, raw []byte) []byte {
	if !accountQqActionValid("qq_link_redeem", raw) {
		return Err(account.Invalid.Code(), nil)
	}
	var action accountQqLinkRedeemAction
	if sjson.Unmarshal(raw, &action) != nil {
		return Err(account.Invalid.Code(), nil)
	}
	link, err := session.RedeemQqLink(ctx, action.Code)
	if err != nil {
		return Err(accountAccessTokenError(err), nil)
	}
	return OK(link)
}

func accountQqLinkDeleteCall(ctx context.Context, session *account.Session, raw []byte) []byte {
	if !accountQqActionValid("qq_link_delete", raw) {
		return Err(account.Invalid.Code(), nil)
	}
	var action accountQqLinkDeleteAction
	if sjson.Unmarshal(raw, &action) != nil {
		return Err(account.Invalid.Code(), nil)
	}
	if err := session.DeleteQqLink(ctx, action.ID); err != nil {
		return Err(accountAccessTokenError(err), nil)
	}
	return OK(nil)
}
