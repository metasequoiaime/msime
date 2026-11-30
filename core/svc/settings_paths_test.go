package svc

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"msime/core/base/hostplatform"
	"msime/core/edition"
)

// settingsPathsTestWithoutResolver runs the test with no platform resolver installed, whatever an area's registration installed, and puts it back afterwards.
func settingsPathsTestWithoutResolver(t *testing.T) {
	t.Helper()
	probeMu.Lock()
	saved := resolver
	resolver = nil
	probeMu.Unlock()
	t.Cleanup(func() {
		probeMu.Lock()
		resolver = saved
		probeMu.Unlock()
	})
}

// TestSettingsPathsComeFromTheHostOptionsDocument is host_paths_come_from_the_host_options_document (settings.rs:752-829), with the details checked.
func TestSettingsPathsComeFromTheHostOptionsDocument(t *testing.T) {
	base := t.TempDir()
	state := filepath.Join(base, "state", "msime")
	resources := filepath.Join(base, "opt", "msime", "resources")
	home := filepath.Join(base, "Users", "someone")
	local := filepath.Join(base, "c", "AppData", "Local")
	document := map[string]any{"preferences_directory": state, "resources": resources}
	env := desktopVoiceTestEnv(map[string]string{"HOME": home, "LOCALAPPDATA": local})
	full := edition.Full()
	same := func(a, b string) bool { return filepath.Clean(a) == filepath.Clean(b) }

	macos, err := settingsPathsDesktop(hostplatform.MacOS, nil, document, env)
	if err != nil {
		t.Fatal(err)
	}
	if macos.PreferencesDirectory != state || macos.StateDirectory != state || macos.Resources == nil || *macos.Resources != resources {
		t.Errorf("macOS %+v", macos)
	}
	if want := filepath.Join(home, "Library", "Application Support", full.Macos().SettingsBundleID); !same(macos.AccountDirectory, want) {
		t.Errorf("macOS account %q, want %q", macos.AccountDirectory, want)
	}
	windows, err := settingsPathsDesktop(hostplatform.Windows, nil, document, env)
	if want := filepath.Join(local, full.Windows().UserDataDirectory, "account"); err != nil || !same(windows.AccountDirectory, want) {
		t.Errorf("Windows account %q, %v; want %q", windows.AccountDirectory, err, want)
	}
	linux, err := settingsPathsDesktop(hostplatform.Linux, nil, document, env)
	if err != nil || linux.AccountDirectory != state {
		t.Errorf("Linux account %q, %v", linux.AccountDirectory, err)
	}

	// The edition picks the macOS directory: the init's, else the document's.
	wubi := edition.ByID("wubi")
	withEdition := map[string]any{"preferences_directory": state, "edition": "wubi"}
	for _, c := range []struct {
		ed       *edition.Edition
		document map[string]any
	}{{wubi, document}, {nil, withEdition}} {
		paths, err := settingsPathsDesktop(hostplatform.MacOS, c.ed, c.document, env)
		if err != nil || filepath.Base(paths.AccountDirectory) != wubi.Macos().SettingsBundleID {
			t.Errorf("%v: %q, %v", c.document, paths.AccountDirectory, err)
		}
	}

	noResources := map[string]any{"preferences_directory": state}
	if paths, err := settingsPathsDesktop(hostplatform.Linux, nil, noResources, env); err != nil || paths.Resources != nil {
		t.Errorf("no resources: %+v, %v", paths, err)
	}
	homeOnly := desktopVoiceTestEnv(map[string]string{"HOME": home})
	for _, c := range []struct {
		document any
		env      func(string) string
		detail   string
	}{
		{map[string]any{}, homeOnly, "the HostOptions document names no absolute preferences_directory"},
		{map[string]any{"preferences_directory": "relative"}, homeOnly, "the HostOptions document names no absolute preferences_directory"},
		{map[string]any{"preferences_directory": "/" + strings.Repeat("a", settingsPathsMaxPathBytes)}, homeOnly, "the HostOptions document names no absolute preferences_directory"},
		{map[string]any{"preferences_directory": state, "edition": "no-such"}, homeOnly, "the HostOptions document names an unknown edition"},
		{map[string]any{"preferences_directory": state, "edition": 7}, homeOnly, "the HostOptions document names an unknown edition"},
		{map[string]any{"preferences_directory": state}, desktopVoiceTestEnv(nil), "HOME is not an absolute directory"},
		{[]any{state}, homeOnly, "the HostOptions document names no absolute preferences_directory"},
	} {
		if _, err := settingsPathsDesktop(hostplatform.MacOS, nil, c.document, c.env); err == nil || err.Error() != c.detail {
			t.Errorf("%v: %v, want %q", c.document, err, c.detail)
		}
	}
	if _, err := settingsPathsDesktop(hostplatform.IOS, nil, document, env); err == nil || err.Error() != "not a desktop platform" {
		t.Errorf("iOS: %v", err)
	}
	if _, err := settingsPathsDesktop(hostplatform.Windows, nil, document, homeOnly); err == nil || err.Error() != "LOCALAPPDATA is not an absolute directory" {
		t.Errorf("Windows without LOCALAPPDATA: %v", err)
	}
}

// TestSettingsPathsAnswerWithTheInstalledResolverElseTheDesktopDefault shows host_paths (settings.rs:424-445): the params refused with "host_paths takes no params", host_paths_unavailable before Init, the desktop default read from the document Init named when no platform resolver is installed, and the installed resolver's answer or detail otherwise. The value has its keys sorted, as serde_json::to_value writes the struct.
func TestSettingsPathsAnswerWithTheInstalledResolverElseTheDesktopDefault(t *testing.T) {
	settingsPathsTestWithoutResolver(t)
	base := t.TempDir()
	state := filepath.Join(base, "state")
	options := filepath.Join(base, "runtime-options.json")
	doc := `{"preferences_directory":` + settingsPathsTestQuote(state) + `}`
	if err := os.WriteFile(options, []byte(doc), 0o600); err != nil {
		t.Fatal(err)
	}
	platform, ok := compiledPlatform()
	if !ok {
		t.Fatal("no settings host on this platform")
	}
	env := desktopVoiceTestEnv(map[string]string{"HOME": base, "LOCALAPPDATA": base})
	call := func(params string, p *HostParams) string {
		hostParams := func() (HostParams, bool) {
			if p == nil {
				return HostParams{}, false
			}
			return *p, true
		}
		return string(settingsPathsAnswer(supportTestRequest("settings.host_paths", params), hostParams, env))
	}
	if got, want := call("null", nil), `{"detail":"the settings host is not initialized","error":"host_paths_unavailable","ok":false}`; got != want {
		t.Errorf("before init: %s", got)
	}
	for _, params := range []string{`{"x":1}`, `[]`, `"x"`, strings.Repeat("[", 200) + strings.Repeat("]", 200)} {
		if got, want := call(params, &HostParams{Platform: platform}), `{"detail":"host_paths takes no params","error":"dispatch_invalid_params","method":"settings.host_paths","ok":false}`; got != want {
			t.Errorf("%.20s: %s", params, got)
		}
	}
	if got, want := call("{}", &HostParams{Platform: platform}), `{"detail":"init named no HostOptions document","error":"host_paths_unavailable","ok":false}`; got != want {
		t.Errorf("no document: %s", got)
	}
	if got, want := call("{}", &HostParams{Platform: platform, HostOptionsPath: filepath.Join(base, "missing.json")}), `{"detail":"the HostOptions document cannot be read","error":"host_paths_unavailable","ok":false}`; got != want {
		t.Errorf("missing document: %s", got)
	}
	got := call("null", &HostParams{Platform: platform, HostOptionsPath: options})
	want, err := settingsPathsDefault(HostParams{Platform: platform, HostOptionsPath: options}, env)
	if err != nil {
		t.Fatal(err)
	}
	expected := `{"ok":true,"value":{"account_directory":` + settingsPathsTestQuote(want.AccountDirectory) + `,"preferences_directory":` + settingsPathsTestQuote(state) + `,"resources":null,"state_directory":` + settingsPathsTestQuote(state) + `}}`
	if got != expected {
		t.Errorf("desktop default: %s, want %s", got, expected)
	}

	res := "/r"
	SetHostPathsResolver(func(p HostParams) (HostPaths, error) {
		if p.HostOptionsPath == "" {
			return HostPaths{}, errors.New("the platform cannot tell")
		}
		return HostPaths{PreferencesDirectory: "/p", AccountDirectory: "/a", Resources: &res, StateDirectory: "/s"}, nil
	})
	if got, want := call("null", &HostParams{Platform: platform, HostOptionsPath: options}), `{"ok":true,"value":{"account_directory":"/a","preferences_directory":"/p","resources":"/r","state_directory":"/s"}}`; got != want {
		t.Errorf("resolver: %s", got)
	}
	if got, want := call("null", &HostParams{Platform: platform}), `{"detail":"the platform cannot tell","error":"host_paths_unavailable","ok":false}`; got != want {
		t.Errorf("resolver failure: %s", got)
	}
}

// settingsPathsTestQuote writes s as a JSON string as serde_json does.
func settingsPathsTestQuote(s string) string {
	b := []byte{'"'}
	for _, r := range s {
		switch r {
		case '"', '\\':
			b = append(b, '\\', byte(r))
		default:
			b = append(b, string(r)...)
		}
	}
	return string(append(b, '"'))
}
