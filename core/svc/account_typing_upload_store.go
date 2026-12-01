package svc

import (
	"context"
	"time"

	"msime/core/account"
	"msime/core/base/pathtrust"
	"msime/core/base/sjson"
)

func accountTypingUploadStoreCall(ctx context.Context, d *Deps, raw []byte, store uint64) []byte {
	var probe struct {
		Operation string `json:"operation"`
	}
	if sjson.Unmarshal(raw, &probe) != nil {
		return Err(account.Invalid.Code(), nil)
	}
	if probe.Operation != "typing_upload_status" && probe.Operation != "typing_upload_set" && probe.Operation != "typing_upload" {
		return Err(account.Invalid.Code(), nil)
	}
	if d.Network == nil {
		return Err(account.Unavailable.Code(), nil)
	}
	var action accountTypingUploadAction
	if probe.Operation == "typing_upload_status" {
		var status accountTypingUploadStatusAction
		if sjson.Unmarshal(raw, &status) != nil || status.Operation != probe.Operation || len(status.StatisticsDirectory) > typingStatisticsDirectoryLimit || !pathtrust.IsAbs(status.StatisticsDirectory) {
			return Err(account.Invalid.Code(), nil)
		}
		return accountTypingUploadStoreStatus(ctx, d, status.StatisticsDirectory, store)
	}
	if probe.Operation == "typing_upload_set" {
		var set accountTypingUploadSetAction
		if sjson.Unmarshal(raw, &set) != nil || set.Operation != probe.Operation || set.Enabled == nil || !accountTypingUploadRequestValid(set.StatisticsDirectory, set.Day, set.Platform) {
			return Err(account.Invalid.Code(), nil)
		}
		return accountTypingUploadStoreSet(ctx, d, set, store)
	}
	if sjson.Unmarshal(raw, &action) != nil || action.Operation != probe.Operation || !accountTypingUploadRequestValid(action.StatisticsDirectory, action.Day, action.Platform) {
		return Err(account.Invalid.Code(), nil)
	}
	return accountTypingUploadStoreUpload(ctx, d, action, store)
}

func accountTypingUploadStoreStatus(ctx context.Context, d *Deps, directory string, store uint64) []byte {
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
	state, err := typingStatisticsReadUploadState(directory)
	if err != nil {
		return Err("account_storage", nil)
	}
	return OK(accountTypingUploadValue(state, !access.Anonymous))
}

func accountTypingUploadStoreSet(ctx context.Context, d *Deps, action accountTypingUploadSetAction, store uint64) []byte {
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
	if *action.Enabled && access.Anonymous {
		return Err(account.Unauthorized.Code(), nil)
	}
	state, err := typingStatisticsSetUploadEnabledState(action.StatisticsDirectory, *action.Enabled)
	if err != nil {
		return Err("account_storage", nil)
	}
	if *action.Enabled {
		body, device, skip, prepareErr := typingStatisticsPrepareUpload(action.StatisticsDirectory, action.Day, action.Platform, true, uint64(time.Now().UnixMilli()))
		if prepareErr != nil {
			return Err("account_storage", nil)
		}
		if skip == "" {
			if err := api.PutTypingStatistics(ctx, body, access.AccessToken); err != nil {
				return Err(accountAccessTokenError(err), nil)
			}
			state, err = typingStatisticsRecordUploadState(action.StatisticsDirectory, device, uint64(time.Now().UnixMilli()))
			if err != nil {
				return Err("account_storage", nil)
			}
		}
	} else if err := api.DeleteTypingStatistics(ctx, access.AccessToken); err != nil {
		return Err(accountAccessTokenError(err), nil)
	}
	return OK(accountTypingUploadValue(state, !access.Anonymous))
}

func accountTypingUploadStoreUpload(ctx context.Context, d *Deps, action accountTypingUploadAction, store uint64) []byte {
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
	if !access.Anonymous {
		body, device, skip, prepareErr := typingStatisticsPrepareUpload(action.StatisticsDirectory, action.Day, action.Platform, action.Force, uint64(time.Now().UnixMilli()))
		if prepareErr != nil {
			return Err("account_storage", nil)
		}
		if skip == "" {
			uploadErr := api.PutTypingStatistics(ctx, body, access.AccessToken)
			if uploadErr != nil {
				return Err(accountAccessTokenError(uploadErr), nil)
			}
			if _, err := typingStatisticsRecordUploadState(action.StatisticsDirectory, device, uint64(time.Now().UnixMilli())); err != nil {
				return Err("account_storage", nil)
			}
		}
	}
	state, err := typingStatisticsReadUploadState(action.StatisticsDirectory)
	if err != nil {
		return Err("account_storage", nil)
	}
	return OK(accountTypingUploadValue(state, !access.Anonymous))
}
