package svc

import (
	"errors"

	"msime/core/account"
	"msime/core/base/pathtrust"
	"msime/core/base/serde"
	"msime/core/diagnostics"
)

type diagnosticUploadInclude struct {
	_               serde.Serde `serde:"DiagnosticInclude,deny_unknown_fields"`
	CrashLogs       bool        `serde:"crash_logs,default"`
	PerformanceLogs bool        `serde:"performance_logs,default"`
	InputEvents     bool        `serde:"input_events,default"`
	ConfigSnapshot  bool        `serde:"config_snapshot,default"`
}

type diagnosticUploadSources struct {
	_               serde.Serde `serde:"DiagnosticSources,deny_unknown_fields"`
	CrashLogs       *string     `serde:"crash_logs,default"`
	PerformanceLogs *string     `serde:"performance_logs,default"`
	InputEvents     *string     `serde:"input_events,default"`
}

type accountDiagnosticsUploadAction struct {
	_          serde.Serde `serde:"DiagnosticsUpload,deny_unknown_fields"`
	Operation  string      `serde:"operation"`
	Platform   string      `serde:"platform"`
	AppVersion string      `serde:"app_version"`
	TTL        string      `serde:"ttl"`
	Bundle     struct {
		_         serde.Serde             `serde:"UploadBundle,deny_unknown_fields"`
		StateRoot string                  `serde:"state_root"`
		Include   diagnosticUploadInclude `serde:"include,default"`
		Sources   diagnosticUploadSources `serde:"sources,default"`
	} `serde:"bundle"`
}

func accountPreparedDiagnosticUpload(raw []byte) (account.DiagnosticUpload, error) {
	var action accountDiagnosticsUploadAction
	if serde.Parse(raw, &action) != nil || action.Operation != "diagnostics_upload" ||
		!account.ValidDiagnosticUploadMetadata(action.Platform, action.AppVersion, action.TTL) ||
		len(action.Bundle.StateRoot) > 16*1024 || !pathtrust.IsAbs(action.Bundle.StateRoot) {
		return account.DiagnosticUpload{}, account.Invalid
	}
	include, sources := action.Bundle.Include, action.Bundle.Sources
	if !include.CrashLogs && !include.PerformanceLogs && !include.InputEvents && !include.ConfigSnapshot {
		return account.DiagnosticUpload{}, account.Invalid
	}
	bundle, err := diagnostics.Build(diagnostics.Request{
		StateRoot: action.Bundle.StateRoot,
		Include: diagnostics.Include{
			CrashLogs: include.CrashLogs, PerformanceLogs: include.PerformanceLogs,
			InputEvents: include.InputEvents, ConfigSnapshot: include.ConfigSnapshot,
		},
		Sources: diagnostics.Sources{
			CrashLogs: sources.CrashLogs, PerformanceLogs: sources.PerformanceLogs, InputEvents: sources.InputEvents,
		},
	})
	if err != nil {
		return account.DiagnosticUpload{}, err
	}
	return account.PrepareDiagnosticUpload(action.Platform, action.AppVersion, action.TTL, bundle)
}

func accountDiagnosticsUploadError(err error) []byte {
	if errors.Is(err, account.Invalid) {
		return Err(account.Invalid.Code(), nil)
	}
	if code := diagnostics.ErrorCode(err); code != "" {
		return Err(code, nil)
	}
	return accountDetailedError(err)
}

func accountDiagnosticsUploadCall(r *Request, d *Deps, request accountRequest) []byte {
	upload, err := accountPreparedDiagnosticUpload(request.Action)
	if err != nil {
		return accountDiagnosticsUploadError(err)
	}

	directory := *request.Directory
	if request.LegacyDirectory != nil {
		account.AdoptLegacyAccountSession(*request.LegacyDirectory, directory)
	}
	api, err := newAccountClient(d.Network, request.ClientAgent)
	if err != nil {
		return accountDetailedError(err)
	}
	defer api.Close()
	signedIn := account.NewSession(api, account.NewFileSessionStorage(directory, account.NativeLayout))
	anonymous := account.NewSession(api, account.NewAnonymousSessionStorage(directory))
	receipt, token, err := account.WithSharedAccessToken(r.Ctx, signedIn, anonymous, nil, func(c *account.BackendClient, access string) (account.DiagnosticUploadReceipt, error) {
		return c.SendDiagnosticUpload(r.Ctx, upload, access)
	})
	if err != nil {
		return accountDetailedError(err)
	}
	return OK(map[string]any{
		"id": receipt.ID, "mcp_url": receipt.MCPURL, "token": receipt.Token, "expires_at": receipt.ExpiresAt,
		"counts": upload.Counts, "user_id": token.UserID, "anonymous": token.Anonymous,
	})
}
