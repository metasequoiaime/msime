// Package providers holds what the 标点与翻译 and AI 辅助 pages share for third-party services: a secret field that never shows a stored secret, the 「测试配置」 check run as a job the user can cancel, and the Linux provider credential files (use-provider-credentials.tsx, credential-test-section.tsx, credential-actions.tsx, credential-utils.ts).
//
// Where the shell itself sends the requests (macOS, Windows, the phones) secrets live in the shared preferences and the pages write them there; on Linux they live in the user's provider services' owner-only files, which only msime-settings-host's linux.* methods read and write. Neither path ever hands a stored secret back to a page.
package providers

import (
	"errors"

	"msime/settings-nsgo/internal/rust"
)

// The methods these controls call: the cancellable checks host-api registers (dispatch/ext/providers.rs) and the Linux credential files of msime-settings-host (linux_credentials.rs).
const (
	MethodTest   = "providers.test_api_credential"
	MethodModels = "providers.ai_models"
	MethodPolish = "providers.ai_test"

	MethodLinuxStatus       = "linux.provider_credentials_status"
	MethodLinuxSaveAI       = "linux.save_ai_credential"
	MethodLinuxClearAI      = "linux.clear_ai_credential"
	MethodLinuxSaveTencent  = "linux.save_tencent_credential"
	MethodLinuxClearTencent = "linux.clear_tencent_credential"
)

// CodeCancelled is what a check answers once job.cancel ended it (dispatch/ext/providers.rs).
const CodeCancelled = "cancelled"

// Specs are the methods' contracts as dispatch.describe reports them, for rust.CheckMethods.
func Specs(linux bool) []rust.Spec {
	text := func(name string) rust.Arg { return rust.Arg{Name: name, Enc: rust.EncText} }
	optional := func(name string) rust.Arg { return rust.Arg{Name: name, Enc: rust.EncOptText} }
	specs := []rust.Spec{
		{Name: MethodTest, Args: []rust.Arg{text("service"), {Name: "config", Enc: rust.EncJSON}, optional("options")}, Job: rust.JobAllowed},
		{Name: MethodModels, Args: []rust.Arg{text("provider"), text("endpoint"), optional("token"), optional("options")}, Job: rust.JobAllowed},
		{Name: MethodPolish, Args: []rust.Arg{text("provider"), text("endpoint"), text("model"), text("prompt"), text("text"),
			optional("token"), optional("options")}, Job: rust.JobAllowed},
	}
	if linux {
		specs = append(specs,
			rust.Spec{Name: MethodLinuxStatus, Args: []rust.Arg{}, Job: rust.JobNever},
			rust.Spec{Name: MethodLinuxSaveAI, Args: []rust.Arg{{Name: "provider", Enc: rust.EncText}, {Name: "endpoint", Enc: rust.EncText},
				{Name: "model", Enc: rust.EncText}, {Name: "token", Enc: rust.EncOptText}}, Job: rust.JobNever},
			rust.Spec{Name: MethodLinuxClearAI, Args: []rust.Arg{{Name: "provider", Enc: rust.EncText}}, Job: rust.JobNever},
			rust.Spec{Name: MethodLinuxSaveTencent, Args: []rust.Arg{{Name: "secret_id", Enc: rust.EncOptText}, {Name: "secret_key", Enc: rust.EncOptText},
				{Name: "region", Enc: rust.EncText}}, Job: rust.JobNever},
			rust.Spec{Name: MethodLinuxClearTencent, Args: []rust.Arg{}, Job: rust.JobNever})
	}
	return specs
}

// Code is the error code of a failed call, "" for any other error.
func Code(err error) string {
	var e *rust.Error
	if errors.As(err, &e) {
		return e.Code
	}
	return ""
}

// Cancelled reports whether err ended a job the user cancelled, before or after it started.
func Cancelled(err error) bool {
	code := Code(err)
	return code == CodeCancelled || code == rust.CodeCancelled
}
