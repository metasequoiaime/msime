package svc

import (
	"uuid"

	"msime/core/account"
	"msime/core/base/serde"
)

func isCommunityResourceWriteOperation(operation string) bool {
	switch operation {
	case "resource_publish", "resource_apply", "resource_save", "resource_rate", "resource_unpublish":
		return true
	default:
		return false
	}
}

func communityStoreResourceWrite(r *Request, d *Deps, raw []byte, operation string, store uint64) []byte {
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
	case "resource_publish":
		var action communityResourcePublishAction
		if serde.Parse(raw, &action) != nil {
			return Err("community_invalid", nil)
		}
		id, parseErr := uuid.Parse(action.ID)
		if parseErr != nil {
			return Err("community_invalid", nil)
		}
		value, err = api.PublishCommunityResourceWithToken(r.Ctx, access.AccessToken, id, account.CommunityResourcePublishRequest{
			Kind: action.Kind, Name: action.Name, Description: action.Description, Content: action.Content, Revision: action.Revision,
		})
	case "resource_apply":
		var action communityResourceApplyAction
		if serde.Parse(raw, &action) != nil {
			return Err("community_invalid", nil)
		}
		id, parseErr := uuid.Parse(action.ID)
		if parseErr != nil {
			return Err("community_invalid", nil)
		}
		value, err = api.ApplyCommunityResourceWithToken(r.Ctx, access.AccessToken, id, action.ResourceRevision)
	case "resource_save":
		var action communityResourceSaveAction
		if serde.Parse(raw, &action) != nil {
			return Err("community_invalid", nil)
		}
		id, parseErr := uuid.Parse(action.ID)
		if parseErr != nil {
			return Err("community_invalid", nil)
		}
		err = api.SaveCommunityResourceWithToken(r.Ctx, access.AccessToken, id, action.Saved)
	case "resource_rate":
		var action communityRateAction
		if serde.Parse(raw, &action) != nil {
			return Err("community_invalid", nil)
		}
		id, parseErr := uuid.Parse(action.ID)
		if parseErr != nil {
			return Err("community_invalid", nil)
		}
		err = api.RateCommunityResourceWithToken(r.Ctx, access.AccessToken, id, action.Stars)
		if err == nil {
			value = map[string]uint8{"stars": action.Stars}
		}
	case "resource_unpublish":
		var action communityIDAction
		if serde.Parse(raw, &action) != nil {
			return Err("community_invalid", nil)
		}
		id, parseErr := uuid.Parse(action.ID)
		if parseErr != nil {
			return Err("community_invalid", nil)
		}
		err = api.UnpublishCommunityResourceWithToken(r.Ctx, access.AccessToken, id)
	default:
		return Err("community_invalid", nil)
	}
	if err != nil {
		return communityStoreReportError(err)
	}
	if value == nil {
		return OK(nil)
	}
	return OK(value)
}
