package svc

import (
	"uuid"

	"msime/core/account"
	"msime/core/base/serde"
)

func isCandidateRemoteReadOperation(operation string) bool {
	switch operation {
	case "candidate_skin_list", "candidate_skin_detail", "candidate_skin_preview":
		return true
	default:
		return false
	}
}

func communityStoreCandidate(r *Request, d *Deps, raw []byte, operation string, store uint64) []byte {
	if d.Network == nil {
		return Err(account.Unavailable.CommunityCode(), nil)
	}
	api, err := account.NewClient(d.Network)
	if err != nil {
		return Err(account.Unavailable.CommunityCode(), nil)
	}
	defer api.Close()
	access, err := communityStoreAccessToken(r.Ctx, d.Rust, store, nil)
	if err != nil {
		return communityStoreReportError(err)
	}
	var value any
	switch operation {
	case "candidate_skin_list":
		var action candidateRemoteList
		if serde.Parse(raw, &action) != nil {
			return Err("community_invalid", nil)
		}
		value, err = api.CandidateSkinsWithToken(r.Ctx, access.AccessToken, action.Offset, action.Search, action.Mine, action.Category)
	case "candidate_skin_detail", "candidate_skin_preview":
		var action communityIDAction
		if serde.Parse(raw, &action) != nil {
			return Err("community_invalid", nil)
		}
		id, parseErr := uuid.Parse(action.ID)
		if parseErr != nil {
			return Err("community_invalid", nil)
		}
		if operation == "candidate_skin_detail" {
			value, err = api.CandidateSkinDetailWithToken(r.Ctx, access.AccessToken, id)
		} else {
			var dataURL string
			dataURL, err = api.CandidateSkinPreviewWithToken(r.Ctx, access.AccessToken, id)
			value = map[string]string{"dataUrl": dataURL}
		}
	default:
		return Err("community_invalid", nil)
	}
	if err != nil {
		return communityStoreReportError(err)
	}
	return OK(value)
}
