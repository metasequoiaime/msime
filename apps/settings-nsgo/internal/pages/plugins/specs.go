package plugins

import (
	"msime/settings-nsgo/internal/pages/plugins/pluginkit"
	"msime/settings-nsgo/internal/rust"
)

// MethodSpecs are the Rust methods the 插件 page and its community source call and what they expect of them, for rust.CheckMethods against dispatch.describe: msime_client_plugins and msime_client_community take one JSON request, the statistics switch the preferences directory as text. vocabulary.review is a settings host extension with free-form params.
func MethodSpecs() []rust.Spec {
	request := []rust.Arg{{Name: "request", Enc: rust.EncJSON}}
	return []rust.Spec{
		{Name: pluginkit.Method, Args: request, Job: rust.JobNever},
		{Name: "community", Args: request, Job: rust.JobAllowed},
		{Name: methodStatistics, Args: []rust.Arg{{Name: "directory", Enc: rust.EncText}}, Job: rust.JobNever},
	}
}
