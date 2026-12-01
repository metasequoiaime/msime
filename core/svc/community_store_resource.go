package svc

import (
	"uuid"

	"msime/core/account"
	"msime/core/base/serde"
)

func isCommunityResourceReadOperation(operation string) bool {
	return operation == "resource_list" || operation == "resource_detail"
}

func communityStoreResource(r *Request, d *Deps, raw []byte, operation string, store uint64) []byte {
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
	if operation == "resource_list" {
		var action communityResourceListAction
		if serde.Parse(raw, &action) != nil {
			return Err("community_invalid", nil)
		}
		value, err = api.CommunityResourcesWithToken(r.Ctx, access.AccessToken, action.Kind, action.Scope, action.Search, action.Offset)
	} else {
		var action communityIDAction
		if serde.Parse(raw, &action) != nil {
			return Err("community_invalid", nil)
		}
		id, parseErr := uuid.Parse(action.ID)
		if parseErr != nil {
			return Err("community_invalid", nil)
		}
		value, err = api.CommunityResourceDetailWithToken(r.Ctx, access.AccessToken, id)
	}
	if err != nil {
		return communityStoreReportError(err)
	}
	return OK(value)
}
