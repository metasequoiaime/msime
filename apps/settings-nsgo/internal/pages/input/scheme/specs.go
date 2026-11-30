package scheme

import (
	"msime/settings-nsgo/internal/hostenv"
	"msime/settings-nsgo/internal/rust"
)

// MethodSpecs are the Rust methods this tab calls on platform and what it expects of them, for rust.CheckMethods against dispatch.describe. Phones lack the msime-settings-host methods (settings.*, input.resource_packs) and save through save_preferences; the macOS methods are only on macOS.
func MethodSpecs(platform string) []rust.Spec {
	request := []rust.Arg{{Name: "request", Enc: rust.EncJSON}}
	specs := []rust.Spec{
		{Name: "load_preferences", Args: []rust.Arg{{Name: "directory", Enc: rust.EncText}}},
		{Name: methodNineLayout, Args: request, Job: rust.JobNever},
		{Name: methodHelpcodeSchemas, Args: []rust.Arg{{Name: "resources", Enc: rust.EncText}, {Name: "state_root", Enc: rust.EncOptText}}, Job: rust.JobNever},
		{Name: methodPlugins, Args: request, Job: rust.JobNever},
		{Name: methodDictionary, Args: request, Job: rust.JobAllowed},
	}
	if hostenv.IsMobile(platform) {
		return append(specs, rust.Spec{Name: "save_preferences", Args: []rust.Arg{{Name: "directory", Enc: rust.EncText},
			{Name: "expected_revision", Enc: rust.EncU64}, {Name: "snapshot", Enc: rust.EncJSON}}})
	}
	specs = append(specs,
		rust.Spec{Name: "settings.save_preferences"},
		rust.Spec{Name: methodPackList, Args: []rust.Arg{{Name: "state_root", Enc: rust.EncText}, {Name: "edition", Enc: rust.EncOptText},
			{Name: "host_options_path", Enc: rust.EncOptText}}, Job: rust.JobNever},
		rust.Spec{Name: methodPackInstall, Args: request, Job: rust.JobRequired},
		rust.Spec{Name: methodPackRemove, Args: request, Job: rust.JobNever},
		rust.Spec{Name: methodGrammar, Args: request, Job: rust.JobAllowed},
		rust.Spec{Name: methodValidateTable, Args: []rust.Arg{{Name: "profile", Enc: rust.EncJSON}}, Job: rust.JobNever},
		rust.Spec{Name: methodBuiltinTable, Args: []rust.Arg{{Name: "name", Enc: rust.EncText}}, Job: rust.JobNever},
	)
	if platform == hostenv.PlatformMacOS {
		specs = append(specs,
			rust.Spec{Name: methodEnabledModes, Job: rust.JobNever},
			rust.Spec{Name: methodKeymapLegacy, Job: rust.JobNever},
		)
	}
	return specs
}

// cancelTarget is the export job.cancel calls for a running download: resource_pack_cancel with the job's pack.
const cancelTarget = "resource_pack_cancel"

// CancelTarget is what dispatch.describe must report as resource_pack_install's cancel for Packs.Cancel to stop a download.
func CancelTarget() string { return cancelTarget }
