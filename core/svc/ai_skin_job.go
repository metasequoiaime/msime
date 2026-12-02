package svc

import (
	"context"
	"encoding/json"

	"msime/core/account"
	"msime/core/base/pathtrust"
	"msime/core/base/sjson"
	"msime/core/router"
	"msime/core/wire"
)

const aiSkinJobRequestLimit = 64 * 1024

type aiSkinJobRequest struct {
	_               sjson.DenyUnknownFields
	Directory       *string         `json:"directory"`
	LegacyDirectory *string         `json:"legacy_directory"`
	SessionStore    *uint64         `json:"session_store"`
	Action          json.RawMessage `json:"action"`
}

type aiSkinJobAction struct {
	_         sjson.DenyUnknownFields
	Operation string `json:"operation"`
	Prompt    string `json:"prompt"`
	ID        string `json:"id"`
}

func init() { addArea("ai_skin_job", aiSkinJobRegister) }

func aiSkinJobRegister(c *wire.Core, d *Deps) {
	Handle(c, Spec{
		Name:  "ai_skin_job",
		Flags: FlagAcceptsStore,
		Shape: wire.ShapeBuf,
		Args:  []wire.Arg{{Name: "request", Enc: wire.EncJSON}},
	}, func(r *Request) []byte { return aiSkinJob(r, d) })
}

func aiSkinJob(r *Request, d *Deps) []byte {
	if len(r.Params) == 0 || len(r.Params) > aiSkinJobRequestLimit {
		return Err("ai_skin_invalid", nil)
	}
	var request aiSkinJobRequest
	if sjson.Unmarshal(r.Params, &request) != nil || len(request.Action) == 0 {
		return Err("ai_skin_invalid", nil)
	}
	var action aiSkinJobAction
	if sjson.Unmarshal(request.Action, &action) != nil || action.Operation != "create" && action.Operation != "get" && action.Operation != "delete" {
		return Err("ai_skin_invalid", nil)
	}
	if request.SessionStore != nil || request.Directory == nil || len(*request.Directory) > 16*1024 || !pathtrust.IsAbs(*request.Directory) {
		if request.SessionStore != nil && request.Directory == nil {
			return aiSkinJobStore(r, d, request, action)
		}
		return Err("ai_skin_invalid", nil)
	}
	if request.LegacyDirectory != nil && (len(*request.LegacyDirectory) > 16*1024 || !pathtrust.IsAbs(*request.LegacyDirectory)) {
		return Err("ai_skin_invalid", nil)
	}
	if d.Network == nil {
		return Err(account.Unavailable.Code(), nil)
	}
	if request.LegacyDirectory != nil {
		account.AdoptLegacyAccountSession(*request.LegacyDirectory, *request.Directory)
	}
	api, err := account.NewClient(d.Network)
	if err != nil {
		return Err(accountAccessTokenError(err), nil)
	}
	defer api.Close()
	session := account.NewSession(api, account.NewFileSessionStorage(*request.Directory, account.NativeLayout))
	anonymous := account.NewSession(api, account.NewAnonymousSessionStorage(*request.Directory))
	value, _, err := account.WithSharedAccessToken(r.Ctx, session, anonymous, nil, func(client *account.BackendClient, token string) (any, error) {
		switch action.Operation {
		case "create":
			return client.CreateAiSkinJob(r.Ctx, action.Prompt, token)
		case "get":
			return client.GetAiSkinJob(r.Ctx, action.ID, token)
		default:
			return nil, client.DeleteAiSkinJob(r.Ctx, action.ID, token)
		}
	})
	if err != nil {
		return Err(accountAccessTokenError(err), nil)
	}
	if action.Operation == "delete" {
		return OK(nil)
	}
	return OK(value)
}

func aiSkinJobStore(r *Request, d *Deps, request aiSkinJobRequest, action aiSkinJobAction) []byte {
	if d.Network == nil {
		return Err(account.Unavailable.Code(), nil)
	}
	api, err := account.NewClient(d.Network)
	if err != nil {
		return Err(accountAccessTokenError(err), nil)
	}
	defer api.Close()
	signedIn, anonymous, _, err := newHostSessionPairWithAPI(r.Ctx, d, *request.SessionStore, api)
	if err != nil {
		return accountDetailedError(err)
	}
	access, err := account.SharedAccessTokenIn(r.Ctx, signedIn, anonymous, nil, nil)
	if err != nil {
		return accountDetailedError(err)
	}
	call := func(token string) (any, error) {
		switch action.Operation {
		case "create":
			return api.CreateAiSkinJob(r.Ctx, action.Prompt, token)
		case "get":
			return api.GetAiSkinJob(r.Ctx, action.ID, token)
		default:
			return nil, api.DeleteAiSkinJob(r.Ctx, action.ID, token)
		}
	}
	value, err := call(access.AccessToken)
	if failure, ok := err.(account.Failure); ok && failure.IsUnauthorized() {
		replacement, replacementErr := account.SharedAccessTokenIn(r.Ctx, signedIn, anonymous, &access.AccessToken, nil)
		if replacementErr != nil {
			return accountDetailedError(replacementErr)
		}
		if replacement.UserID != access.UserID {
			return Err("account_cancelled", nil)
		}
		value, err = call(replacement.AccessToken)
	}
	if err != nil {
		return accountDetailedError(err)
	}
	if action.Operation == "delete" {
		return OK(nil)
	}
	return OK(value)
}

func aiSkinJobRust(r *Request, rust router.Caller) []byte {
	if rust == nil {
		return Err(wire.CodeHostUnavailable, nil)
	}
	answer, err := rust.Call(context.WithoutCancel(r.Ctx), r.Method, r.Params)
	if err != nil {
		return Err(wire.CodeHostUnavailable, nil)
	}
	return answer
}
