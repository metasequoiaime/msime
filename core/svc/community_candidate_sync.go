package svc

import (
	"context"

	"msime/core/account"
	"msime/core/base/serde"
	skinsync "msime/core/skin/sync"
)

func communityCandidateSync(ctx context.Context, session *account.Session, request communityRequest) (skinsync.SyncReport, error) {
	var action struct {
		_         serde.Serde `serde:"CandidateSkinSync,deny_unknown_fields"`
		Operation string      `serde:"operation"`
	}
	if serde.Parse(request.Action, &action) != nil {
		return skinsync.SyncReport{}, account.Invalid
	}
	return skinsync.Reconcile(ctx, *request.SkinsDirectory, session)
}
