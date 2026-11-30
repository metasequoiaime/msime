package svc

import (
	"context"

	"msime/core/account"
	"msime/core/base/sjson"
)

type accountDownloadLinkAction struct {
	_         sjson.DenyUnknownFields
	Operation string `json:"operation"`
	Platform  string `json:"platform"`
}

func accountDownloadLinkCall(ctx context.Context, session *account.Session, raw []byte) []byte {
	var action accountDownloadLinkAction
	if sjson.Unmarshal(raw, &action) != nil || action.Operation != "download_link" || !account.ValidDownloadLinkPlatform(action.Platform) {
		return Err(account.Invalid.Code(), nil)
	}
	link, err := session.DownloadLink(ctx, action.Platform)
	if err != nil {
		return Err(accountAccessTokenError(err), nil)
	}
	return OK(link)
}
