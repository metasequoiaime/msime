package svc

import (
	"context"

	"msime/core/account"
	"msime/core/base/serde"
)

func isCommunityModerationOperation(operation string) bool {
	switch operation {
	case "report", "block", "block_list", "unblock":
		return true
	default:
		return false
	}
}

func callCommunityModeration(ctx context.Context, api *account.BackendClient, session *account.Session, directory string, raw []byte, operation string) (any, error) {
	switch operation {
	case "report":
		var action struct {
			_         serde.Serde `serde:"CommunityReportAction,deny_unknown_fields"`
			Operation string      `serde:"operation"`
			Kind      string      `serde:"kind"`
			ID        string      `serde:"id"`
			Reason    string      `serde:"reason"`
			Detail    *string     `serde:"detail"`
		}
		if serde.Parse(raw, &action) != nil {
			return nil, account.Invalid
		}
		var detail string
		if action.Detail != nil {
			detail = *action.Detail
		}
		anonymous := account.NewSession(api, account.NewAnonymousSessionStorage(directory))
		return nil, session.ReportCommunityItem(ctx, anonymous, action.Kind, action.ID, action.Reason, detail)
	case "block":
		var action struct {
			_         serde.Serde `serde:"CommunityBlockAction,deny_unknown_fields"`
			Operation string      `serde:"operation"`
			Kind      string      `serde:"kind"`
			ID        string      `serde:"id"`
		}
		if serde.Parse(raw, &action) != nil {
			return nil, account.Invalid
		}
		return session.BlockCommunityAuthor(ctx, action.Kind, action.ID)
	case "block_list":
		var action struct {
			_         serde.Serde `serde:"CommunityBlockListAction,deny_unknown_fields"`
			Operation string      `serde:"operation"`
		}
		if serde.Parse(raw, &action) != nil {
			return nil, account.Invalid
		}
		return session.CommunityBlocks(ctx)
	case "unblock":
		var action struct {
			_         serde.Serde `serde:"CommunityUnblockAction,deny_unknown_fields"`
			Operation string      `serde:"operation"`
			ID        string      `serde:"id"`
		}
		if serde.Parse(raw, &action) != nil {
			return nil, account.Invalid
		}
		return nil, session.UnblockCommunityAuthor(ctx, action.ID)
	default:
		return nil, account.Invalid
	}
}
