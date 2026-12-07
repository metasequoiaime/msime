package svc

import (
	"context"
	"encoding/json"
	"errors"

	"msime/core/account"
	"msime/core/base/pathtrust"
	"msime/core/base/sjson"
	"msime/core/netx"
	"msime/core/prefs"
	"msime/core/router"
	"msime/core/wire"
)

const accountRequestLimit = 4 * 1024 * 1024

func init() { addArea("account", accountRegister) }

type accountRequest struct {
	_               sjson.DenyUnknownFields
	Directory       *string         `json:"directory"`
	LegacyDirectory *string         `json:"legacy_directory"`
	SessionStore    *uint64         `json:"session_store"`
	ClientAgent     *string         `json:"client_agent"`
	Action          json.RawMessage `json:"action"`
}

type accountOperationProbe struct {
	Operation string  `json:"operation"`
	Purpose   *string `json:"purpose"`
}

type accountOperation struct {
	_         sjson.DenyUnknownFields
	Operation string `json:"operation"`
}

type accountRequestCodeAction struct {
	_         sjson.DenyUnknownFields
	Operation string `json:"operation"`
	Provider  string `json:"provider"`
	Target    string `json:"target"`
	Purpose   string `json:"purpose"`
}

type accountLoginAction struct {
	_           sjson.DenyUnknownFields
	Operation   string `json:"operation"`
	ChallengeID string `json:"challenge_id"`
	Code        string `json:"code"`
	Purpose     string `json:"purpose"`
}

type accountAppleLoginAction struct {
	_             sjson.DenyUnknownFields
	Operation     string `json:"operation"`
	ChallengeID   string `json:"challenge_id"`
	IdentityToken string `json:"identity_token"`
}

type accountGoogleTokenLoginAction struct {
	_           sjson.DenyUnknownFields
	Operation   string `json:"operation"`
	ChallengeID string `json:"challenge_id"`
	IDToken     string `json:"id_token"`
	Purpose     string `json:"purpose"`
}

type accountHuaweiLoginAction struct {
	_           sjson.DenyUnknownFields
	Operation   string `json:"operation"`
	ChallengeID string `json:"challenge_id"`
	IDToken     string `json:"id_token"`
}

type accountAppleWebStartAction struct {
	_         sjson.DenyUnknownFields
	Operation string `json:"operation"`
	App       string `json:"app"`
	Purpose   string `json:"purpose"`
}

type accountAppleWebLoginAction struct {
	_            sjson.DenyUnknownFields
	Operation    string `json:"operation"`
	Grant        string `json:"grant"`
	CodeVerifier string `json:"code_verifier"`
	Purpose      string `json:"purpose"`
}

type accountRenameAction struct {
	_           sjson.DenyUnknownFields
	Operation   string `json:"operation"`
	DisplayName string `json:"display_name"`
}

type accountAvatarUploadAction struct {
	_         sjson.DenyUnknownFields
	Operation string `json:"operation"`
	Path      string `json:"path"`
}

type accountPreferencesUploadAction struct {
	_                    sjson.DenyUnknownFields
	Operation            string `json:"operation"`
	PreferencesDirectory string `json:"preferences_directory"`
}

type accountPreferencesApplyAction struct {
	_                    sjson.DenyUnknownFields
	Operation            string              `json:"operation"`
	PreferencesDirectory string              `json:"preferences_directory"`
	UserID               string              `json:"user_id"`
	Preferences          account.Preferences `json:"preferences"`
}

type accountGoogleChallengeAction struct {
	_         sjson.DenyUnknownFields
	Operation string  `json:"operation"`
	Target    *string `json:"target"`
	Purpose   string  `json:"purpose"`
}

type accountLogoutAction struct {
	_         sjson.DenyUnknownFields
	Operation string `json:"operation"`
	All       *bool  `json:"all"`
}

type accountDataDeleteAction struct {
	_         sjson.DenyUnknownFields
	Operation string   `json:"operation"`
	Sections  []string `json:"sections"`
}

type accountDataSummaryAction struct {
	_         sjson.DenyUnknownFields
	Operation string `json:"operation"`
}

type accountEmptyAction struct {
	_         sjson.DenyUnknownFields
	Operation string `json:"operation"`
}

func accountRegister(c *wire.Core, d *Deps) {
	Handle(c, Spec{
		Name:  "account",
		Flags: FlagJobAllowed | FlagAcceptsStore | FlagWritesPreferences,
		Shape: wire.ShapeBuf,
		Args:  []wire.Arg{{Name: "request", Enc: wire.EncJSON}},
	}, func(r *Request) []byte { return accountRequestCallWithHost(r, d, c) })
}

func accountRequestCall(r *Request, d *Deps) []byte {
	return accountRequestCallWithHost(r, d, nil)
}

func accountRequestCallWithHost(r *Request, d *Deps, c *wire.Core) []byte {
	if len(r.Params) == 0 || len(r.Params) > accountRequestLimit {
		return Err(account.Invalid.Code(), nil)
	}
	var request accountRequest
	if sjson.Unmarshal(r.Params, &request) != nil || len(request.Action) == 0 {
		return Err(account.Invalid.Code(), nil)
	}
	if (request.Directory == nil) == (request.SessionStore == nil) || request.SessionStore != nil && request.LegacyDirectory != nil || request.ClientAgent != nil && request.Directory == nil {
		return Err(account.Invalid.Code(), nil)
	}
	if request.Directory != nil {
		if len(*request.Directory) > 16384 || !pathtrust.IsAbs(*request.Directory) {
			return Err(account.Invalid.Code(), nil)
		}
	}
	if request.LegacyDirectory != nil && (len(*request.LegacyDirectory) > 16384 || !pathtrust.IsAbs(*request.LegacyDirectory)) {
		return Err(account.Invalid.Code(), nil)
	}
	if request.ClientAgent != nil && !account.ValidClientAgent(*request.ClientAgent) {
		return Err(account.Invalid.Code(), nil)
	}
	var operation accountOperationProbe
	if sjson.Unmarshal(request.Action, &operation) != nil || operation.Operation == "" {
		return Err(account.Invalid.Code(), nil)
	}
	if !accountOperationKnown(operation.Operation) {
		return Err(account.Invalid.Code(), nil)
	}
	if operation.Purpose != nil && *operation.Purpose != "login" && *operation.Purpose != "link" {
		return Err(account.Invalid.Code(), nil)
	}
	legacyFeedback := request.Directory != nil && request.LegacyDirectory != nil && request.SessionStore == nil && operation.Operation == "feedback"
	legacyDiagnosticsUpload := request.Directory != nil && request.LegacyDirectory != nil && request.SessionStore == nil && operation.Operation == "diagnostics_upload"
	legacyVoiceContribution := request.Directory != nil && request.LegacyDirectory != nil && request.SessionStore == nil && operation.Operation == "voice_contribution"
	legacyVoiceDelete := request.Directory != nil && request.LegacyDirectory != nil && request.SessionStore == nil && operation.Operation == "voice_delete"
	legacyDataExport := request.Directory != nil && request.LegacyDirectory != nil && request.SessionStore == nil && operation.Operation == "data_export"
	legacySharedRequest := request.Directory != nil && request.LegacyDirectory != nil && request.SessionStore == nil && (operation.Operation == "chat" || operation.Operation == "chat_models" || operation.Operation == "translate")
	legacyDiagnosticsManagement := request.Directory != nil && request.LegacyDirectory != nil && request.SessionStore == nil && (operation.Operation == "diagnostics_state" || operation.Operation == "diagnostics_regenerate_token" || operation.Operation == "diagnostics_delete")
	legacyPreferencesPut := request.Directory != nil && request.LegacyDirectory != nil && request.SessionStore == nil && operation.Operation == "preferences_put"
	legacyTypingUploadStatusNoNetwork := request.Directory != nil && request.LegacyDirectory != nil && request.SessionStore == nil && operation.Operation == "typing_upload_status"
	legacyTypingUploadSetNoNetwork := request.Directory != nil && request.LegacyDirectory != nil && request.SessionStore == nil && operation.Operation == "typing_upload_set"
	legacyTypingUploadNoNetwork := request.Directory != nil && request.LegacyDirectory != nil && request.SessionStore == nil && operation.Operation == "typing_upload"
	legacyGoogleCancelNoNetwork := request.Directory != nil && request.LegacyDirectory != nil && request.SessionStore == nil && operation.Operation == "google_cancel"
	legacyLogoutNoNetwork := request.Directory != nil && request.LegacyDirectory != nil && request.SessionStore == nil && operation.Operation == "logout"
	legacyDeleteNoNetwork := request.Directory != nil && request.LegacyDirectory != nil && request.SessionStore == nil && (operation.Operation == "delete" || operation.Operation == "account_delete")
	legacyEnsureAnonymousNoNetwork := request.Directory != nil && request.LegacyDirectory != nil && request.SessionStore == nil && operation.Operation == "ensure_anonymous"
	legacyPreferencesApplyNoNetwork := request.Directory != nil && request.LegacyDirectory != nil && request.SessionStore == nil && operation.Operation == "preferences_apply"
	legacyRequestCodeNoNetwork := request.Directory != nil && request.LegacyDirectory != nil && request.SessionStore == nil && operation.Operation == "request_code"
	legacyLoginNoNetwork := request.Directory != nil && request.LegacyDirectory != nil && request.SessionStore == nil && operation.Operation == "login"
	legacyAppleChallengeNoNetwork := request.Directory != nil && request.LegacyDirectory != nil && request.SessionStore == nil && operation.Operation == "apple_challenge"
	legacyHuaweiChallengeNoNetwork := request.Directory != nil && request.LegacyDirectory != nil && request.SessionStore == nil && operation.Operation == "huawei_challenge"
	legacyGoogleChallengeNoNetwork := request.Directory != nil && request.LegacyDirectory != nil && request.SessionStore == nil && operation.Operation == "google_challenge"
	legacyGoogleLoginNoNetwork := request.Directory != nil && request.LegacyDirectory != nil && request.SessionStore == nil && operation.Operation == "google_login"
	legacyUploadAvatarNoNetwork := request.Directory != nil && request.LegacyDirectory != nil && request.SessionStore == nil && operation.Operation == "upload_avatar"
	legacyAppleLoginNoNetwork := request.Directory != nil && request.LegacyDirectory != nil && request.SessionStore == nil && operation.Operation == "apple_login"
	legacyGoogleCodeLoginNoNetwork := request.Directory != nil && request.LegacyDirectory != nil && request.SessionStore == nil && operation.Operation == "google_code_login"
	legacyGoogleTokenLoginNoNetwork := request.Directory != nil && request.LegacyDirectory != nil && request.SessionStore == nil && operation.Operation == "google_token_login"
	legacyHuaweiLoginNoNetwork := request.Directory != nil && request.LegacyDirectory != nil && request.SessionStore == nil && operation.Operation == "huawei_login"
	legacyAppleWebStartNoNetwork := request.Directory != nil && request.LegacyDirectory != nil && request.SessionStore == nil && operation.Operation == "apple_web_start"
	legacyAppleWebLoginNoNetwork := request.Directory != nil && request.LegacyDirectory != nil && request.SessionStore == nil && operation.Operation == "apple_web_login"
	if d.Network == nil && request.Directory != nil && request.LegacyDirectory == nil && request.SessionStore == nil && operation.Operation == "feedback" {
		if _, err := accountPreparedFeedback(request.Action); err != nil {
			return accountDetailedError(err)
		}
		return Err(account.Unavailable.Code(), nil)
	}
	if d.Network == nil && legacyFeedback {
		if _, err := accountPreparedFeedback(request.Action); err != nil {
			return accountDetailedError(err)
		}
		account.AdoptLegacyAccountSession(*request.LegacyDirectory, *request.Directory)
		return Err(account.Unavailable.Code(), nil)
	}
	if d.Network == nil && legacyDiagnosticsUpload {
		if _, err := accountPreparedDiagnosticUpload(request.Action); err != nil {
			return accountDiagnosticsUploadError(err)
		}
		account.AdoptLegacyAccountSession(*request.LegacyDirectory, *request.Directory)
		return Err(account.Unavailable.Code(), nil)
	}
	if d.Network == nil && legacyVoiceContribution {
		if _, err := accountPreparedVoiceContribution(request.Action); err != nil {
			return accountDetailedError(err)
		}
		account.AdoptLegacyAccountSession(*request.LegacyDirectory, *request.Directory)
		return Err(account.Unavailable.Code(), nil)
	}
	if d.Network == nil && request.Directory != nil && request.LegacyDirectory == nil && request.SessionStore == nil && operation.Operation == "voice_contribution" {
		if _, err := accountPreparedVoiceContribution(request.Action); err != nil {
			return accountDetailedError(err)
		}
		return Err(account.Unavailable.Code(), nil)
	}
	if d.Network == nil && request.Directory != nil && request.LegacyDirectory == nil && request.SessionStore == nil && operation.Operation == "diagnostics_upload" {
		if _, err := accountPreparedDiagnosticUpload(request.Action); err != nil {
			return accountDiagnosticsUploadError(err)
		}
		return Err(account.Unavailable.Code(), nil)
	}
	if d.Network == nil && request.Directory != nil && request.LegacyDirectory == nil && request.SessionStore == nil && (operation.Operation == "diagnostics_state" || operation.Operation == "diagnostics_regenerate_token" || operation.Operation == "diagnostics_delete") {
		if err := accountValidateDiagnosticsManagement(request.Action); err != nil {
			return accountDetailedError(err)
		}
		return Err(account.Unavailable.Code(), nil)
	}
	if d.Network == nil && request.Directory != nil && request.LegacyDirectory == nil && request.SessionStore == nil && (operation.Operation == "chat" || operation.Operation == "chat_models" || operation.Operation == "translate") {
		if err := accountValidateSharedRequest(request.Action, operation.Operation); err != nil {
			return accountDetailedError(err)
		}
		return Err(account.Unavailable.Code(), nil)
	}
	if d.Network == nil && request.Directory != nil && request.LegacyDirectory == nil && request.SessionStore == nil && operation.Operation == "data_export" {
		if err := accountValidateDataExport(request.Action); err != nil {
			return accountDetailedError(err)
		}
		return Err(account.Unavailable.Code(), nil)
	}
	if d.Network == nil && legacyDataExport {
		if err := accountValidateDataExport(request.Action); err != nil {
			return accountDetailedError(err)
		}
		account.AdoptLegacyAccountSession(*request.LegacyDirectory, *request.Directory)
		return Err(account.Unavailable.Code(), nil)
	}
	if d.Network == nil && legacySharedRequest {
		if err := accountValidateSharedRequest(request.Action, operation.Operation); err != nil {
			return accountDetailedError(err)
		}
		account.AdoptLegacyAccountSession(*request.LegacyDirectory, *request.Directory)
		return Err(account.Unavailable.Code(), nil)
	}
	if d.Network == nil && legacyDiagnosticsManagement {
		if err := accountValidateDiagnosticsManagement(request.Action); err != nil {
			return accountDetailedError(err)
		}
		account.AdoptLegacyAccountSession(*request.LegacyDirectory, *request.Directory)
		return Err(account.Unavailable.Code(), nil)
	}
	if d.Network == nil && legacyPreferencesPut {
		if _, _, err := parseAccountPreferencesPutAction(request.Action); err != nil {
			if err == account.Invalid {
				return Err(account.Invalid.Code(), nil)
			}
			return accountDetailedError(err)
		}
		account.AdoptLegacyAccountSession(*request.LegacyDirectory, *request.Directory)
		return Err(account.Unavailable.Code(), nil)
	}
	if d.Network == nil && legacyTypingUploadStatusNoNetwork {
		var action accountTypingUploadStatusAction
		if sjson.Unmarshal(request.Action, &action) != nil || action.Operation != operation.Operation || len(action.StatisticsDirectory) > typingStatisticsDirectoryLimit || !pathtrust.IsAbs(action.StatisticsDirectory) {
			return Err(account.Invalid.Code(), nil)
		}
		account.AdoptLegacyAccountSession(*request.LegacyDirectory, *request.Directory)
		session := account.NewSession(nil, account.NewFileSessionStorage(*request.Directory, account.NativeLayout))
		return accountTypingUploadStatusCall(session, request.Action)
	}
	if d.Network == nil && legacyTypingUploadSetNoNetwork {
		var action accountTypingUploadSetAction
		if sjson.Unmarshal(request.Action, &action) != nil || action.Operation != operation.Operation || action.Enabled == nil || !accountTypingUploadRequestValid(action.StatisticsDirectory, action.Day, action.Platform) {
			return Err(account.Invalid.Code(), nil)
		}
		account.AdoptLegacyAccountSession(*request.LegacyDirectory, *request.Directory)
		return Err(account.Unavailable.Code(), nil)
	}
	if d.Network == nil && legacyTypingUploadNoNetwork {
		var action accountTypingUploadAction
		if sjson.Unmarshal(request.Action, &action) != nil || action.Operation != operation.Operation || !accountTypingUploadRequestValid(action.StatisticsDirectory, action.Day, action.Platform) {
			return Err(account.Invalid.Code(), nil)
		}
		account.AdoptLegacyAccountSession(*request.LegacyDirectory, *request.Directory)
		return Err(account.Unavailable.Code(), nil)
	}
	if d.Network == nil && legacyGoogleCancelNoNetwork {
		var action accountEmptyAction
		if sjson.Unmarshal(request.Action, &action) != nil || action.Operation != operation.Operation {
			return Err(account.Invalid.Code(), nil)
		}
		account.AdoptLegacyAccountSession(*request.LegacyDirectory, *request.Directory)
		session := account.NewSession(nil, account.NewFileSessionStorage(*request.Directory, account.NativeLayout))
		session.CancelGoogleSignIn()
		return OK(nil)
	}
	if d.Network == nil && legacyLogoutNoNetwork {
		var action accountLogoutAction
		if sjson.Unmarshal(request.Action, &action) != nil || action.Operation != operation.Operation || action.All == nil {
			return Err(account.Invalid.Code(), nil)
		}
		account.AdoptLegacyAccountSession(*request.LegacyDirectory, *request.Directory)
		return accountLogoutWithoutNetwork(r.Ctx, *request.Directory)
	}
	if d.Network == nil && legacyDeleteNoNetwork {
		var action accountEmptyAction
		if sjson.Unmarshal(request.Action, &action) != nil || action.Operation != operation.Operation {
			return Err(account.Invalid.Code(), nil)
		}
		account.AdoptLegacyAccountSession(*request.LegacyDirectory, *request.Directory)
		return Err(account.Unavailable.Code(), nil)
	}
	if d.Network == nil && legacyEnsureAnonymousNoNetwork {
		var action accountEmptyAction
		if sjson.Unmarshal(request.Action, &action) != nil || action.Operation != operation.Operation {
			return Err(account.Invalid.Code(), nil)
		}
		return accountEnsureAnonymousWithoutNetwork(*request.Directory)
	}
	if d.Network == nil && legacyPreferencesApplyNoNetwork {
		var action accountPreferencesApplyAction
		if sjson.Unmarshal(request.Action, &action) != nil || action.Operation != operation.Operation || !accountPreferencesDirectoryValid(action.PreferencesDirectory) {
			return Err(account.Invalid.Code(), nil)
		}
		account.AdoptLegacyAccountSession(*request.LegacyDirectory, *request.Directory)
		return Err(account.Unavailable.Code(), nil)
	}
	if d.Network == nil && legacyRequestCodeNoNetwork {
		var action accountRequestCodeAction
		if sjson.Unmarshal(request.Action, &action) != nil || action.Operation != operation.Operation || action.Purpose == "link" && action.Provider != "email" || !account.ValidRequestCode(action.Provider, action.Target) {
			return Err(account.Invalid.Code(), nil)
		}
		account.AdoptLegacyAccountSession(*request.LegacyDirectory, *request.Directory)
		return Err(account.Unavailable.Code(), nil)
	}
	if d.Network == nil && legacyLoginNoNetwork {
		var action accountLoginAction
		if sjson.Unmarshal(request.Action, &action) != nil || action.Operation != operation.Operation || action.Purpose != "" && action.Purpose != "login" && action.Purpose != "link" || !account.ValidLoginCode(action.ChallengeID, action.Code) {
			return Err(account.Invalid.Code(), nil)
		}
		account.AdoptLegacyAccountSession(*request.LegacyDirectory, *request.Directory)
		return Err(account.Unavailable.Code(), nil)
	}
	if d.Network == nil && legacyAppleChallengeNoNetwork {
		var action accountEmptyAction
		if sjson.Unmarshal(request.Action, &action) != nil || action.Operation != operation.Operation {
			return Err(account.Invalid.Code(), nil)
		}
		account.AdoptLegacyAccountSession(*request.LegacyDirectory, *request.Directory)
		return Err(account.Unavailable.Code(), nil)
	}
	if d.Network == nil && legacyHuaweiChallengeNoNetwork {
		var action accountEmptyAction
		if sjson.Unmarshal(request.Action, &action) != nil || action.Operation != operation.Operation {
			return Err(account.Invalid.Code(), nil)
		}
		account.AdoptLegacyAccountSession(*request.LegacyDirectory, *request.Directory)
		return Err(account.Unavailable.Code(), nil)
	}
	if d.Network == nil && legacyGoogleChallengeNoNetwork {
		var action accountGoogleChallengeAction
		if sjson.Unmarshal(request.Action, &action) != nil || action.Operation != operation.Operation || action.Purpose != "" && action.Purpose != "login" || action.Purpose == "link" && action.Target != nil || action.Target != nil && !account.ValidGoogleLoopbackTarget(*action.Target) {
			return Err(account.Invalid.Code(), nil)
		}
		account.AdoptLegacyAccountSession(*request.LegacyDirectory, *request.Directory)
		return Err(account.Unavailable.Code(), nil)
	}
	if d.Network == nil && legacyGoogleLoginNoNetwork {
		var action accountEmptyAction
		if sjson.Unmarshal(request.Action, &action) != nil || action.Operation != operation.Operation {
			return Err(account.Invalid.Code(), nil)
		}
		account.AdoptLegacyAccountSession(*request.LegacyDirectory, *request.Directory)
		return Err(account.Unavailable.Code(), nil)
	}
	if d.Network == nil && legacyUploadAvatarNoNetwork {
		var action accountAvatarUploadAction
		if sjson.Unmarshal(request.Action, &action) != nil || action.Operation != operation.Operation {
			return Err(account.Invalid.Code(), nil)
		}
		if _, err := account.ReadAvatarUpload(action.Path); err != nil {
			return accountDetailedError(err)
		}
		account.AdoptLegacyAccountSession(*request.LegacyDirectory, *request.Directory)
		return Err(account.Unavailable.Code(), nil)
	}
	if d.Network == nil && legacyAppleLoginNoNetwork {
		var action accountAppleLoginAction
		if sjson.Unmarshal(request.Action, &action) != nil || action.Operation != operation.Operation || !account.ValidLoginRequest(action.ChallengeID, action.IdentityToken) {
			return Err(account.Invalid.Code(), nil)
		}
		account.AdoptLegacyAccountSession(*request.LegacyDirectory, *request.Directory)
		return Err(account.Unavailable.Code(), nil)
	}
	if d.Network == nil && legacyGoogleCodeLoginNoNetwork {
		var action accountLoginAction
		if sjson.Unmarshal(request.Action, &action) != nil || action.Operation != operation.Operation || !account.ValidLoginRequest(action.ChallengeID, action.Code) {
			return Err(account.Invalid.Code(), nil)
		}
		account.AdoptLegacyAccountSession(*request.LegacyDirectory, *request.Directory)
		return Err(account.Unavailable.Code(), nil)
	}
	if d.Network == nil && legacyGoogleTokenLoginNoNetwork {
		var action accountGoogleTokenLoginAction
		if sjson.Unmarshal(request.Action, &action) != nil || action.Operation != operation.Operation || action.Purpose != "" && action.Purpose != "login" && action.Purpose != "link" || !account.ValidLoginRequest(action.ChallengeID, action.IDToken) {
			return Err(account.Invalid.Code(), nil)
		}
		account.AdoptLegacyAccountSession(*request.LegacyDirectory, *request.Directory)
		return Err(account.Unavailable.Code(), nil)
	}
	if d.Network == nil && legacyHuaweiLoginNoNetwork {
		var action accountHuaweiLoginAction
		if sjson.Unmarshal(request.Action, &action) != nil || action.Operation != operation.Operation || !account.ValidLoginRequest(action.ChallengeID, action.IDToken) {
			return Err(account.Invalid.Code(), nil)
		}
		account.AdoptLegacyAccountSession(*request.LegacyDirectory, *request.Directory)
		return Err(account.Unavailable.Code(), nil)
	}
	if d.Network == nil && legacyAppleWebStartNoNetwork {
		var action accountAppleWebStartAction
		if sjson.Unmarshal(request.Action, &action) != nil || action.Operation != operation.Operation || action.Purpose != "" && action.Purpose != "login" && action.Purpose != "link" || !account.ValidAppleWebApp(action.App) {
			return Err(account.Invalid.Code(), nil)
		}
		account.AdoptLegacyAccountSession(*request.LegacyDirectory, *request.Directory)
		return Err(account.Unavailable.Code(), nil)
	}
	if d.Network == nil && legacyAppleWebLoginNoNetwork {
		var action accountAppleWebLoginAction
		if sjson.Unmarshal(request.Action, &action) != nil || action.Operation != operation.Operation || action.Purpose != "" && action.Purpose != "login" && action.Purpose != "link" || !account.ValidAppleWebLogin(action.Grant, action.CodeVerifier) {
			return Err(account.Invalid.Code(), nil)
		}
		account.AdoptLegacyAccountSession(*request.LegacyDirectory, *request.Directory)
		return Err(account.Unavailable.Code(), nil)
	}
	if d.Network == nil && request.Directory != nil && request.LegacyDirectory == nil && request.SessionStore == nil && operation.Operation == "voice_delete" {
		var action accountEmptyAction
		if sjson.Unmarshal(request.Action, &action) != nil || action.Operation != operation.Operation {
			return Err(account.Invalid.Code(), nil)
		}
		return accountVoiceDeleteWithoutNetwork(*request.Directory)
	}
	if d.Network == nil && legacyVoiceDelete {
		var action accountEmptyAction
		if sjson.Unmarshal(request.Action, &action) != nil || action.Operation != operation.Operation {
			return Err(account.Invalid.Code(), nil)
		}
		account.AdoptLegacyAccountSession(*request.LegacyDirectory, *request.Directory)
		return accountVoiceDeleteWithoutNetwork(*request.Directory)
	}
	if d.Network == nil && request.Directory != nil && request.LegacyDirectory == nil && request.SessionStore == nil && operation.Operation == "ensure_anonymous" {
		var action accountEmptyAction
		if sjson.Unmarshal(request.Action, &action) != nil || action.Operation != operation.Operation {
			return Err(account.Invalid.Code(), nil)
		}
		return accountEnsureAnonymousWithoutNetwork(*request.Directory)
	}
	if d.Network == nil && request.Directory != nil && request.LegacyDirectory == nil && request.SessionStore == nil && operation.Operation == "logout" {
		var action accountLogoutAction
		if sjson.Unmarshal(request.Action, &action) != nil || action.Operation != operation.Operation || action.All == nil {
			return Err(account.Invalid.Code(), nil)
		}
		return accountLogoutWithoutNetwork(r.Ctx, *request.Directory)
	}
	if d.Network == nil && request.Directory != nil && request.LegacyDirectory == nil && request.SessionStore == nil && (operation.Operation == "delete" || operation.Operation == "account_delete") {
		var action accountEmptyAction
		if sjson.Unmarshal(request.Action, &action) != nil || action.Operation != operation.Operation {
			return Err(account.Invalid.Code(), nil)
		}
		return Err(account.Unavailable.Code(), nil)
	}
	if d.Network == nil && request.Directory != nil && request.LegacyDirectory == nil && request.SessionStore == nil && operation.Operation == "google_cancel" {
		var action accountEmptyAction
		if sjson.Unmarshal(request.Action, &action) != nil || action.Operation != operation.Operation {
			return Err(account.Invalid.Code(), nil)
		}
		session := account.NewSession(nil, account.NewFileSessionStorage(*request.Directory, account.NativeLayout))
		session.CancelGoogleSignIn()
		return OK(nil)
	}
	if d.Network == nil && request.Directory != nil && request.LegacyDirectory == nil && request.SessionStore == nil && operation.Operation == "google_login" {
		var action accountEmptyAction
		if sjson.Unmarshal(request.Action, &action) != nil || action.Operation != operation.Operation {
			return Err(account.Invalid.Code(), nil)
		}
		return Err(account.Unavailable.Code(), nil)
	}
	if d.Network == nil && request.Directory != nil && request.LegacyDirectory == nil && request.SessionStore == nil && operation.Operation == "upload_avatar" {
		var action accountAvatarUploadAction
		if sjson.Unmarshal(request.Action, &action) != nil || action.Operation != operation.Operation {
			return Err(account.Invalid.Code(), nil)
		}
		if _, err := account.ReadAvatarUpload(action.Path); err != nil {
			return accountDetailedError(err)
		}
		return Err(account.Unavailable.Code(), nil)
	}
	if d.Network == nil && request.Directory != nil && request.LegacyDirectory == nil && request.SessionStore == nil && operation.Operation == "apple_challenge" {
		var action accountEmptyAction
		if sjson.Unmarshal(request.Action, &action) != nil || action.Operation != operation.Operation {
			return Err(account.Invalid.Code(), nil)
		}
		return Err(account.Unavailable.Code(), nil)
	}
	if d.Network == nil && request.Directory != nil && request.LegacyDirectory == nil && request.SessionStore == nil && operation.Operation == "huawei_challenge" {
		var action accountEmptyAction
		if sjson.Unmarshal(request.Action, &action) != nil || action.Operation != operation.Operation {
			return Err(account.Invalid.Code(), nil)
		}
		return Err(account.Unavailable.Code(), nil)
	}
	if d.Network == nil && request.Directory != nil && request.LegacyDirectory == nil && request.SessionStore == nil && operation.Operation == "google_challenge" {
		var action accountGoogleChallengeAction
		if sjson.Unmarshal(request.Action, &action) != nil || action.Operation != operation.Operation || action.Purpose != "" && action.Purpose != "login" || action.Purpose == "link" && action.Target != nil || action.Target != nil && !account.ValidGoogleLoopbackTarget(*action.Target) {
			return Err(account.Invalid.Code(), nil)
		}
		return Err(account.Unavailable.Code(), nil)
	}
	if d.Network == nil && request.Directory != nil && request.LegacyDirectory == nil && request.SessionStore == nil && operation.Operation == "google_code_login" {
		var action accountLoginAction
		if sjson.Unmarshal(request.Action, &action) != nil || action.Operation != operation.Operation || action.Purpose != "" || !account.ValidLoginRequest(action.ChallengeID, action.Code) {
			return Err(account.Invalid.Code(), nil)
		}
		return Err(account.Unavailable.Code(), nil)
	}
	if d.Network == nil && request.Directory != nil && request.LegacyDirectory == nil && request.SessionStore == nil && operation.Operation == "apple_login" {
		var action accountAppleLoginAction
		if sjson.Unmarshal(request.Action, &action) != nil || action.Operation != operation.Operation || !account.ValidLoginRequest(action.ChallengeID, action.IdentityToken) {
			return Err(account.Invalid.Code(), nil)
		}
		return Err(account.Unavailable.Code(), nil)
	}
	if d.Network == nil && request.Directory != nil && request.LegacyDirectory == nil && request.SessionStore == nil && operation.Operation == "google_token_login" {
		var action accountGoogleTokenLoginAction
		if sjson.Unmarshal(request.Action, &action) != nil || action.Operation != operation.Operation || action.Purpose != "" && action.Purpose != "login" && action.Purpose != "link" || !account.ValidLoginRequest(action.ChallengeID, action.IDToken) {
			return Err(account.Invalid.Code(), nil)
		}
		return Err(account.Unavailable.Code(), nil)
	}
	if d.Network == nil && request.Directory != nil && request.LegacyDirectory == nil && request.SessionStore == nil && operation.Operation == "huawei_login" {
		var action accountHuaweiLoginAction
		if sjson.Unmarshal(request.Action, &action) != nil || action.Operation != operation.Operation || !account.ValidLoginRequest(action.ChallengeID, action.IDToken) {
			return Err(account.Invalid.Code(), nil)
		}
		return Err(account.Unavailable.Code(), nil)
	}
	if d.Network == nil && request.Directory != nil && request.LegacyDirectory == nil && request.SessionStore == nil && operation.Operation == "apple_web_start" {
		var action accountAppleWebStartAction
		if sjson.Unmarshal(request.Action, &action) != nil || action.Operation != operation.Operation || action.Purpose != "" && action.Purpose != "login" && action.Purpose != "link" || !account.ValidAppleWebApp(action.App) {
			return Err(account.Invalid.Code(), nil)
		}
		return Err(account.Unavailable.Code(), nil)
	}
	if d.Network == nil && request.Directory != nil && request.LegacyDirectory == nil && request.SessionStore == nil && operation.Operation == "apple_web_login" {
		var action accountAppleWebLoginAction
		if sjson.Unmarshal(request.Action, &action) != nil || action.Operation != operation.Operation || action.Purpose != "" && action.Purpose != "login" && action.Purpose != "link" || !account.ValidAppleWebLogin(action.Grant, action.CodeVerifier) {
			return Err(account.Invalid.Code(), nil)
		}
		return Err(account.Unavailable.Code(), nil)
	}
	if d.Network == nil && request.Directory != nil && request.LegacyDirectory == nil && request.SessionStore == nil && operation.Operation == "request_code" {
		var action accountRequestCodeAction
		if sjson.Unmarshal(request.Action, &action) != nil || action.Operation != operation.Operation || action.Purpose == "link" && action.Provider != "email" || !account.ValidRequestCode(action.Provider, action.Target) {
			return Err(account.Invalid.Code(), nil)
		}
		return Err(account.Unavailable.Code(), nil)
	}
	if d.Network == nil && request.Directory != nil && request.LegacyDirectory == nil && request.SessionStore == nil && operation.Operation == "login" {
		var action accountLoginAction
		if sjson.Unmarshal(request.Action, &action) != nil || action.Operation != operation.Operation || action.Purpose != "" && action.Purpose != "login" && action.Purpose != "link" || !account.ValidLoginCode(action.ChallengeID, action.Code) {
			return Err(account.Invalid.Code(), nil)
		}
		return Err(account.Unavailable.Code(), nil)
	}
	if operation.Operation == "data_export" && request.Directory != nil && d.Network != nil {
		return accountDataExportCall(r, d, request)
	}
	if request.Directory != nil && d.Network != nil {
		switch operation.Operation {
		case "chat", "chat_models", "translate":
			return accountSharedRequestCall(r, d, request, operation.Operation)
		case "feedback":
			return accountFeedbackCall(r, d, request)
		case "voice_contribution":
			return accountVoiceContributionCall(r, d, request)
		case "preferences_put":
			return accountPreferencesPutCall(r, d, request)
		case "preferences_apply":
			return accountPreferencesApplyCall(r, d, request)
		case "ensure_anonymous", "voice_delete":
			return accountAnonymousCall(r, d, request, operation.Operation)
		case "diagnostics_upload":
			return accountDiagnosticsUploadCall(r, d, request)
		case "diagnostics_state", "diagnostics_regenerate_token", "diagnostics_delete":
			return accountDiagnosticsManagementCall(r, d, request)
		}
	}
	if request.SessionStore != nil && (operation.Operation == "typing_upload_status" || operation.Operation == "typing_upload_set" || operation.Operation == "typing_upload") {
		return accountTypingUploadStoreCall(r.Ctx, d, request.Action, *request.SessionStore)
	}
	if request.SessionStore != nil && operation.Operation == "voice_contribution" {
		return accountVoiceContributionStoreCall(r, d, request.Action, *request.SessionStore)
	}
	if request.SessionStore != nil && operation.Operation == "download_link" {
		return accountDownloadLinkStoreCall(r.Ctx, d, request.Action, *request.SessionStore)
	}
	if request.SessionStore != nil && (operation.Operation == "phrases_load" || operation.Operation == "phrases_save") {
		return accountPhrasesStoreCall(r.Ctx, d, request.Action, *request.SessionStore)
	}
	if request.SessionStore != nil && operation.Operation == "sessions_list" {
		return accountSessionsListStoreCall(r.Ctx, d, request.Action, *request.SessionStore)
	}
	if request.SessionStore != nil && operation.Operation == "providers" {
		return accountProvidersStoreCall(r.Ctx, d, request.Action)
	}
	if request.SessionStore != nil && (operation.Operation == "preferences_schema" || operation.Operation == "preferences_load") {
		return accountPreferencesStoreCall(r.Ctx, d, request.Action, *request.SessionStore, operation.Operation == "preferences_schema")
	}
	if request.SessionStore != nil && operation.Operation == "profile" {
		return accountProfileStoreCall(r.Ctx, d, request.Action, *request.SessionStore)
	}
	if request.SessionStore != nil && operation.Operation == "preferences_put" {
		return accountPreferencesPutStoreCall(r, d, request.Action, *request.SessionStore)
	}
	if request.SessionStore != nil && operation.Operation == "preferences_apply" {
		return accountPreferencesApplyStoreCall(r, d, request.Action, *request.SessionStore)
	}
	if request.SessionStore != nil && operation.Operation == "preferences_upload" {
		return accountPreferencesUploadStoreCall(r, d, request.Action, *request.SessionStore)
	}
	if request.SessionStore != nil && operation.Operation == "rename" {
		return accountRenameStoreCall(r.Ctx, d, request.Action, *request.SessionStore)
	}
	if request.SessionStore != nil && operation.Operation == "remove_avatar" {
		return accountRemoveAvatarStoreCall(r.Ctx, d, request.Action, *request.SessionStore)
	}
	if request.SessionStore != nil && operation.Operation == "status" {
		return accountStatusStoreCall(r.Ctx, d, request.Action, *request.SessionStore)
	}
	if request.SessionStore != nil && operation.Operation == "data_summary" {
		return accountDataSummaryStoreCall(r.Ctx, d, request.Action, *request.SessionStore)
	}
	if request.SessionStore != nil && operation.Operation == "session_revoke" {
		return accountSessionRevokeStoreCall(r, d, request.Action, *request.SessionStore)
	}
	if request.SessionStore != nil && operation.Operation == "data_delete" {
		return accountDataDeleteStoreCall(r, d, request.Action, *request.SessionStore)
	}
	if request.SessionStore != nil && operation.Operation == "data_export" {
		return accountDataExportStoreCall(r, d, request.Action, *request.SessionStore)
	}
	if request.SessionStore != nil && operation.Operation == "account_delete" {
		return accountDeleteStoreCall(r, d, request.Action, *request.SessionStore, true)
	}
	if request.SessionStore != nil && operation.Operation == "delete" {
		return accountDeleteStoreCall(r, d, request.Action, *request.SessionStore, false)
	}
	if request.SessionStore != nil && operation.Operation == "voice_delete" {
		return accountVoiceDeleteStoreCall(r, d, request.Action, *request.SessionStore)
	}
	if request.SessionStore != nil && (operation.Operation == "chat" || operation.Operation == "chat_models" || operation.Operation == "translate") {
		return accountSharedRequestStoreCall(r, d, request.Action, *request.SessionStore, operation.Operation)
	}
	if request.SessionStore != nil && operation.Operation == "request_code" {
		return accountRequestCodeStoreCall(r, d, request.Action, *request.SessionStore)
	}
	if request.SessionStore != nil && operation.Operation == "login" {
		return accountLoginStoreCall(r, d, request.Action, *request.SessionStore)
	}
	if request.SessionStore != nil && operation.Operation == "google_cancel" {
		return accountGoogleCancelStoreCall(r, d, request.Action, *request.SessionStore)
	}
	if request.SessionStore != nil && operation.Operation == "google_login" {
		return accountGoogleLoginStoreCall(r, d, request.Action, *request.SessionStore, c)
	}
	if request.SessionStore != nil && operation.Operation == "google_code_login" {
		return accountGoogleCodeLoginStoreCall(r, d, request.Action, *request.SessionStore)
	}
	if request.SessionStore != nil && operation.Operation == "google_token_login" {
		return accountGoogleTokenLoginStoreCall(r, d, request.Action, *request.SessionStore)
	}
	if request.SessionStore != nil && operation.Operation == "huawei_login" {
		return accountHuaweiLoginStoreCall(r, d, request.Action, *request.SessionStore)
	}
	if request.SessionStore != nil && operation.Operation == "huawei_challenge" {
		return accountHuaweiChallengeStoreCall(r, d, request.Action, *request.SessionStore)
	}
	if request.SessionStore != nil && operation.Operation == "apple_login" {
		return accountAppleLoginStoreCall(r, d, request.Action, *request.SessionStore)
	}
	if request.SessionStore != nil && operation.Operation == "apple_challenge" {
		return accountAppleChallengeStoreCall(r, d, request.Action, *request.SessionStore)
	}
	if request.SessionStore != nil && operation.Operation == "google_challenge" {
		return accountGoogleChallengeStoreCall(r, d, request.Action, *request.SessionStore)
	}
	if request.SessionStore != nil && operation.Operation == "apple_web_start" {
		return accountAppleWebStartStoreCall(r, d, request.Action, *request.SessionStore)
	}
	if request.SessionStore != nil && operation.Operation == "apple_web_login" {
		return accountAppleWebLoginStoreCall(r, d, request.Action, *request.SessionStore)
	}
	if request.SessionStore != nil && operation.Operation == "avatar" {
		return accountAvatarStoreCall(r.Ctx, d, request.Action, *request.SessionStore)
	}
	if request.SessionStore != nil && operation.Operation == "upload_avatar" {
		return accountUploadAvatarStoreCall(r.Ctx, d, request.Action, *request.SessionStore)
	}
	if request.SessionStore != nil && operation.Operation == "feedback" {
		return accountFeedbackStoreCall(r, d, request.Action, *request.SessionStore)
	}
	if request.SessionStore != nil && (operation.Operation == "diagnostics_state" || operation.Operation == "diagnostics_regenerate_token" || operation.Operation == "diagnostics_delete") {
		return accountDiagnosticsStoreCall(r, d, request.Action, *request.SessionStore)
	}
	if request.SessionStore != nil && operation.Operation == "diagnostics_upload" {
		return accountDiagnosticsUploadStoreCall(r, d, request.Action, *request.SessionStore)
	}
	if request.SessionStore != nil && (operation.Operation == "logout" || operation.Operation == "forget" || operation.Operation == "ensure_anonymous") {
		return accountSessionStoreCall(r, d, request.Action, *request.SessionStore, operation.Operation)
	}
	if request.SessionStore != nil && (operation.Operation == "qq_links" || operation.Operation == "qq_link_redeem" || operation.Operation == "qq_link_delete") {
		return accountQqStoreCall(r.Ctx, d, request.Action, *request.SessionStore, operation.Operation)
	}
	if d.Network == nil && request.Directory != nil && request.LegacyDirectory == nil && request.SessionStore == nil && operation.Operation == "typing_upload_status" {
		session := account.NewSession(nil, account.NewFileSessionStorage(*request.Directory, account.NativeLayout))
		return accountTypingUploadStatusCall(session, request.Action)
	}
	if d.Network == nil && request.Directory != nil && request.LegacyDirectory == nil && request.SessionStore == nil && operation.Operation == "typing_upload_set" {
		var action accountTypingUploadSetAction
		if sjson.Unmarshal(request.Action, &action) != nil || action.Operation != operation.Operation || action.Enabled == nil || !accountTypingUploadRequestValid(action.StatisticsDirectory, action.Day, action.Platform) {
			return Err(account.Invalid.Code(), nil)
		}
		return Err(account.Unavailable.Code(), nil)
	}
	if d.Network == nil && request.Directory != nil && request.LegacyDirectory == nil && request.SessionStore == nil && operation.Operation == "typing_upload" {
		var action accountTypingUploadAction
		if sjson.Unmarshal(request.Action, &action) != nil || action.Operation != operation.Operation || !accountTypingUploadRequestValid(action.StatisticsDirectory, action.Day, action.Platform) {
			return Err(account.Invalid.Code(), nil)
		}
		return Err(account.Unavailable.Code(), nil)
	}
	if d.Network == nil && request.Directory != nil && request.LegacyDirectory == nil && request.SessionStore == nil && operation.Operation == "preferences_put" {
		if _, _, err := parseAccountPreferencesPutAction(request.Action); err != nil {
			if err == account.Invalid {
				return Err(account.Invalid.Code(), nil)
			}
			return accountDetailedError(err)
		}
		return Err(account.Unavailable.Code(), nil)
	}
	if d.Network == nil && request.Directory != nil && request.SessionStore == nil && operation.Operation == "data_delete" {
		var action accountDataDeleteAction
		if sjson.Unmarshal(request.Action, &action) != nil || action.Operation != operation.Operation || !account.ValidDataSections(action.Sections) {
			return Err(account.Invalid.Code(), nil)
		}
		return Err(account.Unavailable.Code(), nil)
	}
	if d.Network == nil && request.Directory != nil && request.SessionStore == nil && operation.Operation == "data_summary" {
		var action accountDataSummaryAction
		if sjson.Unmarshal(request.Action, &action) != nil || action.Operation != operation.Operation {
			return Err(account.Invalid.Code(), nil)
		}
		return Err(account.Unavailable.Code(), nil)
	}
	if request.Directory != nil && request.SessionStore == nil && (operation.Operation == "status" || operation.Operation == "forget") {
		var action accountEmptyAction
		if sjson.Unmarshal(request.Action, &action) != nil || action.Operation != operation.Operation {
			return Err(account.Invalid.Code(), nil)
		}
		if request.LegacyDirectory != nil {
			account.AdoptLegacyAccountSession(*request.LegacyDirectory, *request.Directory)
		}
		if request.LegacyDirectory != nil || d.Network == nil {
			session := account.NewSession(nil, account.NewFileSessionStorage(*request.Directory, account.NativeLayout))
			return accountOperationCall(r.Ctx, session, operation.Operation, request.Action, nil)
		}
	}
	legacyProfile := request.Directory != nil && request.LegacyDirectory != nil && request.SessionStore == nil && operation.Operation == "profile"
	if legacyProfile {
		var action accountEmptyAction
		if sjson.Unmarshal(request.Action, &action) != nil || action.Operation != operation.Operation {
			return Err(account.Invalid.Code(), nil)
		}
		account.AdoptLegacyAccountSession(*request.LegacyDirectory, *request.Directory)
	}
	legacyProviders := request.Directory != nil && request.LegacyDirectory != nil && request.SessionStore == nil && operation.Operation == "providers"
	if legacyProviders {
		var action accountEmptyAction
		if sjson.Unmarshal(request.Action, &action) != nil || action.Operation != operation.Operation {
			return Err(account.Invalid.Code(), nil)
		}
		account.AdoptLegacyAccountSession(*request.LegacyDirectory, *request.Directory)
	}
	legacyPreferenceSchema := request.Directory != nil && request.LegacyDirectory != nil && request.SessionStore == nil && operation.Operation == "preferences_schema"
	if legacyPreferenceSchema {
		var action accountEmptyAction
		if sjson.Unmarshal(request.Action, &action) != nil || action.Operation != operation.Operation {
			return Err(account.Invalid.Code(), nil)
		}
		account.AdoptLegacyAccountSession(*request.LegacyDirectory, *request.Directory)
	}
	legacyPreferencesLoad := request.Directory != nil && request.LegacyDirectory != nil && request.SessionStore == nil && operation.Operation == "preferences_load"
	if legacyPreferencesLoad {
		var action accountEmptyAction
		if sjson.Unmarshal(request.Action, &action) != nil || action.Operation != operation.Operation {
			return Err(account.Invalid.Code(), nil)
		}
		account.AdoptLegacyAccountSession(*request.LegacyDirectory, *request.Directory)
	}
	legacyPreferencesUpload := request.Directory != nil && request.LegacyDirectory != nil && request.SessionStore == nil && operation.Operation == "preferences_upload"
	if legacyPreferencesUpload {
		var action accountPreferencesUploadAction
		if sjson.Unmarshal(request.Action, &action) != nil || action.Operation != operation.Operation {
			return Err(account.Invalid.Code(), nil)
		}
		account.AdoptLegacyAccountSession(*request.LegacyDirectory, *request.Directory)
	}

	legacyLogout := request.Directory != nil && request.LegacyDirectory != nil && request.SessionStore == nil && operation.Operation == "logout"
	if legacyLogout {
		var action accountLogoutAction
		if sjson.Unmarshal(request.Action, &action) != nil || action.Operation != operation.Operation || action.All == nil {
			return Err(account.Invalid.Code(), nil)
		}
		account.AdoptLegacyAccountSession(*request.LegacyDirectory, *request.Directory)
	}

	legacyDelete := request.Directory != nil && request.LegacyDirectory != nil && request.SessionStore == nil && operation.Operation == "delete"
	if legacyDelete {
		var action accountEmptyAction
		if sjson.Unmarshal(request.Action, &action) != nil || action.Operation != operation.Operation {
			return Err(account.Invalid.Code(), nil)
		}
		account.AdoptLegacyAccountSession(*request.LegacyDirectory, *request.Directory)
	}

	legacyAccountDelete := request.Directory != nil && request.LegacyDirectory != nil && request.SessionStore == nil && operation.Operation == "account_delete"
	if legacyAccountDelete {
		var action accountEmptyAction
		if sjson.Unmarshal(request.Action, &action) != nil || action.Operation != operation.Operation {
			return Err(account.Invalid.Code(), nil)
		}
		account.AdoptLegacyAccountSession(*request.LegacyDirectory, *request.Directory)
	}

	legacyDataDelete := request.Directory != nil && request.LegacyDirectory != nil && request.SessionStore == nil && operation.Operation == "data_delete"
	if legacyDataDelete {
		var action accountDataDeleteAction
		if sjson.Unmarshal(request.Action, &action) != nil || action.Operation != operation.Operation || !account.ValidDataSections(action.Sections) {
			return Err(account.Invalid.Code(), nil)
		}
		account.AdoptLegacyAccountSession(*request.LegacyDirectory, *request.Directory)
	}

	legacyDataSummary := request.Directory != nil && request.LegacyDirectory != nil && request.SessionStore == nil && operation.Operation == "data_summary"
	if legacyDataSummary {
		var action accountDataSummaryAction
		if sjson.Unmarshal(request.Action, &action) != nil || action.Operation != operation.Operation {
			return Err(account.Invalid.Code(), nil)
		}
		account.AdoptLegacyAccountSession(*request.LegacyDirectory, *request.Directory)
	}

	legacyRename := request.Directory != nil && request.LegacyDirectory != nil && request.SessionStore == nil && operation.Operation == "rename"
	if legacyRename {
		var action accountRenameAction
		if sjson.Unmarshal(request.Action, &action) != nil || action.Operation != operation.Operation {
			return Err(account.Invalid.Code(), nil)
		}
		account.AdoptLegacyAccountSession(*request.LegacyDirectory, *request.Directory)
	}

	legacyRemoveAvatar := request.Directory != nil && request.LegacyDirectory != nil && request.SessionStore == nil && operation.Operation == "remove_avatar"
	if legacyRemoveAvatar {
		var action accountEmptyAction
		if sjson.Unmarshal(request.Action, &action) != nil || action.Operation != operation.Operation {
			return Err(account.Invalid.Code(), nil)
		}
		account.AdoptLegacyAccountSession(*request.LegacyDirectory, *request.Directory)
	}

	legacyGoogleCancel := request.Directory != nil && request.LegacyDirectory != nil && request.SessionStore == nil && operation.Operation == "google_cancel"
	if legacyGoogleCancel {
		var action accountEmptyAction
		if sjson.Unmarshal(request.Action, &action) != nil || action.Operation != operation.Operation {
			return Err(account.Invalid.Code(), nil)
		}
		account.AdoptLegacyAccountSession(*request.LegacyDirectory, *request.Directory)
	}

	legacyGoogleLogin := request.Directory != nil && request.LegacyDirectory != nil && request.SessionStore == nil && operation.Operation == "google_login"
	if legacyGoogleLogin {
		var action accountEmptyAction
		if sjson.Unmarshal(request.Action, &action) != nil || action.Operation != operation.Operation {
			return Err(account.Invalid.Code(), nil)
		}
		account.AdoptLegacyAccountSession(*request.LegacyDirectory, *request.Directory)
	}

	legacyAppleChallenge := request.Directory != nil && request.LegacyDirectory != nil && request.SessionStore == nil && operation.Operation == "apple_challenge"
	if legacyAppleChallenge {
		var action accountEmptyAction
		if sjson.Unmarshal(request.Action, &action) != nil || action.Operation != operation.Operation {
			return Err(account.Invalid.Code(), nil)
		}
		account.AdoptLegacyAccountSession(*request.LegacyDirectory, *request.Directory)
	}

	legacyGoogleChallenge := request.Directory != nil && request.LegacyDirectory != nil && request.SessionStore == nil && operation.Operation == "google_challenge"
	if legacyGoogleChallenge {
		var action accountGoogleChallengeAction
		if sjson.Unmarshal(request.Action, &action) != nil || action.Operation != operation.Operation {
			return Err(account.Invalid.Code(), nil)
		}
		account.AdoptLegacyAccountSession(*request.LegacyDirectory, *request.Directory)
	}

	legacyGoogleCodeLogin := request.Directory != nil && request.LegacyDirectory != nil && request.SessionStore == nil && operation.Operation == "google_code_login"
	if legacyGoogleCodeLogin {
		var action accountLoginAction
		if sjson.Unmarshal(request.Action, &action) != nil || action.Operation != operation.Operation {
			return Err(account.Invalid.Code(), nil)
		}
		account.AdoptLegacyAccountSession(*request.LegacyDirectory, *request.Directory)
	}

	legacyGoogleTokenLogin := request.Directory != nil && request.LegacyDirectory != nil && request.SessionStore == nil && operation.Operation == "google_token_login"
	if legacyGoogleTokenLogin {
		var action accountGoogleTokenLoginAction
		if sjson.Unmarshal(request.Action, &action) != nil || action.Operation != operation.Operation {
			return Err(account.Invalid.Code(), nil)
		}
		account.AdoptLegacyAccountSession(*request.LegacyDirectory, *request.Directory)
	}

	legacyHuaweiChallenge := request.Directory != nil && request.LegacyDirectory != nil && request.SessionStore == nil && operation.Operation == "huawei_challenge"
	if legacyHuaweiChallenge {
		var action accountEmptyAction
		if sjson.Unmarshal(request.Action, &action) != nil || action.Operation != operation.Operation {
			return Err(account.Invalid.Code(), nil)
		}
		account.AdoptLegacyAccountSession(*request.LegacyDirectory, *request.Directory)
	}

	legacyHuaweiLogin := request.Directory != nil && request.LegacyDirectory != nil && request.SessionStore == nil && operation.Operation == "huawei_login"
	if legacyHuaweiLogin {
		var action accountHuaweiLoginAction
		if sjson.Unmarshal(request.Action, &action) != nil || action.Operation != operation.Operation {
			return Err(account.Invalid.Code(), nil)
		}
		account.AdoptLegacyAccountSession(*request.LegacyDirectory, *request.Directory)
	}

	legacyAppleLogin := request.Directory != nil && request.LegacyDirectory != nil && request.SessionStore == nil && operation.Operation == "apple_login"
	if legacyAppleLogin {
		var action accountAppleLoginAction
		if sjson.Unmarshal(request.Action, &action) != nil || action.Operation != operation.Operation {
			return Err(account.Invalid.Code(), nil)
		}
		account.AdoptLegacyAccountSession(*request.LegacyDirectory, *request.Directory)
	}

	legacyRequestCode := request.Directory != nil && request.LegacyDirectory != nil && request.SessionStore == nil && operation.Operation == "request_code"
	if legacyRequestCode {
		var action accountRequestCodeAction
		if sjson.Unmarshal(request.Action, &action) != nil || action.Operation != operation.Operation {
			return Err(account.Invalid.Code(), nil)
		}
		account.AdoptLegacyAccountSession(*request.LegacyDirectory, *request.Directory)
	}

	legacyLogin := request.Directory != nil && request.LegacyDirectory != nil && request.SessionStore == nil && operation.Operation == "login"
	if legacyLogin {
		var action accountLoginAction
		if sjson.Unmarshal(request.Action, &action) != nil || action.Operation != operation.Operation {
			return Err(account.Invalid.Code(), nil)
		}
		account.AdoptLegacyAccountSession(*request.LegacyDirectory, *request.Directory)
	}

	legacyAppleWebStart := request.Directory != nil && request.LegacyDirectory != nil && request.SessionStore == nil && operation.Operation == "apple_web_start"
	if legacyAppleWebStart {
		var action accountAppleWebStartAction
		if sjson.Unmarshal(request.Action, &action) != nil || action.Operation != operation.Operation {
			return Err(account.Invalid.Code(), nil)
		}
		account.AdoptLegacyAccountSession(*request.LegacyDirectory, *request.Directory)
	}

	legacyAppleWebLogin := request.Directory != nil && request.LegacyDirectory != nil && request.SessionStore == nil && operation.Operation == "apple_web_login"
	if legacyAppleWebLogin {
		var action accountAppleWebLoginAction
		if sjson.Unmarshal(request.Action, &action) != nil || action.Operation != operation.Operation {
			return Err(account.Invalid.Code(), nil)
		}
		account.AdoptLegacyAccountSession(*request.LegacyDirectory, *request.Directory)
	}

	legacyAvatar := request.Directory != nil && request.LegacyDirectory != nil && request.SessionStore == nil && operation.Operation == "avatar"
	if legacyAvatar {
		var action accountEmptyAction
		if sjson.Unmarshal(request.Action, &action) != nil || action.Operation != operation.Operation {
			return Err(account.Invalid.Code(), nil)
		}
		account.AdoptLegacyAccountSession(*request.LegacyDirectory, *request.Directory)
	}

	legacyUploadAvatar := request.Directory != nil && request.LegacyDirectory != nil && request.SessionStore == nil && operation.Operation == "upload_avatar"
	if legacyUploadAvatar {
		var action accountAvatarUploadAction
		if sjson.Unmarshal(request.Action, &action) != nil || action.Operation != operation.Operation {
			return Err(account.Invalid.Code(), nil)
		}
		account.AdoptLegacyAccountSession(*request.LegacyDirectory, *request.Directory)
	}

	legacySessionsList := request.Directory != nil && request.LegacyDirectory != nil && request.SessionStore == nil && operation.Operation == "sessions_list"
	if legacySessionsList {
		var action accountSessionsListAction
		if sjson.Unmarshal(request.Action, &action) != nil || action.Operation != operation.Operation {
			return Err(account.Invalid.Code(), nil)
		}
		account.AdoptLegacyAccountSession(*request.LegacyDirectory, *request.Directory)
	}

	legacySessionRevoke := request.Directory != nil && request.LegacyDirectory != nil && request.SessionStore == nil && operation.Operation == "session_revoke"
	if legacySessionRevoke {
		var action accountSessionRevokeAction
		if sjson.Unmarshal(request.Action, &action) != nil || action.Operation != operation.Operation || !account.ValidDeviceSessionID(action.ID) {
			return Err(account.Invalid.Code(), nil)
		}
		account.AdoptLegacyAccountSession(*request.LegacyDirectory, *request.Directory)
	}

	legacyQqLinks := request.Directory != nil && request.LegacyDirectory != nil && request.SessionStore == nil && operation.Operation == "qq_links"
	if legacyQqLinks {
		var action accountQqLinksAction
		if sjson.Unmarshal(request.Action, &action) != nil || action.Operation != operation.Operation {
			return Err(account.Invalid.Code(), nil)
		}
		account.AdoptLegacyAccountSession(*request.LegacyDirectory, *request.Directory)
	}

	legacyQqLinkRedeem := request.Directory != nil && request.LegacyDirectory != nil && request.SessionStore == nil && operation.Operation == "qq_link_redeem"
	if legacyQqLinkRedeem {
		var action accountQqLinkRedeemAction
		if sjson.Unmarshal(request.Action, &action) != nil || action.Operation != operation.Operation || !account.ValidQqLinkCode(account.NormalizeQqLinkCode(action.Code)) {
			return Err(account.Invalid.Code(), nil)
		}
		account.AdoptLegacyAccountSession(*request.LegacyDirectory, *request.Directory)
	}

	legacyQqLinkDelete := request.Directory != nil && request.LegacyDirectory != nil && request.SessionStore == nil && operation.Operation == "qq_link_delete"
	if legacyQqLinkDelete {
		var action accountQqLinkDeleteAction
		if sjson.Unmarshal(request.Action, &action) != nil || action.Operation != operation.Operation || !account.ValidQqLinkID(action.ID) {
			return Err(account.Invalid.Code(), nil)
		}
		account.AdoptLegacyAccountSession(*request.LegacyDirectory, *request.Directory)
	}

	legacyDownloadLink := request.Directory != nil && request.LegacyDirectory != nil && request.SessionStore == nil && operation.Operation == "download_link"
	if legacyDownloadLink {
		var action accountDownloadLinkAction
		if sjson.Unmarshal(request.Action, &action) != nil || action.Operation != operation.Operation || !account.ValidDownloadLinkPlatform(action.Platform) {
			return Err(account.Invalid.Code(), nil)
		}
		account.AdoptLegacyAccountSession(*request.LegacyDirectory, *request.Directory)
	}

	legacyPhrasesLoad := request.Directory != nil && request.LegacyDirectory != nil && request.SessionStore == nil && operation.Operation == "phrases_load"
	if legacyPhrasesLoad {
		var action accountPhrasesLoadAction
		if sjson.Unmarshal(request.Action, &action) != nil || action.Operation != operation.Operation {
			return Err(account.Invalid.Code(), nil)
		}
		account.AdoptLegacyAccountSession(*request.LegacyDirectory, *request.Directory)
	}

	legacyPhrasesSave := request.Directory != nil && request.LegacyDirectory != nil && request.SessionStore == nil && operation.Operation == "phrases_save"
	if legacyPhrasesSave {
		var action accountPhrasesSaveAction
		if sjson.Unmarshal(request.Action, &action) != nil || action.Operation != operation.Operation || action.Revision < 0 || action.Phrases == nil || !account.ValidPhrases(*action.Phrases) {
			return Err(account.Invalid.Code(), nil)
		}
		account.AdoptLegacyAccountSession(*request.LegacyDirectory, *request.Directory)
	}

	legacyTypingUploadStatus := request.Directory != nil && request.LegacyDirectory != nil && request.SessionStore == nil && operation.Operation == "typing_upload_status"
	if legacyTypingUploadStatus {
		var action accountTypingUploadStatusAction
		if sjson.Unmarshal(request.Action, &action) != nil || action.Operation != operation.Operation || len(action.StatisticsDirectory) > typingStatisticsDirectoryLimit || !pathtrust.IsAbs(action.StatisticsDirectory) {
			return Err(account.Invalid.Code(), nil)
		}
		account.AdoptLegacyAccountSession(*request.LegacyDirectory, *request.Directory)
	}

	legacyTypingUploadSet := request.Directory != nil && request.LegacyDirectory != nil && request.SessionStore == nil && operation.Operation == "typing_upload_set"
	if legacyTypingUploadSet {
		var action accountTypingUploadSetAction
		if sjson.Unmarshal(request.Action, &action) != nil || action.Operation != operation.Operation || action.Enabled == nil || !accountTypingUploadRequestValid(action.StatisticsDirectory, action.Day, action.Platform) {
			return Err(account.Invalid.Code(), nil)
		}
		account.AdoptLegacyAccountSession(*request.LegacyDirectory, *request.Directory)
	}

	legacyTypingUpload := request.Directory != nil && request.LegacyDirectory != nil && request.SessionStore == nil && operation.Operation == "typing_upload"
	if legacyTypingUpload {
		var action accountTypingUploadAction
		if sjson.Unmarshal(request.Action, &action) != nil || action.Operation != operation.Operation || !accountTypingUploadRequestValid(action.StatisticsDirectory, action.Day, action.Platform) {
			return Err(account.Invalid.Code(), nil)
		}
		account.AdoptLegacyAccountSession(*request.LegacyDirectory, *request.Directory)
	}

	if d.Network == nil && request.Directory != nil && request.SessionStore == nil && (operation.Operation == "phrases_load" || operation.Operation == "phrases_save") {
		if !accountPhrasesActionValid(operation.Operation, request.Action) {
			return Err(account.Invalid.Code(), nil)
		}
		return Err(account.Unavailable.Code(), nil)
	}
	if d.Network == nil && request.Directory != nil && request.SessionStore == nil && operation.Operation == "download_link" {
		var action accountDownloadLinkAction
		if sjson.Unmarshal(request.Action, &action) != nil || action.Operation != operation.Operation || !account.ValidDownloadLinkPlatform(action.Platform) {
			return Err(account.Invalid.Code(), nil)
		}
		return Err(account.Unavailable.Code(), nil)
	}
	if d.Network == nil && request.Directory != nil && request.SessionStore == nil && (operation.Operation == "qq_links" || operation.Operation == "qq_link_redeem" || operation.Operation == "qq_link_delete") {
		if !accountQqActionValid(operation.Operation, request.Action) {
			return Err(account.Invalid.Code(), nil)
		}
		return Err(account.Unavailable.Code(), nil)
	}
	if d.Network == nil && request.Directory != nil && request.SessionStore == nil && operation.Operation == "preferences_schema" {
		var action accountEmptyAction
		if sjson.Unmarshal(request.Action, &action) != nil || action.Operation != operation.Operation {
			return Err(account.Invalid.Code(), nil)
		}
		return Err(account.Unavailable.Code(), nil)
	}
	if d.Network == nil && request.Directory != nil && request.SessionStore == nil && (operation.Operation == "sessions_list" || operation.Operation == "session_revoke") {
		if !accountDevicesActionValid(operation.Operation, request.Action) {
			return Err(account.Invalid.Code(), nil)
		}
		return Err(account.Unavailable.Code(), nil)
	}
	if d.Network == nil && request.Directory != nil && request.SessionStore == nil && operation.Operation == "profile" {
		var action accountEmptyAction
		if sjson.Unmarshal(request.Action, &action) != nil || action.Operation != operation.Operation {
			return Err(account.Invalid.Code(), nil)
		}
		return Err(account.Unavailable.Code(), nil)
	}
	if d.Network == nil && request.Directory != nil && request.SessionStore == nil && operation.Operation == "preferences_load" {
		var action accountEmptyAction
		if sjson.Unmarshal(request.Action, &action) != nil || action.Operation != operation.Operation {
			return Err(account.Invalid.Code(), nil)
		}
		return Err(account.Unavailable.Code(), nil)
	}
	if d.Network == nil && request.Directory != nil && request.SessionStore == nil && operation.Operation == "providers" {
		var action accountEmptyAction
		if sjson.Unmarshal(request.Action, &action) != nil || action.Operation != operation.Operation {
			return Err(account.Invalid.Code(), nil)
		}
		return Err(account.Unavailable.Code(), nil)
	}
	if d.Network == nil && request.Directory != nil && request.SessionStore == nil && operation.Operation == "avatar" {
		var action accountEmptyAction
		if sjson.Unmarshal(request.Action, &action) != nil || action.Operation != operation.Operation {
			return Err(account.Invalid.Code(), nil)
		}
		return Err(account.Unavailable.Code(), nil)
	}
	if d.Network == nil && request.Directory != nil && request.SessionStore == nil && operation.Operation == "rename" {
		var action accountRenameAction
		if sjson.Unmarshal(request.Action, &action) != nil || action.Operation != operation.Operation {
			return Err(account.Invalid.Code(), nil)
		}
		return Err(account.Unavailable.Code(), nil)
	}
	if d.Network == nil && request.Directory != nil && request.SessionStore == nil && operation.Operation == "remove_avatar" {
		var action accountEmptyAction
		if sjson.Unmarshal(request.Action, &action) != nil || action.Operation != operation.Operation {
			return Err(account.Invalid.Code(), nil)
		}
		return Err(account.Unavailable.Code(), nil)
	}
	if d.Network == nil && request.Directory != nil && request.SessionStore == nil && operation.Operation == "preferences_upload" {
		var action accountPreferencesUploadAction
		if sjson.Unmarshal(request.Action, &action) != nil || action.Operation != operation.Operation || !accountPreferencesDirectoryValid(action.PreferencesDirectory) {
			return Err(account.Invalid.Code(), nil)
		}
		return Err(account.Unavailable.Code(), nil)
	}
	if d.Network == nil && request.Directory != nil && request.SessionStore == nil && operation.Operation == "preferences_apply" {
		var action accountPreferencesApplyAction
		if sjson.Unmarshal(request.Action, &action) != nil || action.Operation != operation.Operation || !accountPreferencesDirectoryValid(action.PreferencesDirectory) {
			return Err(account.Invalid.Code(), nil)
		}
		return Err(account.Unavailable.Code(), nil)
	}

	if operation.Operation == "session_adopt" {
		if request.Directory == nil || request.SessionStore != nil || request.LegacyDirectory != nil {
			return Err(account.Invalid.Code(), nil)
		}
		return accountSessionAdoptCall(r.Ctx, *request.Directory, request.Action)
	}
	if request.SessionStore != nil || request.Directory == nil || request.LegacyDirectory != nil && !legacyFeedback && !legacyVoiceContribution && !legacyProfile && !legacyProviders && !legacyPreferenceSchema && !legacyPreferencesLoad && !legacyPreferencesUpload && !legacyLogout && !legacyDelete && !legacyAccountDelete && !legacyDataDelete && !legacyDataSummary && !legacyRename && !legacyRemoveAvatar && !legacyGoogleCancel && !legacyGoogleLogin && !legacyAppleChallenge && !legacyGoogleChallenge && !legacyGoogleCodeLogin && !legacyGoogleTokenLogin && !legacyHuaweiChallenge && !legacyHuaweiLogin && !legacyAppleLogin && !legacyRequestCode && !legacyLogin && !legacyAppleWebStart && !legacyAppleWebLogin && !legacyAvatar && !legacyUploadAvatar && !legacySessionsList && !legacySessionRevoke && !legacyQqLinks && !legacyQqLinkRedeem && !legacyQqLinkDelete && !legacyDownloadLink && !legacyPhrasesLoad && !legacyPhrasesSave && !legacyTypingUploadStatus && !legacyTypingUploadSet && !legacyTypingUpload || d.Network == nil {
		return accountRust(r, d.Rust)
	}
	if operation.Operation != "status" && operation.Operation != "providers" && operation.Operation != "profile" && operation.Operation != "request_code" && operation.Operation != "login" && operation.Operation != "logout" && operation.Operation != "delete" && operation.Operation != "account_delete" && operation.Operation != "data_delete" && operation.Operation != "data_summary" && operation.Operation != "forget" && operation.Operation != "preferences_schema" && operation.Operation != "preferences_load" && operation.Operation != "preferences_upload" && operation.Operation != "rename" && operation.Operation != "remove_avatar" && operation.Operation != "avatar" && operation.Operation != "upload_avatar" && operation.Operation != "apple_challenge" && operation.Operation != "apple_login" && operation.Operation != "apple_web_start" && operation.Operation != "apple_web_login" && operation.Operation != "google_challenge" && operation.Operation != "google_code_login" && operation.Operation != "google_token_login" && operation.Operation != "google_cancel" && operation.Operation != "google_login" && operation.Operation != "huawei_challenge" && operation.Operation != "huawei_login" && operation.Operation != "typing_upload_status" && operation.Operation != "typing_upload_set" && operation.Operation != "typing_upload" && operation.Operation != "qq_links" && operation.Operation != "qq_link_redeem" && operation.Operation != "qq_link_delete" && operation.Operation != "download_link" && operation.Operation != "phrases_load" && operation.Operation != "phrases_save" && operation.Operation != "sessions_list" && operation.Operation != "session_revoke" {
		if operation.Operation == "session_adopt" {
			return accountRust(r, d.Rust)
		}
		return Err(account.Invalid.Code(), nil)
	}
	api, err := newAccountClient(d.Network, request.ClientAgent)
	if err != nil {
		return Err(accountAccessTokenError(err), nil)
	}
	defer api.Close()
	session := account.NewSession(api, account.NewFileSessionStorage(*request.Directory, account.NativeLayout))
	var openBrowser func(string) error
	if c != nil {
		openBrowser = func(url string) error {
			_, err := c.HostCall(r.Ctx, "open_url", map[string]string{"url": url}, 0)
			return err
		}
	}
	if operation.Operation == "delete" || operation.Operation == "account_delete" {
		var action accountEmptyAction
		if sjson.Unmarshal(request.Action, &action) != nil || action.Operation != operation.Operation {
			return Err(account.Invalid.Code(), nil)
		}
		if operation.Operation == "delete" {
			if err := session.DeleteAccount(r.Ctx); err != nil {
				return Err(accountAccessTokenError(err), nil)
			}
		} else if err := session.DeleteAccountDetailed(r.Ctx); err != nil {
			return accountDetailedError(err)
		}
		anonymous := account.NewSession(api, account.NewAnonymousSessionStorage(*request.Directory))
		voiceErr := anonymous.DeleteAnonymousVoiceSamples(r.Ctx, account.AnonymousIdentityInDirectory(*request.Directory))
		return OK(map[string]any{"voice_samples": accountVoiceSamplesResult(voiceErr)})
	}
	if operation.Operation == "data_delete" {
		var action accountDataDeleteAction
		if sjson.Unmarshal(request.Action, &action) != nil || action.Operation != operation.Operation || !account.ValidDataSections(action.Sections) {
			return Err(account.Invalid.Code(), nil)
		}
		if err := session.DataDelete(r.Ctx, action.Sections); err != nil {
			return accountDetailedError(err)
		}
		if !containsDataSection(action.Sections, "voice") {
			return OK(nil)
		}
		anonymous := account.NewSession(api, account.NewAnonymousSessionStorage(*request.Directory))
		voiceErr := anonymous.DeleteAnonymousVoiceSamples(r.Ctx, account.AnonymousIdentityInDirectory(*request.Directory))
		return OK(map[string]any{"voice_samples": accountVoiceSamplesResult(voiceErr)})
	}
	if operation.Operation == "data_summary" {
		var action accountDataSummaryAction
		if sjson.Unmarshal(request.Action, &action) != nil || action.Operation != operation.Operation {
			return Err(account.Invalid.Code(), nil)
		}
		summary, err := session.DataSummary(r.Ctx)
		if err != nil {
			return accountDetailedError(err)
		}
		anonymousVoice := "unknown"
		anonymous := account.NewSession(api, account.NewAnonymousSessionStorage(*request.Directory))
		if user, statusErr := anonymous.Status(); statusErr != nil {
			anonymousVoice = "unknown"
		} else if user == nil {
			saved, identityErr := account.AnonymousIdentityInDirectory(*request.Directory).Saved()
			if identityErr == nil && saved == nil {
				anonymousVoice = "none"
			}
		} else if anonymousSummary, summaryErr := anonymous.DataSummary(r.Ctx); summaryErr == nil {
			mergeAnonymousVoice(&summary, anonymousSummary)
			anonymousVoice = "included"
		}
		return OK(map[string]any{"bytes": summary.Bytes, "sections": summary.Sections, "anonymous_voice": anonymousVoice})
	}
	return accountOperationCall(r.Ctx, session, operation.Operation, request.Action, openBrowser)
}

func accountOperationCall(ctx context.Context, session *account.Session, operation string, raw []byte, openBrowser func(string) error) []byte {
	switch operation {
	case "typing_upload_status":
		return accountTypingUploadStatusCall(session, raw)
	case "typing_upload_set":
		return accountTypingUploadSetCall(ctx, session, raw)
	case "typing_upload":
		return accountTypingUploadCall(ctx, session, raw)
	case "qq_links":
		return accountQqLinksCall(ctx, session, raw)
	case "qq_link_redeem":
		return accountQqLinkRedeemCall(ctx, session, raw)
	case "qq_link_delete":
		return accountQqLinkDeleteCall(ctx, session, raw)
	case "download_link":
		return accountDownloadLinkCall(ctx, session, raw)
	case "phrases_load":
		return accountPhrasesLoadCall(ctx, session, raw)
	case "phrases_save":
		return accountPhrasesSaveCall(ctx, session, raw)
	case "sessions_list":
		return accountSessionsListCall(ctx, session, raw)
	case "session_revoke":
		return accountSessionRevokeCall(ctx, session, raw)
	case "status":
		var action accountEmptyAction
		if sjson.Unmarshal(raw, &action) != nil || action.Operation != operation {
			return Err(account.Invalid.Code(), nil)
		}
		user, err := session.Status()
		if err != nil {
			return Err(accountAccessTokenError(err), nil)
		}
		return OK(account.StatusForPage(user))
	case "providers":
		var action accountEmptyAction
		if sjson.Unmarshal(raw, &action) != nil || action.Operation != operation {
			return Err(account.Invalid.Code(), nil)
		}
		providers, err := session.Providers(ctx)
		if err != nil {
			return Err(accountAccessTokenError(err), nil)
		}
		return OK(account.ProvidersForPage(providers))
	case "profile":
		var action accountEmptyAction
		if sjson.Unmarshal(raw, &action) != nil || action.Operation != operation {
			return Err(account.Invalid.Code(), nil)
		}
		profile, err := session.Profile(ctx)
		if err != nil {
			return Err(accountAccessTokenError(err), nil)
		}
		return OK(account.ProfileForPage(profile))
	case "preferences_schema":
		var action accountEmptyAction
		if sjson.Unmarshal(raw, &action) != nil || action.Operation != operation {
			return Err(account.Invalid.Code(), nil)
		}
		schema, err := session.PreferenceSchema(ctx)
		if err != nil {
			return Err(accountAccessTokenError(err), nil)
		}
		return OK(account.PreferenceSchemaForPage(schema))
	case "preferences_load":
		var action accountEmptyAction
		if sjson.Unmarshal(raw, &action) != nil || action.Operation != operation {
			return Err(account.Invalid.Code(), nil)
		}
		preferences, err := session.Preferences(ctx)
		if err != nil {
			return Err(accountAccessTokenError(err), nil)
		}
		return OK(preferences)
	case "preferences_upload":
		var action accountPreferencesUploadAction
		if sjson.Unmarshal(raw, &action) != nil || action.Operation != operation || !accountPreferencesDirectoryValid(action.PreferencesDirectory) {
			return Err(account.Invalid.Code(), nil)
		}
		store := prefs.NewPreferencesStore(action.PreferencesDirectory)
		preferences, err := session.UploadDesktopSettings(ctx, store, store.Edition())
		if err != nil {
			return Err(accountPreferencesErrorCode(err), nil)
		}
		return OK(preferences)
	case "request_code":
		var action accountRequestCodeAction
		if sjson.Unmarshal(raw, &action) != nil || action.Operation != operation {
			return Err(account.Invalid.Code(), nil)
		}
		if action.Purpose == "link" {
			challenge, err := session.LinkRequestCode(ctx, action.Provider, action.Target)
			if err != nil {
				return Err(accountAccessTokenError(err), nil)
			}
			return OK(account.ChallengeForPage(challenge))
		}
		if action.Purpose != "" && action.Purpose != "login" {
			return Err(account.Invalid.Code(), nil)
		}
		challenge, err := session.RequestCode(ctx, action.Provider, action.Target)
		if err != nil {
			return Err(accountAccessTokenError(err), nil)
		}
		return OK(account.ChallengeForPage(challenge))
	case "login":
		var action accountLoginAction
		if sjson.Unmarshal(raw, &action) != nil || action.Operation != operation {
			return Err(account.Invalid.Code(), nil)
		}
		if action.Purpose == "link" {
			user, err := session.LinkEmail(ctx, action.ChallengeID, action.Code)
			if err != nil {
				return Err(accountAccessTokenError(err), nil)
			}
			return OK(account.StatusForPage(&user))
		}
		if action.Purpose != "" && action.Purpose != "login" {
			return Err(account.Invalid.Code(), nil)
		}
		user, err := session.SignIn(ctx, action.ChallengeID, action.Code)
		if err != nil {
			return Err(accountAccessTokenError(err), nil)
		}
		return OK(account.StatusForPage(&user))
	case "apple_login":
		var action accountAppleLoginAction
		if sjson.Unmarshal(raw, &action) != nil || action.Operation != operation {
			return Err(account.Invalid.Code(), nil)
		}
		user, err := session.SignInApple(ctx, action.ChallengeID, action.IdentityToken)
		if err != nil {
			return Err(accountAccessTokenError(err), nil)
		}
		return OK(account.StatusForPage(&user))
	case "apple_web_start":
		var action accountAppleWebStartAction
		if sjson.Unmarshal(raw, &action) != nil || action.Operation != operation {
			return Err(account.Invalid.Code(), nil)
		}
		if action.Purpose == "link" {
			started, err := session.LinkAppleWebStart(ctx, action.App)
			if err != nil {
				return Err(accountAccessTokenError(err), nil)
			}
			return OK(map[string]any{"authorizationUrl": started.AuthorizationURL, "expiresIn": started.ExpiresIn, "codeVerifier": started.CodeVerifier})
		}
		if action.Purpose != "" && action.Purpose != "login" {
			return Err(account.Invalid.Code(), nil)
		}
		started, err := session.AppleWebStart(ctx, action.App)
		if err != nil {
			return Err(accountAccessTokenError(err), nil)
		}
		return OK(map[string]any{"authorizationUrl": started.AuthorizationURL, "expiresIn": started.ExpiresIn, "codeVerifier": started.CodeVerifier})
	case "apple_web_login":
		var action accountAppleWebLoginAction
		if sjson.Unmarshal(raw, &action) != nil || action.Operation != operation {
			return Err(account.Invalid.Code(), nil)
		}
		if action.Purpose == "link" {
			user, err := session.LinkAppleWeb(ctx, action.Grant, action.CodeVerifier)
			if err != nil {
				return Err(accountAccessTokenError(err), nil)
			}
			return OK(account.StatusForPage(&user))
		}
		if action.Purpose != "" && action.Purpose != "login" {
			return Err(account.Invalid.Code(), nil)
		}
		user, err := session.SignInAppleWeb(ctx, action.Grant, action.CodeVerifier)
		if err != nil {
			return Err(accountAccessTokenError(err), nil)
		}
		return OK(account.StatusForPage(&user))
	case "google_code_login":
		var action accountLoginAction
		if sjson.Unmarshal(raw, &action) != nil || action.Operation != operation || action.Purpose != "" {
			return Err(account.Invalid.Code(), nil)
		}
		user, err := session.SignInGoogle(ctx, action.ChallengeID, action.Code)
		if err != nil {
			return Err(accountAccessTokenError(err), nil)
		}
		return OK(account.StatusForPage(&user))
	case "google_token_login":
		var action accountGoogleTokenLoginAction
		if sjson.Unmarshal(raw, &action) != nil || action.Operation != operation {
			return Err(account.Invalid.Code(), nil)
		}
		if action.Purpose == "link" {
			user, err := session.LinkGoogleIDToken(ctx, action.ChallengeID, action.IDToken)
			if err != nil {
				return Err(accountAccessTokenError(err), nil)
			}
			return OK(account.StatusForPage(&user))
		}
		if action.Purpose != "" && action.Purpose != "login" {
			return Err(account.Invalid.Code(), nil)
		}
		user, err := session.SignInGoogleIDToken(ctx, action.ChallengeID, action.IDToken)
		if err != nil {
			return Err(accountAccessTokenError(err), nil)
		}
		return OK(account.StatusForPage(&user))
	case "huawei_challenge":
		var action accountEmptyAction
		if sjson.Unmarshal(raw, &action) != nil || action.Operation != operation {
			return Err(account.Invalid.Code(), nil)
		}
		challenge, err := session.HuaweiChallenge(ctx)
		if err != nil {
			return Err(accountAccessTokenError(err), nil)
		}
		return OK(map[string]any{"challengeId": challenge.ChallengeID, "expiresIn": challenge.ExpiresIn, "nonce": challenge.Nonce})
	case "huawei_login":
		var action accountHuaweiLoginAction
		if sjson.Unmarshal(raw, &action) != nil || action.Operation != operation {
			return Err(account.Invalid.Code(), nil)
		}
		user, err := session.SignInHuaweiIDToken(ctx, action.ChallengeID, action.IDToken)
		if err != nil {
			return Err(accountAccessTokenError(err), nil)
		}
		return OK(account.StatusForPage(&user))
	case "logout":
		var action accountLogoutAction
		if sjson.Unmarshal(raw, &action) != nil || action.Operation != operation || action.All == nil {
			return Err(account.Invalid.Code(), nil)
		}
		if err := session.Logout(ctx, *action.All); err != nil {
			return Err(accountAccessTokenError(err), nil)
		}
		return OK(nil)
	case "forget":
		var action accountEmptyAction
		if sjson.Unmarshal(raw, &action) != nil || action.Operation != operation {
			return Err(account.Invalid.Code(), nil)
		}
		if err := session.Forget(ctx); err != nil {
			return Err(accountAccessTokenError(err), nil)
		}
		return OK(nil)
	case "rename":
		var action accountRenameAction
		if sjson.Unmarshal(raw, &action) != nil || action.Operation != operation {
			return Err(account.Invalid.Code(), nil)
		}
		profile, err := session.Rename(ctx, action.DisplayName)
		if err != nil {
			return Err(accountAccessTokenError(err), nil)
		}
		return OK(account.ProfileForPage(profile))
	case "remove_avatar":
		var action accountEmptyAction
		if sjson.Unmarshal(raw, &action) != nil || action.Operation != operation {
			return Err(account.Invalid.Code(), nil)
		}
		profile, err := session.RemoveAvatar(ctx)
		if err != nil {
			return Err(accountAccessTokenError(err), nil)
		}
		return OK(account.ProfileForPage(profile))
	case "avatar":
		var action accountEmptyAction
		if sjson.Unmarshal(raw, &action) != nil || action.Operation != operation {
			return Err(account.Invalid.Code(), nil)
		}
		image, err := session.Avatar(ctx)
		if err != nil {
			return Err(accountAccessTokenError(err), nil)
		}
		if image == nil {
			return OK(nil)
		}
		return OK(image.DataURL())
	case "upload_avatar":
		var action accountAvatarUploadAction
		if sjson.Unmarshal(raw, &action) != nil || action.Operation != operation {
			return Err(account.Invalid.Code(), nil)
		}
		profile, err := session.UploadAvatar(ctx, action.Path)
		if err != nil {
			return Err(accountAccessTokenError(err), nil)
		}
		return OK(account.ProfileForPage(profile))
	case "apple_challenge":
		var action accountEmptyAction
		if sjson.Unmarshal(raw, &action) != nil || action.Operation != operation {
			return Err(account.Invalid.Code(), nil)
		}
		var challenge account.Challenge
		var err error
		challenge, err = session.AppleChallenge(ctx)
		if err != nil {
			return Err(accountAccessTokenError(err), nil)
		}
		return OK(map[string]any{"challengeId": challenge.ChallengeID, "expiresIn": challenge.ExpiresIn, "nonce": challenge.Nonce})
	case "google_challenge":
		var action accountGoogleChallengeAction
		if sjson.Unmarshal(raw, &action) != nil || action.Operation != operation {
			return Err(account.Invalid.Code(), nil)
		}
		if action.Purpose == "link" {
			if action.Target != nil {
				return Err(account.Invalid.Code(), nil)
			}
			challenge, err := session.LinkGoogleIDTokenChallenge(ctx)
			if err != nil {
				return Err(accountAccessTokenError(err), nil)
			}
			return OK(map[string]any{"challengeId": challenge.ChallengeID, "expiresIn": challenge.ExpiresIn, "nonce": challenge.Nonce})
		}
		if action.Purpose != "" && action.Purpose != "login" {
			return Err(account.Invalid.Code(), nil)
		}
		if action.Target == nil {
			challenge, err := session.GoogleIDTokenChallenge(ctx)
			if err != nil {
				return Err(accountAccessTokenError(err), nil)
			}
			return OK(map[string]any{"challengeId": challenge.ChallengeID, "expiresIn": challenge.ExpiresIn, "nonce": challenge.Nonce})
		}
		challenge, err := session.GoogleLoopbackChallenge(ctx, *action.Target)
		if err != nil {
			return Err(accountAccessTokenError(err), nil)
		}
		return OK(map[string]any{"challengeId": challenge.ChallengeID, "expiresIn": challenge.ExpiresIn, "authorizationUrl": challenge.AuthorizationURL})
	case "google_cancel":
		var action accountEmptyAction
		if sjson.Unmarshal(raw, &action) != nil || action.Operation != operation {
			return Err(account.Invalid.Code(), nil)
		}
		session.CancelGoogleSignIn()
		return OK(nil)
	case "google_login":
		var action accountEmptyAction
		if sjson.Unmarshal(raw, &action) != nil || action.Operation != operation || openBrowser == nil {
			return Err(account.Unavailable.Code(), nil)
		}
		user, err := session.SignInGoogleWithBrowser(ctx, openBrowser)
		if err != nil {
			return Err(accountAccessTokenError(err), nil)
		}
		return OK(account.StatusForPage(&user))
	default:
		return Err(account.Invalid.Code(), nil)
	}
}

func accountPreferencesDirectoryValid(directory string) bool {
	return len(directory) <= 16384 && pathtrust.IsAbs(directory)
}

func accountPreferencesErrorCode(err error) string {
	if prefs.PreferencesErrorKindOf(err) != 0 {
		return accountPreferencesStoreError(err)
	}
	return accountAccessTokenError(err)
}

func accountPreferencesStoreError(err error) string {
	if prefs.PreferencesErrorKindOf(err) == prefs.PreferencesConflict {
		return "conflict"
	}
	return "storage"
}

func accountVoiceSamplesResult(err error) map[string]any {
	if err == nil {
		return map[string]any{"ok": true}
	}
	result := map[string]any{"ok": false, "error": accountAccessTokenError(err)}
	var failure account.Failure
	if errors.As(err, &failure) && failure.RetryAfterSeconds != nil {
		result["retry_after_seconds"] = *failure.RetryAfterSeconds
	}
	return result
}

func accountDetailedError(err error) []byte {
	code := accountAccessTokenError(err)
	var failure account.Failure
	if errors.As(err, &failure) && failure.RetryAfterSeconds != nil {
		return Err(code, map[string]uint64{"retry_after_seconds": *failure.RetryAfterSeconds})
	}
	return Err(code, nil)
}

func containsDataSection(sections []string, wanted string) bool {
	for _, section := range sections {
		if section == wanted {
			return true
		}
	}
	return false
}

func mergeAnonymousVoice(summary *account.DataSummary, anonymous account.DataSummary) {
	var voice *account.DataSection
	for i := range anonymous.Sections {
		if anonymous.Sections[i].ID == "voice" {
			voice = &anonymous.Sections[i]
			break
		}
	}
	if voice == nil {
		return
	}
	summary.Bytes = saturatingDataAdd(summary.Bytes, voice.Bytes)
	for i := range summary.Sections {
		if summary.Sections[i].ID == "voice" {
			summary.Sections[i].Bytes = saturatingDataAdd(summary.Sections[i].Bytes, voice.Bytes)
			summary.Sections[i].Items = saturatingDataAdd(summary.Sections[i].Items, voice.Items)
			return
		}
	}
	summary.Sections = append(summary.Sections, *voice)
}

func saturatingDataAdd(left, right int64) int64 {
	if right > 0 && left > 9223372036854775807-right {
		return 9223372036854775807
	}
	return left + right
}

func accountRust(r *Request, rust router.Caller) []byte {
	if rust == nil {
		return Err(wire.CodeHostUnavailable, nil)
	}
	raw, err := rust.Call(r.Ctx, r.Method, r.Params)
	if err != nil {
		return Err(account.Unavailable.Code(), nil)
	}
	return raw
}

// newAccountClient 集中处理账号服务可选的 User-Agent 边界。
func newAccountClient(network *netx.Service, agent *string) (*account.BackendClient, error) {
	if agent == nil {
		return account.NewClient(network)
	}
	return account.NewClientWithUserAgent(network, *agent)
}
