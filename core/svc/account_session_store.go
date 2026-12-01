package svc

import (
	"context"

	"msime/core/account"
	"msime/core/base/sjson"
)

func accountSessionStoreCall(r *Request, d *Deps, raw []byte, store uint64, operation string) []byte {
	var action struct {
		Operation string `json:"operation"`
		All       *bool  `json:"all"`
	}
	if sjson.Unmarshal(raw, &action) != nil || action.Operation != operation || operation == "logout" && action.All == nil {
		return Err(account.Invalid.Code(), nil)
	}
	api, signedIn, anonymous, backend, err := newHostSessionPair(r.Ctx, d, store)
	if err != nil {
		return Err(accountAccessTokenError(err), nil)
	}
	defer api.Close()
	switch operation {
	case "logout":
		err = signedIn.Logout(context.WithoutCancel(r.Ctx), *action.All)
	case "forget":
		err = signedIn.Forget(r.Ctx)
	case "ensure_anonymous":
		err = account.EnsureAnonymousAccountIn(r.Ctx, anonymous, backend)
	default:
		return Err(account.Invalid.Code(), nil)
	}
	if err != nil {
		return Err(accountAccessTokenError(err), nil)
	}
	return OK(nil)
}
