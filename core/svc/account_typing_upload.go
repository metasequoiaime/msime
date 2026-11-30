package svc

import (
	"context"
	"time"

	"msime/core/account"
	"msime/core/base/pathtrust"
	"msime/core/base/sjson"
)

type accountTypingUploadStatusAction struct {
	_                   sjson.DenyUnknownFields
	Operation           string `json:"operation"`
	StatisticsDirectory string `json:"statistics_directory"`
}

type accountTypingUploadSetAction struct {
	_                   sjson.DenyUnknownFields
	Operation           string `json:"operation"`
	StatisticsDirectory string `json:"statistics_directory"`
	Enabled             *bool  `json:"enabled"`
	Day                 string `json:"day"`
	Platform            string `json:"platform"`
}

type accountTypingUploadAction struct {
	_                   sjson.DenyUnknownFields
	Operation           string `json:"operation"`
	StatisticsDirectory string `json:"statistics_directory"`
	Day                 string `json:"day"`
	Platform            string `json:"platform"`
	Force               bool   `json:"force"`
}

func accountTypingUploadStatusCall(session *account.Session, raw []byte) []byte {
	var action accountTypingUploadStatusAction
	if sjson.Unmarshal(raw, &action) != nil || action.Operation != "typing_upload_status" || len(action.StatisticsDirectory) > typingStatisticsDirectoryLimit || !pathtrust.IsAbs(action.StatisticsDirectory) {
		return Err(account.Invalid.Code(), nil)
	}
	user, err := session.Status()
	if err != nil {
		return Err(accountAccessTokenError(err), nil)
	}
	state, err := typingStatisticsReadUploadState(action.StatisticsDirectory)
	if err != nil {
		return Err("account_storage", nil)
	}
	var lastUpload any
	if state.LastUploadMs > 0 {
		lastUpload = state.LastUploadMs
	}
	return OK(map[string]any{
		"enabled":        state.Enabled,
		"last_upload_ms": lastUpload,
		"signed_in":      user != nil,
	})
}

func accountTypingUploadSetCall(ctx context.Context, session *account.Session, raw []byte) []byte {
	var action accountTypingUploadSetAction
	if sjson.Unmarshal(raw, &action) != nil || action.Operation != "typing_upload_set" || action.Enabled == nil || !accountTypingUploadRequestValid(action.StatisticsDirectory, action.Day, action.Platform) {
		return Err(account.Invalid.Code(), nil)
	}
	user, err := session.Status()
	if err != nil {
		return Err(accountAccessTokenError(err), nil)
	}
	if *action.Enabled && user == nil {
		return Err(account.Unauthorized.Code(), nil)
	}
	state, err := typingStatisticsSetUploadEnabledState(action.StatisticsDirectory, *action.Enabled)
	if err != nil {
		return Err("account_storage", nil)
	}
	if *action.Enabled {
		body, device, skip, err := typingStatisticsPrepareUpload(action.StatisticsDirectory, action.Day, action.Platform, true, uint64(time.Now().UnixMilli()))
		if err != nil {
			return Err("account_storage", nil)
		}
		if skip == "" {
			if err := session.PutTypingStatistics(ctx, body); err != nil {
				return Err(accountAccessTokenError(err), nil)
			}
			state, err = typingStatisticsRecordUploadState(action.StatisticsDirectory, device, uint64(time.Now().UnixMilli()))
			if err != nil {
				return Err("account_storage", nil)
			}
		}
	} else if err := session.DeleteTypingStatistics(ctx); err != nil {
		return Err(accountAccessTokenError(err), nil)
	}
	return OK(accountTypingUploadValue(state, user != nil))
}

func accountTypingUploadCall(ctx context.Context, session *account.Session, raw []byte) []byte {
	var action accountTypingUploadAction
	if sjson.Unmarshal(raw, &action) != nil || action.Operation != "typing_upload" || !accountTypingUploadRequestValid(action.StatisticsDirectory, action.Day, action.Platform) {
		return Err(account.Invalid.Code(), nil)
	}
	user, err := session.Status()
	if err != nil {
		return Err(accountAccessTokenError(err), nil)
	}
	if user != nil {
		body, device, skip, err := typingStatisticsPrepareUpload(action.StatisticsDirectory, action.Day, action.Platform, action.Force, uint64(time.Now().UnixMilli()))
		if err != nil {
			return Err("account_storage", nil)
		}
		if skip == "" {
			if err := session.PutTypingStatistics(ctx, body); err != nil {
				return Err(accountAccessTokenError(err), nil)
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
	return OK(accountTypingUploadValue(state, user != nil))
}

func accountTypingUploadRequestValid(directory, day, platform string) bool {
	if len(directory) > typingStatisticsDirectoryLimit || !pathtrust.IsAbs(directory) || !typingStatisticsValidDay(day) {
		return false
	}
	switch platform {
	case "windows", "macos", "linux", "android", "ios", "harmony":
		return true
	default:
		return false
	}
}

func accountTypingUploadValue(state typingStatisticsUploadState, signedIn bool) map[string]any {
	var lastUpload any
	if state.LastUploadMs > 0 {
		lastUpload = state.LastUploadMs
	}
	return map[string]any{"enabled": state.Enabled, "last_upload_ms": lastUpload, "signed_in": signedIn}
}
