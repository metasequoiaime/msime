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

func accountQqLinksCall(ctx context.Context, session *account.Session, raw []byte) []byte {
	var action accountQqLinksAction
	if sjson.Unmarshal(raw, &action) != nil || action.Operation != "qq_links" {
		return Err(account.Invalid.Code(), nil)
	}
	links, err := session.QQLinks(ctx)
	if err != nil {
		return Err(accountAccessTokenError(err), nil)
	}
	return OK(links)
}

func accountQqLinkRedeemCall(ctx context.Context, session *account.Session, raw []byte) []byte {
	var action accountQqLinkRedeemAction
	if sjson.Unmarshal(raw, &action) != nil || action.Operation != "qq_link_redeem" || !account.ValidQqLinkCode(account.NormalizeQqLinkCode(action.Code)) {
		return Err(account.Invalid.Code(), nil)
	}
	link, err := session.RedeemQqLink(ctx, action.Code)
	if err != nil {
		return Err(accountAccessTokenError(err), nil)
	}
	return OK(link)
}

func accountQqLinkDeleteCall(ctx context.Context, session *account.Session, raw []byte) []byte {
	var action accountQqLinkDeleteAction
	if sjson.Unmarshal(raw, &action) != nil || action.Operation != "qq_link_delete" || !account.ValidQqLinkID(action.ID) {
		return Err(account.Invalid.Code(), nil)
	}
	if err := session.DeleteQqLink(ctx, action.ID); err != nil {
		return Err(accountAccessTokenError(err), nil)
	}
	return OK(nil)
}
