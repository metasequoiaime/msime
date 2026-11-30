//go:build linux && !android

package svc

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"msime/core/providers/credentials"
	"msime/core/wire"
)

// The ports of saves_through_the_file_module_and_never_answers_a_secret and refuses_unknown_members_and_kinds (crates/settings-host/src/linux_credentials.rs:382-458): XDG_CONFIG_HOME points into a temporary directory, so the tests set the environment and do not run in parallel. systemctl is injected and never runs.

func linuxCredentialsTestCall(t *testing.T, a *linuxCredentialsArea, method, params string) map[string]any {
	t.Helper()
	c := wire.New(wire.Options{})
	a.handle(c)
	raw, err := c.Call(context.Background(), method, []byte(params))
	if err != nil {
		t.Fatal(err)
	}
	var env map[string]any
	if err := json.Unmarshal(raw, &env); err != nil {
		t.Fatalf("%s: %v", raw, err)
	}
	env["raw"] = string(raw)
	return env
}

func linuxCredentialsTestArea(t *testing.T) *linuxCredentialsArea {
	return &linuxCredentialsArea{systemctl: func(args ...string) bool {
		t.Errorf("systemctl %v ran", args)
		return false
	}}
}

func TestLinuxCredentialsSavesThroughTheFileModuleAndNeverAnswersASecret(t *testing.T) {
	home := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", home)
	a := linuxCredentialsTestArea(t)
	saved := linuxCredentialsTestCall(t, a, "linux.save_ai_credential", `{"provider":"deepseek","endpoint":"https://api.deepseek.com/chat/completions","model":"deepseek-chat","token":"sk-synthetic"}`)
	if saved["ok"] != true {
		t.Fatalf("%s", saved["raw"])
	}
	const status = `{"ai":[{"endpoint":"https://api.deepseek.com/chat/completions","model":"deepseek-chat","provider":"deepseek"}],"aiInvalid":false,"tencent":null,"tencentInvalid":false,"voiceAsr":[],"voiceInvalid":false,"voicePolish":[]}`
	if saved["raw"] != `{"ok":true,"value":`+status+`}` {
		t.Errorf("saved %s; the members are written as serde_json::to_value sorts them", saved["raw"])
	}
	directory, err := credentials.ConfigDirectory()
	if err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(filepath.Join(directory, credentials.AIFile))
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf("the AI file: %v, %v", info, err)
	}

	tencent := linuxCredentialsTestCall(t, a, "linux.save_tencent_credential", `{"secret_id":"AKIDsynthetic","secret_key":"synthetic-key","region":"ap-shanghai"}`)
	if value, _ := tencent["value"].(map[string]any); value == nil || value["tencent"].(map[string]any)["region"] != "ap-shanghai" || strings.Contains(tencent["raw"].(string), "synthetic-key") {
		t.Errorf("tencent %s", tencent["raw"])
	}
	cleared := linuxCredentialsTestCall(t, a, "linux.clear_ai_credential", `{"provider":"deepseek"}`)
	if value, _ := cleared["value"].(map[string]any); value == nil || len(value["ai"].([]any)) != 0 {
		t.Errorf("cleared %s", cleared["raw"])
	}
	refused := linuxCredentialsTestCall(t, a, "linux.save_tencent_credential", `{"secret_key":"<placeholder>","region":"ap-shanghai"}`)
	if refused["error"] != "provider_credentials_invalid_secret" {
		t.Errorf("refused %s", refused["raw"])
	}
	for _, params := range []string{"null", `{"ignored":1}`, "[]"} {
		got := linuxCredentialsTestCall(t, a, "linux.provider_credentials_status", params)
		if value, _ := got["value"].(map[string]any); value == nil || value["tencentInvalid"] != false {
			t.Errorf("status %s: %s", params, got["raw"])
		}
	}
}

func TestLinuxCredentialsRefusesUnknownMembersAndKinds(t *testing.T) {
	a := linuxCredentialsTestArea(t)
	extra := linuxCredentialsTestCall(t, a, "linux.clear_ai_credential", `{"provider":"deepseek","token":"x"}`)
	if extra["error"] != "dispatch_invalid_params" {
		t.Errorf("an unknown member: %s", extra["raw"])
	}
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	for _, method := range []string{"linux.clear_voice_credential", "linux.save_voice_credential"} {
		params := `{"kind":"speech","provider":"openai"}`
		if method == "linux.save_voice_credential" {
			params = `{"kind":"speech","provider":"openai","endpoint":"https://api.openai.com/v1/audio/transcriptions","model":"whisper-1","resource_id":"","auth_mode":""}`
		}
		if kind := linuxCredentialsTestCall(t, a, method, params); kind["error"] != "provider_credentials_invalid_provider" {
			t.Errorf("%s with an unknown kind: %s", method, kind["raw"])
		}
	}
	t.Setenv("XDG_CONFIG_HOME", "relative")
	if location := linuxCredentialsTestCall(t, a, "linux.provider_credentials_status", "null"); location["error"] != "provider_credentials_location" {
		t.Errorf("a relative XDG_CONFIG_HOME: %s", location["raw"])
	}
	c := wire.New(wire.Options{})
	a.handle(c)
	for _, spec := range linuxCredentialsSpecs {
		if got, ok := c.Lookup(spec.Name); !ok || got.Job != wire.JobNever {
			t.Errorf("%s described %+v", spec.Name, got)
		}
	}
}
