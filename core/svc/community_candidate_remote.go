package svc

import (
	"context"
	"uuid"

	"msime/core/account"
	"msime/core/base/serde"
	skinsync "msime/core/skin/sync"
)

type candidateRemoteList struct {
	_         serde.Serde `serde:"CandidateSkinList,deny_unknown_fields"`
	Operation string      `serde:"operation"`
	Offset    uint64      `serde:"offset"`
	Search    string      `serde:"search"`
	Mine      bool        `serde:"mine"`
	Category  *string     `serde:"category"`
}

type candidateRemoteInstall struct {
	_         serde.Serde `serde:"CandidateSkinInstall,deny_unknown_fields"`
	Operation string      `serde:"operation"`
	ID        string      `serde:"id"`
	Replace   bool        `serde:"replace"`
}

type candidateRemoteCategory struct {
	_         serde.Serde `serde:"CandidateSkinSetCategory,deny_unknown_fields"`
	Operation string      `serde:"operation"`
	ID        string      `serde:"id"`
	Category  string      `serde:"category"`
}

type candidateRemoteVisibility struct {
	_          serde.Serde                     `serde:"CandidateSkinSetVisibility,deny_unknown_fields"`
	Operation  string                          `serde:"operation"`
	ID         string                          `serde:"id"`
	Visibility account.CandidateSkinVisibility `serde:"visibility"`
}

type candidateRemotePublish struct {
	_           serde.Serde                      `serde:"CandidateSkinPublish,deny_unknown_fields"`
	Operation   string                           `serde:"operation"`
	SkinID      string                           `serde:"skin_id"`
	ID          string                           `serde:"id"`
	Name        string                           `serde:"name"`
	Description string                           `serde:"description"`
	Visibility  *account.CandidateSkinVisibility `serde:"visibility"`
	Category    *string                          `serde:"category"`
}

func isCandidateRemoteOperation(operation string) bool {
	switch operation {
	case "candidate_skin_list", "candidate_skin_detail", "candidate_skin_preview", "candidate_skin_rate",
		"candidate_skin_set_category", "candidate_skin_set_visibility", "candidate_skin_install", "candidate_skin_unpublish", "candidate_skin_publish",
		"candidate_skin_sync":
		return true
	}
	return false
}

func callCandidateRemote(ctx context.Context, session *account.Session, request communityRequest, operation string) (any, error) {
	switch operation {
	case "candidate_skin_list":
		var action candidateRemoteList
		if serde.Parse(request.Action, &action) != nil {
			return nil, account.Invalid
		}
		return session.CandidateSkins(ctx, action.Offset, action.Search, action.Mine, action.Category)
	case "candidate_skin_detail", "candidate_skin_preview", "candidate_skin_unpublish":
		var action communityIDAction
		if serde.Parse(request.Action, &action) != nil {
			return nil, account.Invalid
		}
		id, err := uuid.Parse(action.ID)
		if err != nil {
			return nil, account.Invalid
		}
		switch operation {
		case "candidate_skin_detail":
			return session.CandidateSkinDetail(ctx, id)
		case "candidate_skin_preview":
			dataURL, err := session.CandidateSkinPreview(ctx, id)
			return map[string]string{"dataUrl": dataURL}, err
		default:
			err := skinsync.Unpublish(*request.SkinsDirectory, id, func() error { return session.UnpublishCandidateSkin(ctx, id) })
			return map[string]bool{"deleted": true}, err
		}
	case "candidate_skin_rate":
		var action communityRateAction
		if serde.Parse(request.Action, &action) != nil {
			return nil, account.Invalid
		}
		id, err := uuid.Parse(action.ID)
		if err != nil {
			return nil, account.Invalid
		}
		return map[string]uint8{"stars": action.Stars}, session.RateCandidateSkin(ctx, id, action.Stars)
	case "candidate_skin_set_category":
		var action candidateRemoteCategory
		if serde.Parse(request.Action, &action) != nil {
			return nil, account.Invalid
		}
		id, err := uuid.Parse(action.ID)
		if err != nil {
			return nil, account.Invalid
		}
		return session.SetCandidateSkinCategory(ctx, id, action.Category)
	case "candidate_skin_set_visibility":
		var action candidateRemoteVisibility
		if serde.Parse(request.Action, &action) != nil {
			return nil, account.Invalid
		}
		id, err := uuid.Parse(action.ID)
		if err != nil {
			return nil, account.Invalid
		}
		return session.SetCandidateSkinVisibility(ctx, id, action.Visibility)
	case "candidate_skin_install":
		var action candidateRemoteInstall
		if serde.Parse(request.Action, &action) != nil {
			return nil, account.Invalid
		}
		id, err := uuid.Parse(action.ID)
		if err != nil {
			return nil, account.Invalid
		}
		pack, err := session.DownloadCandidateSkin(ctx, id)
		if err != nil {
			return nil, err
		}
		return nil, skinsync.InstallDownloaded(*request.SkinsDirectory, pack, action.Replace)
	case "candidate_skin_publish":
		var action candidateRemotePublish
		if serde.Parse(request.Action, &action) != nil {
			return nil, account.Invalid
		}
		id, err := uuid.Parse(action.ID)
		if err != nil {
			return nil, account.Invalid
		}
		visibility := account.CandidateSkinVisibility("public")
		if action.Visibility != nil {
			visibility = *action.Visibility
		}
		if action.Category != nil {
			canonical := account.CandidateSkinCategory(*action.Category)
			action.Category = &canonical
		}
		return skinsync.PublishSkin(ctx, *request.SkinsDirectory, session, skinsync.PublishRequest{
			PackageID: action.SkinID, ID: id, Name: action.Name, Description: action.Description,
			Visibility: visibility, Category: action.Category,
		})
	default:
		return nil, account.Invalid
	}
}
