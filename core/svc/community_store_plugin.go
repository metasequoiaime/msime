package svc

import (
	"errors"

	"msime/core/account"
	"msime/core/base/pathtrust"
	"msime/core/plugins"
)

func isCommunityPluginStoreOperation(operation string) bool {
	switch operation {
	case "plugin_list", "plugin_detail", "plugin_rate", "plugin_delete", "plugin_pack_preview", "plugin_publish", "plugin_install":
		return true
	default:
		return false
	}
}

func communityStorePlugin(r *Request, d *Deps, request communityRequest, operation string, store uint64) []byte {
	var packed *plugins.PackedPlugin
	if operation == "plugin_pack_preview" || operation == "plugin_publish" {
		if request.StateRoot == nil || len(*request.StateRoot) > 16<<10 || !pathtrust.IsAbs(*request.StateRoot) {
			return Err("community_invalid", nil)
		}
		var err error
		packed, err = communityPreparePlugin(request, operation, plugins.Reader{ScriptValidator: d.ScriptModuleValidator})
		if errors.Is(err, plugins.ErrNeedsNative) {
			return communityRustBoundary(r, d)
		}
		if err != nil {
			return communityFailureResponse(err)
		}
		if operation == "plugin_pack_preview" {
			return OK(packed.Preview)
		}
	}
	if operation == "plugin_install" && (request.StateRoot == nil || len(*request.StateRoot) > 16<<10 || !pathtrust.IsAbs(*request.StateRoot)) {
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
	if operation == "plugin_install" {
		value, err := communityInstallPlugin(r.Ctx, d.Rust, signedIn, request, plugins.Reader{ScriptValidator: d.ScriptModuleValidator})
		if err != nil {
			return communityFailureResponse(err)
		}
		return OK(value)
	}
	value, err := callCommunityPlugin(r.Ctx, signedIn, request.Action, operation, packed)
	if err != nil {
		return communityFailureResponse(err)
	}
	return OK(value)
}
