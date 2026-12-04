package svc

import (
	"context"

	"msime/core/account"
	"msime/core/base/serde"
	"msime/core/router"
	"msime/core/skin/editor"
	skinsync "msime/core/skin/sync"
)

func communityCandidateSync(ctx context.Context, _ router.Caller, session *account.Session, request communityRequest) (skinsync.SyncReport, error) {
	var action struct {
		_         serde.Serde `serde:"CandidateSkinSync,deny_unknown_fields"`
		Operation string      `serde:"operation"`
	}
	if serde.Parse(request.Action, &action) != nil {
		return skinsync.SyncReport{}, account.Invalid
	}
	return skinsync.Reconcile(ctx, *request.SkinsDirectory, session)
}

func candidateSyncDraft(draft editor.Draft, operation string, root *string) error {
	var err error
	switch operation {
	case "check":
		_, err = draft.Check()
	case "create":
		if root == nil {
			return &editor.Failure{Code: "storage"}
		}
		_, err = draft.Install(*root, true)
	default:
		return &editor.Failure{Code: "storage"}
	}
	return err
}
