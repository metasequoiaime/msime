package svc

import (
	"msime/core/account"
	"msime/core/base/pathtrust"
)

func isCandidateStoreRemoteOperation(operation string) bool {
	return isCandidateRemoteOperation(operation)
}

func communityStoreCandidateRemote(r *Request, d *Deps, request communityRequest, operation string, store uint64) []byte {
	needsDirectory := operation == "candidate_skin_install" || operation == "candidate_skin_unpublish" || operation == "candidate_skin_publish" || operation == "candidate_skin_sync"
	if needsDirectory && (request.SkinsDirectory == nil || len(*request.SkinsDirectory) > 16<<10 || !pathtrust.IsAbs(*request.SkinsDirectory)) {
		return Err("community_invalid", nil)
	}
	if d.Network == nil {
		return Err(account.Unavailable.CommunityCode(), nil)
	}
	api, err := account.NewClient(d.Network)
	if err != nil {
		return Err(account.Unavailable.CommunityCode(), nil)
	}
	defer api.Close()
	signedIn, _, _, err := newHostSessionPairWithAPI(r.Ctx, d, store, api)
	if err != nil {
		return communityStoreReportError(err)
	}
	var value any
	if operation == "candidate_skin_sync" {
		value, err = communityCandidateSync(r.Ctx, signedIn, request)
	} else {
		value, err = callCandidateRemote(r.Ctx, signedIn, request, operation)
	}
	if err != nil {
		return communityFailureResponse(err)
	}
	if operation == "candidate_skin_install" || operation == "candidate_skin_sync" {
		return communitySkinCatalog(*request.SkinsDirectory)
	}
	return OK(value)
}
