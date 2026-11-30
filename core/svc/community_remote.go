package svc

import (
	"errors"

	"msime/core/account"
	"msime/core/plugins"
	"msime/core/skin/editor"
)

func communityRemote(r *Request, d *Deps, request communityRequest, operation string, packed *plugins.PackedPlugin) []byte {
	if d.Network == nil {
		return Err(account.Unavailable.CommunityCode(), nil)
	}
	api, err := account.NewClient(d.Network)
	if err != nil {
		return Err(communityErrorCode(err), nil)
	}
	defer api.Close()
	directory := *request.Directory
	if request.LegacyDirectory != nil {
		account.AdoptLegacyAccountSession(*request.LegacyDirectory, directory)
	}
	session := account.NewSession(api, account.NewFileSessionStorage(directory, account.NativeLayout))
	var value any
	switch {
	case operation == "candidate_skin_sync":
		value, err = communityCandidateSync(r.Ctx, d.Rust, session, request)
	case isCommunityModerationOperation(operation):
		value, err = callCommunityModeration(r.Ctx, api, session, directory, request.Action, operation)
	case operation == "plugin_install":
		value, err = communityInstallPlugin(r.Ctx, d.Rust, session, request, plugins.Reader{ScriptValidator: d.ScriptModuleValidator})
	case isCommunityPluginOperation(operation):
		value, err = callCommunityPlugin(r.Ctx, session, request.Action, operation, packed)
	case isCommunityResourceOperation(operation):
		value, err = callCommunityResource(r.Ctx, session, request.Action, operation)
	default:
		value, err = callCandidateRemote(r.Ctx, session, request, operation)
	}
	switch {
	case errors.Is(err, editor.ErrNeedsNative):
		return rustJSONBoundary(r, d.Rust, communityRequestLimit, "community_invalid")
	case err != nil:
		return communityFailureResponse(err)
	case operation == "candidate_skin_install":
		return communitySkinCatalog(*request.SkinsDirectory)
	default:
		return OK(value)
	}
}

func communityFailureResponse(err error) []byte {
	var failure *plugins.Error
	if errors.As(err, &failure) {
		if failure.Detail != "" {
			return Err(failure.Code, map[string]string{"detail": failure.Detail})
		}
		return Err(failure.Code, nil)
	}
	return Err(communityErrorCode(err), nil)
}

func communityErrorCode(err error) string {
	var classified account.Error
	if errors.As(err, &classified) {
		return classified.CommunityCode()
	}
	var packageError *editor.Failure
	if errors.As(err, &packageError) {
		return packageError.Code
	}
	return account.Unavailable.CommunityCode()
}
