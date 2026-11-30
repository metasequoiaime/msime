package main

// The Linux credentials family: the provider credential files below $XDG_CONFIG_HOME/msime-client, written and cleared through the linux.* credential methods, then damaged between calls (not JSON, readable by others, a directory in a file's place), and an XDG_CONFIG_HOME that is relative. Saving a voice credential also asks systemctl --user to enable the voice socket; the PATH of these sessions holds no systemctl, so it reports that nothing was enabled.
func init() {
	register(family{
		name:    "linux_credentials",
		goos:    []string{"linux"},
		methods: func(string) []string { return linuxCredentialsMethods },
		sessions: func(string) []spec {
			env := map[string]string{"XDG_CONFIG_HOME": "{{home}}/config", "PATH": "{{home}}/empty"}
			return []spec{
				{env: env, run: linuxCredentialsRound},
				{env: map[string]string{"XDG_CONFIG_HOME": "relative-config", "PATH": "{{home}}/empty"}, run: func(s *session) {
					s.call("linux.provider_credentials_status", nil)
					s.call("linux.save_ai_credential", map[string]any{"provider": "deepseek", "endpoint": "https://api.deepseek.com/chat/completions", "model": "deepseek-chat", "token": "sk-p2corpus"})
					s.call("linux.clear_tencent_credential", nil)
				}},
				{env: map[string]string{"PATH": "{{home}}/empty"}, run: func(s *session) {
					s.call("linux.provider_credentials_status", nil)
					s.call("linux.save_tencent_credential", map[string]any{"secret_id": "AKIDp2corpus", "secret_key": "p2corpus-secret", "region": "ap-guangzhou"})
					s.call("linux.provider_credentials_status", map[string]any{})
				}},
				{env: env, run: func(s *session) {
					for _, m := range linuxCredentialsMethods {
						s.invalid(m)
					}
					s.call("linux.save_ai_credential", map[string]any{"provider": "deepseek", "endpoint": "https://x", "model": "m", "token": "t", "other": 1})
					s.call("linux.save_voice_credential", map[string]any{"kind": "asr", "provider": "p"})
					s.call("linux.clear_voice_credential", map[string]any{"kind": "asr"})
				}},
			}
		},
	})
}

var linuxCredentialsMethods = []string{
	"linux.provider_credentials_status", "linux.save_ai_credential", "linux.clear_ai_credential", "linux.save_tencent_credential", "linux.clear_tencent_credential", "linux.save_voice_credential", "linux.clear_voice_credential",
}

func linuxCredentialsRound(s *session) {
	status := func() { s.call("linux.provider_credentials_status", nil) }
	status()
	for _, p := range []map[string]any{
		{"provider": "deepseek", "endpoint": "https://api.deepseek.com/chat/completions", "model": "deepseek-chat", "token": "sk-p2corpus-0001"},
		{"provider": "deepseek", "endpoint": "https://api.deepseek.com/chat/completions", "model": "deepseek-reasoner"},
		{"provider": "openai", "endpoint": "https://api.openai.com/v1/chat/completions", "model": "gpt-4o-mini", "token": "sk-p2corpus-0002"},
		{"provider": "custom", "endpoint": "http://insecure.example.com/v1", "model": "m", "token": "t"},
		{"provider": "", "endpoint": "", "model": "", "token": ""},
		{"provider": "no-such-provider", "endpoint": "https://api.example.com/v1", "model": "m"},
	} {
		s.call("linux.save_ai_credential", p)
	}
	status()
	for _, p := range []map[string]any{
		{"secret_id": "AKIDp2corpus", "secret_key": "p2corpus-secret", "region": "ap-guangzhou"},
		{"region": "ap-shanghai"},
		{"secret_id": "", "secret_key": "", "region": ""},
		{"secret_id": "AKID only", "region": "ap-beijing"},
	} {
		s.call("linux.save_tencent_credential", p)
	}
	for _, p := range []map[string]any{
		{"kind": "asr", "provider": "doubao", "endpoint": "wss://openspeech.bytedance.com/api/v3/sauc/bigmodel", "model": "bigmodel", "token": "p2corpus-token", "app_key": "p2corpus-app", "resource_id": "volc.bigasr.sauc.duration", "auth_mode": "api_key"},
		{"kind": "polish", "provider": "deepseek", "endpoint": "https://api.deepseek.com/chat/completions", "model": "deepseek-chat", "token": "sk-p2corpus-0003", "resource_id": "", "auth_mode": ""},
		{"kind": "asr", "provider": "doubao", "endpoint": "ws://insecure.example.com", "model": "m", "resource_id": "", "auth_mode": ""},
		{"kind": "dance", "provider": "doubao", "endpoint": "wss://x", "model": "m", "resource_id": "", "auth_mode": ""},
	} {
		s.call("linux.save_voice_credential", p)
	}
	status()
	s.call("linux.clear_ai_credential", map[string]any{"provider": "openai"})
	s.call("linux.clear_ai_credential", map[string]any{"provider": "never-saved"})
	s.call("linux.clear_voice_credential", map[string]any{"kind": "polish", "provider": "deepseek"})
	s.call("linux.clear_voice_credential", map[string]any{"kind": "dance", "provider": "deepseek"})
	status()
	// Damaged files: what status and a save make of them.
	s.write("config/msime-client/ai-provider.json", []byte("not json"), 0o600)
	status()
	s.call("linux.save_ai_credential", map[string]any{"provider": "deepseek", "endpoint": "https://api.deepseek.com/chat/completions", "model": "deepseek-chat", "token": "sk-p2corpus-0004"})
	s.write("config/msime-client/tencent-provider.json", []byte(`{"secret_id":"x","secret_key":"y","region":"ap-guangzhou"}`), 0o644)
	status()
	s.remove("config/msime-client/voice-provider.json")
	s.write("config/msime-client/voice-provider.json/inside", []byte("x"), 0o600)
	status()
	s.call("linux.clear_voice_credential", map[string]any{"kind": "asr", "provider": "doubao"})
	s.call("linux.clear_tencent_credential", nil)
	s.call("linux.clear_ai_credential", map[string]any{"provider": "deepseek"})
	status()
}
