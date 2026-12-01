package svc

import (
	"context"
	"encoding/json"

	"msime/core/account"
	"msime/core/base/serde"
	"msime/core/base/sjson"
	"msime/core/router"
	"msime/core/wire"
)

type communityStoreReportAction struct {
	_         serde.Serde `serde:"CommunityStoreReport,deny_unknown_fields"`
	Operation string      `serde:"operation"`
	Kind      string      `serde:"kind"`
	ID        string      `serde:"id"`
	Reason    string      `serde:"reason"`
	Detail    *string     `serde:"detail,default"`
}

func communityStoreReport(r *Request, d *Deps, raw []byte, store uint64) []byte {
	var action communityStoreReportAction
	if serde.Parse(raw, &action) != nil || action.Operation != "report" {
		return Err("community_invalid", nil)
	}
	detail := ""
	if action.Detail != nil {
		detail = *action.Detail
	}
	report, err := account.NewCommunityReport(action.Kind, action.ID, action.Reason, detail)
	if err != nil {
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
	signedIn, anonymous, backend, err := newHostSessionPairWithAPI(r.Ctx, d, store, api)
	if err != nil {
		return communityStoreReportError(err)
	}
	access, err := account.SharedAccessTokenIn(r.Ctx, signedIn, anonymous, nil, nil)
	if err == account.Unauthorized {
		if ensureErr := account.EnsureAnonymousAccountIn(r.Ctx, anonymous, backend); ensureErr != nil {
			return communityStoreReportError(ensureErr)
		}
		access, err = account.SharedAccessTokenIn(r.Ctx, signedIn, anonymous, nil, nil)
	}
	if err != nil {
		return communityStoreReportError(err)
	}
	err = api.ReportCommunityItemWithToken(r.Ctx, report, access.AccessToken)
	if failure, ok := err.(account.Error); ok {
		return Err(failure.CommunityCode(), nil)
	}
	if err != nil {
		return Err(account.Unavailable.CommunityCode(), nil)
	}
	return OK(nil)
}

func communityStoreModeration(r *Request, d *Deps, raw []byte, store uint64) []byte {
	var action struct {
		Operation string `json:"operation"`
		Kind      string `json:"kind"`
		ID        string `json:"id"`
	}
	if sjson.Unmarshal(raw, &action) != nil || action.Operation == "report" {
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
	signedIn, anonymous, _, err := newHostSessionPairWithAPI(r.Ctx, d, store, api)
	if err != nil {
		return communityStoreReportError(err)
	}
	access, err := account.SharedAccessTokenIn(r.Ctx, signedIn, anonymous, nil, nil)
	if err != nil {
		return communityStoreReportError(err)
	}
	if access.Anonymous {
		return Err(account.Unauthorized.CommunityCode(), nil)
	}
	var value any
	switch action.Operation {
	case "block":
		value, err = api.BlockCommunityAuthorWithToken(r.Ctx, access.AccessToken, action.Kind, action.ID)
	case "block_list":
		value, err = api.CommunityBlocksWithToken(r.Ctx, access.AccessToken)
	case "unblock":
		err = api.UnblockCommunityAuthorWithToken(r.Ctx, access.AccessToken, action.ID)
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

type communityStoreAccess struct {
	AccessToken string `json:"access_token"`
	UserID      string `json:"user_id"`
	Anonymous   bool   `json:"anonymous"`
}

func communityStoreAccessToken(ctx context.Context, rust router.Caller, store uint64, rejected *string) (account.SharedAccessToken, error) {
	var zero account.SharedAccessToken
	if rust == nil || store == 0 {
		return zero, account.Unavailable
	}
	request := map[string]any{"session_store": store}
	if rejected != nil {
		request["rejected_token"] = *rejected
	}
	params, err := json.Marshal(request)
	if err != nil {
		return zero, account.Invalid
	}
	answer, err := rust.Call(ctx, "account_access_token", params)
	if err != nil {
		return zero, account.Unavailable
	}
	envelope, err := wire.ParseEnvelope(answer)
	if err != nil || !envelope.OK {
		if err == nil {
			return zero, account.Error(envelope.Err.Code)
		}
		return zero, account.Unavailable
	}
	var access communityStoreAccess
	if json.Unmarshal(envelope.Value, &access) != nil || access.AccessToken == "" || access.UserID == "" {
		return zero, account.Unavailable
	}
	return account.SharedAccessToken{AccessToken: access.AccessToken, UserID: access.UserID, Anonymous: access.Anonymous}, nil
}

func communityStoreEnsureAnonymous(ctx context.Context, rust router.Caller, store uint64) error {
	if rust == nil || store == 0 {
		return account.Unavailable
	}
	params, err := json.Marshal(map[string]any{"session_store": store, "action": map[string]string{"operation": "ensure_anonymous"}})
	if err != nil {
		return account.Invalid
	}
	answer, err := rust.Call(ctx, "account", params)
	if err != nil {
		return account.Unavailable
	}
	envelope, err := wire.ParseEnvelope(answer)
	if err != nil || !envelope.OK {
		if err == nil {
			return account.Error(envelope.Err.Code)
		}
		return account.Unavailable
	}
	return nil
}

func communityStoreReportError(err error) []byte {
	return Err(communityErrorCode(err), nil)
}
