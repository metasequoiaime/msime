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

func isCandidateRemoteWriteOperation(operation string) bool {
	switch operation {
	case "candidate_skin_rate", "candidate_skin_set_category", "candidate_skin_set_visibility":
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
	signedIn, anonymous, _, err := newHostSessionPairWithAPI(r.Ctx, d, store, api)
	if err != nil {
		return communityStoreReportError(err)
	}
	access, err := account.SharedAccessTokenIn(r.Ctx, signedIn, anonymous, nil, nil)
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

func communityStoreCandidateWrite(r *Request, d *Deps, raw []byte, operation string, store uint64) []byte {
	if d.Network == nil {
		return Err(account.Unavailable.CommunityCode(), nil)
	}
	api, err := account.NewClient(d.Network)
	if err != nil {
		return Err(account.Unavailable.CommunityCode(), nil)
	}
	defer api.Close()
	signedIn, anonymous, _, err := newHostSessionPairWithAPI(r.Ctx, d, store, api)
	if err != nil {
		return communityStoreReportError(err)
	}
	access, err := account.SharedAccessTokenIn(r.Ctx, signedIn, anonymous, nil, nil)
	if err != nil {
		return communityStoreReportError(err)
	}
	if operation == "candidate_skin_rate" {
		var action communityRateAction
		if serde.Parse(raw, &action) != nil {
			return Err("community_invalid", nil)
		}
		id, parseErr := uuid.Parse(action.ID)
		if parseErr != nil {
			return Err("community_invalid", nil)
		}
		err = api.RateCandidateSkinWithToken(r.Ctx, access.AccessToken, id, action.Stars)
		if err == nil {
			return OK(map[string]uint8{"stars": action.Stars})
		}
	} else if operation == "candidate_skin_set_category" {
		var action candidateRemoteCategory
		if serde.Parse(raw, &action) != nil {
			return Err("community_invalid", nil)
		}
		id, parseErr := uuid.Parse(action.ID)
		if parseErr != nil {
			return Err("community_invalid", nil)
		}
		var item account.CandidateSkinItem
		item, err = api.SetCandidateSkinCategoryWithToken(r.Ctx, access.AccessToken, id, action.Category)
		if err == nil {
			return OK(item)
		}
	} else {
		var action candidateRemoteVisibility
		if serde.Parse(raw, &action) != nil {
			return Err("community_invalid", nil)
		}
		id, parseErr := uuid.Parse(action.ID)
		if parseErr != nil {
			return Err("community_invalid", nil)
		}
		var item account.CandidateSkinItem
		item, err = api.SetCandidateSkinVisibilityWithToken(r.Ctx, access.AccessToken, id, action.Visibility)
		if err == nil {
			return OK(item)
		}
	}
	return communityStoreReportError(err)
}
