package svc

import (
	"context"

	"msime/core/account"
	"msime/core/base/sjson"
)

func accountUploadAvatarStoreCall(ctx context.Context, d *Deps, raw []byte, store uint64) []byte {
	var action accountAvatarUploadAction
	if sjson.Unmarshal(raw, &action) != nil || action.Operation != "upload_avatar" {
		return Err(account.Invalid.Code(), nil)
	}
	image, err := account.ReadAvatarUpload(action.Path)
	if err != nil {
		return Err(account.Invalid.Code(), nil)
	}
	if d.Network == nil {
		return Err(account.Unavailable.Code(), nil)
	}
	api, err := account.NewClient(d.Network)
	if err != nil {
		return Err(accountAccessTokenError(err), nil)
	}
	defer api.Close()
	signedIn, anonymous, _, err := newHostSessionPairWithAPI(ctx, d, store, api)
	if err != nil {
		return Err(accountAccessTokenError(err), nil)
	}
	access, err := account.SharedAccessTokenIn(ctx, signedIn, anonymous, nil, nil)
	if err != nil {
		return Err(accountAccessTokenError(err), nil)
	}
	if err := api.UploadAvatar(ctx, image, access.AccessToken); err != nil {
		return Err(accountAccessTokenError(err), nil)
	}
	profile, err := api.Profile(ctx, access.AccessToken)
	if err != nil {
		return Err(accountAccessTokenError(err), nil)
	}
	return OK(account.ProfileForPage(profile))
}
