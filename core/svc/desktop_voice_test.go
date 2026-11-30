package svc

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"msime/core/base/hostplatform"
	"msime/core/base/sjson"
	"msime/core/edition"
)

// desktopVoiceTestEnv is env_of (desktop_voice.rs:400-407): the variables of pairs, the rest unset.
func desktopVoiceTestEnv(pairs map[string]string) func(string) string {
	return func(key string) string { return pairs[key] }
}

// TestDesktopVoiceModelRootIsWhereTheTauriSettingsKeepModels is the_model_root_is_where_the_tauri_settings_keep_models (desktop_voice.rs:409-441).
func TestDesktopVoiceModelRootIsWhereTheTauriSettingsKeepModels(t *testing.T) {
	base := t.TempDir()
	home, roaming, data := filepath.Join(base, "home"), filepath.Join(base, "roaming"), filepath.Join(base, "data")
	full := edition.Full()
	env := desktopVoiceTestEnv(map[string]string{"HOME": home, "APPDATA": roaming})
	for _, c := range []struct {
		platform hostplatform.Platform
		env      func(string) string
		want     string
	}{
		{hostplatform.MacOS, env, filepath.Join(home, "Library", "Application Support", full.Macos().SettingsBundleID, "voice-models")},
		{hostplatform.Windows, env, filepath.Join(roaming, full.Windows().TauriIdentifier, "voice-models")},
		{hostplatform.Linux, env, filepath.Join(home, ".local", "share", full.Linux().TauriIdentifier, "voice-models")},
		{hostplatform.Linux, desktopVoiceTestEnv(map[string]string{"HOME": home, "XDG_DATA_HOME": data}), filepath.Join(data, full.Linux().TauriIdentifier, "voice-models")},
	} {
		got, err := desktopVoiceModelRoot(c.platform, full, c.env)
		if err != nil || filepath.Clean(got) != c.want {
			t.Errorf("%s: %q, %v; want %q", c.platform.AsStr(), got, err, c.want)
		}
	}
}

// TestDesktopVoiceModelRootFollowsTheEditionAndRefusesRelativeDirectories is the_model_root_follows_the_edition_and_refuses_relative_directories (desktop_voice.rs:443-455), with the details checked.
func TestDesktopVoiceModelRootFollowsTheEditionAndRefusesRelativeDirectories(t *testing.T) {
	wubi := edition.ByID("wubi")
	home := filepath.Join(t.TempDir(), "someone")
	root, err := desktopVoiceModelRoot(hostplatform.MacOS, wubi, desktopVoiceTestEnv(map[string]string{"HOME": home}))
	if err != nil || !strings.HasSuffix(root, string(filepath.Separator)+wubi.Macos().SettingsBundleID+string(filepath.Separator)+"voice-models") {
		t.Errorf("wubi: %q, %v", root, err)
	}
	relative := desktopVoiceTestEnv(map[string]string{"HOME": "someone", "XDG_DATA_HOME": "data", "APPDATA": "roaming"})
	for platform, detail := range map[hostplatform.Platform]string{
		hostplatform.MacOS:   "HOME is not an absolute directory",
		hostplatform.Linux:   "neither XDG_DATA_HOME nor HOME is an absolute directory",
		hostplatform.Windows: "APPDATA is not an absolute directory",
		hostplatform.Android: "not a desktop platform",
	} {
		if _, err := desktopVoiceModelRoot(platform, wubi, relative); err == nil || err.Error() != detail {
			t.Errorf("%s: %v, want %q", platform.AsStr(), err, detail)
		}
	}
	// A relative XDG_DATA_HOME falls back to an absolute HOME.
	got, err := desktopVoiceModelRoot(hostplatform.Linux, wubi, desktopVoiceTestEnv(map[string]string{"HOME": home, "XDG_DATA_HOME": "data"}))
	if want := filepath.Join(home, ".local", "share", wubi.Linux().TauriIdentifier, "voice-models"); err != nil || filepath.Clean(got) != want {
		t.Errorf("relative XDG_DATA_HOME: %q, %v; want %q", got, err, want)
	}
}

// TestDesktopVoiceModelRootTakesNoParamsAndFollowsInit is the_methods_take_no_params (desktop_voice.rs:479-511) for desktop.voice_model_root, with the edition chosen as edition() chooses it (desktop_voice.rs:62-76): Init's, else the HostOptions document's, else full, also for a document that cannot be read or names an unknown edition.
func TestDesktopVoiceModelRootTakesNoParamsAndFollowsInit(t *testing.T) {
	base := t.TempDir()
	home := filepath.Join(base, "home")
	data := filepath.Join(base, "data")
	env := desktopVoiceTestEnv(map[string]string{"HOME": home, "APPDATA": filepath.Join(base, "roaming"), "XDG_DATA_HOME": data})
	platform, ok := compiledPlatform()
	if !ok {
		t.Fatal("no settings host on this platform")
	}
	call := func(params string, p *HostParams) map[string]any {
		t.Helper()
		hostParams := func() (HostParams, bool) {
			if p == nil {
				return HostParams{}, false
			}
			return *p, true
		}
		var answer map[string]any
		if err := sjson.Unmarshal(desktopVoiceModelRootAnswer(supportTestRequest("desktop.voice_model_root", params), hostParams, env), &answer); err != nil {
			t.Fatal(err)
		}
		return answer
	}
	if got := call("null", nil); got["error"] != "voice_model_root_unavailable" || got["detail"] != "the settings host is not initialized" {
		t.Errorf("before init: %v", got)
	}
	expect := func(ed *edition.Edition) string {
		root, err := desktopVoiceModelRoot(platform, ed, env)
		if err != nil {
			t.Fatal(err)
		}
		return root
	}
	write := func(name, text string) string {
		path := filepath.Join(base, name)
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	wubi, japanese := edition.ByID("wubi"), edition.ByID("japanese")
	tibetan := write("tibetan.json", `{"edition":"tibetan"}`)
	for _, c := range []struct {
		name   string
		params HostParams
		want   *edition.Edition
	}{
		{"no edition", HostParams{Platform: platform}, edition.Full()},
		{"init edition", HostParams{Platform: platform, Edition: wubi}, wubi},
		{"init edition over the document's", HostParams{Platform: platform, Edition: japanese, HostOptionsPath: tibetan}, japanese},
		{"document edition", HostParams{Platform: platform, HostOptionsPath: tibetan}, edition.ByID("tibetan")},
		{"unknown edition", HostParams{Platform: platform, HostOptionsPath: write("unknown.json", `{"edition":"no-such"}`)}, edition.Full()},
		{"not JSON", HostParams{Platform: platform, HostOptionsPath: write("bad.json", `{`)}, edition.Full()},
		{"missing", HostParams{Platform: platform, HostOptionsPath: filepath.Join(base, "missing.json")}, edition.Full()},
	} {
		for _, params := range []string{"null", "{}"} {
			got := call(params, &c.params)
			value, _ := got["value"].(map[string]any)
			if got["ok"] != true || value["root"] != expect(c.want) {
				t.Errorf("%s %s: %v, want root %q", c.name, params, got, expect(c.want))
			}
		}
	}
	for _, params := range []string{`{"root":"/tmp"}`, `[]`, `"x"`} {
		if got := call(params, &HostParams{Platform: platform}); got["error"] != "dispatch_invalid_params" || got["detail"] != "takes no params" {
			t.Errorf("%s: %v", params, got)
		}
	}
	unset := HostParams{Platform: platform}
	var answer map[string]any
	if err := sjson.Unmarshal(desktopVoiceModelRootAnswer(supportTestRequest("desktop.voice_model_root", "null"), func() (HostParams, bool) { return unset, true }, desktopVoiceTestEnv(nil)), &answer); err != nil {
		t.Fatal(err)
	}
	if answer["error"] != "voice_model_root_unavailable" || answer["detail"] == "" {
		t.Errorf("without the directories: %v", answer)
	}
}
