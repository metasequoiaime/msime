//go:build linux && !android

package linux

import (
	"os"
	"path/filepath"
	"testing"

	"msime/core/base/sjson"
	"msime/core/edition"
)

// The ports of the three settings.host_paths tests of crates/settings-host/src/linux_shell.rs (:428-545), with the environment a map and the documents read through sjson in place of serde_json.

// hostPathsTestEnv is env (linux_shell.rs:415-421): a lookup of vars, "" for anything else.
func hostPathsTestEnv(vars map[string]string) func(string) string {
	return func(key string) string { return vars[key] }
}

// hostPathsTestParse reads JSON as a serde_json::Value.
func hostPathsTestParse(data []byte) (any, error) {
	var v any
	err := sjson.Unmarshal(data, &v)
	return v, err
}

// hostPathsTestResolve resolves for the full edition, with the HostOptions document options (none when "").
func hostPathsTestResolve(options string, vars map[string]string) (HostPaths, error) {
	return HostPathsResolve(HostPathsRequest{Edition: edition.Full(), HostOptionsPath: options, Getenv: hostPathsTestEnv(vars), ParseJSON: hostPathsTestParse})
}

// hostPathsTestTauriDirectory is tauri_directory (linux_shell.rs:423-426).
func hostPathsTestTauriDirectory(home string) string {
	return filepath.Join(home, ".local/share", edition.Full().Linux().TauriIdentifier)
}

func hostPathsTestWrite(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
}

func hostPathsTestCheck(t *testing.T, name string, got HostPaths, err error, state string, resources *string) {
	t.Helper()
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	if got.PreferencesDirectory != state || got.AccountDirectory != state || got.StateDirectory != state {
		t.Errorf("%s: directories %+v, want %s", name, got, state)
	}
	switch {
	case resources == nil && got.Resources != nil:
		t.Errorf("%s: resources %q, want none", name, *got.Resources)
	case resources != nil && (got.Resources == nil || *got.Resources != *resources):
		t.Errorf("%s: resources %v, want %q", name, got.Resources, *resources)
	}
}

func hostPathsTestString(s string) *string { return &s }

func TestHostPathsFollowTheRuntimeOptionsAndFallBackToTheTauriDirectory(t *testing.T) {
	root := t.TempDir()
	home := filepath.Join(root, "home")
	options := filepath.Join(root, "config/runtime-options.json")
	if err := os.MkdirAll(filepath.Dir(options), 0o700); err != nil {
		t.Fatal(err)
	}
	shared := filepath.Join(root, "shared")

	// The first run: the launcher names the locator, which does not exist yet.
	got, err := hostPathsTestResolve(options, map[string]string{"HOME": home})
	hostPathsTestCheck(t, "first run", got, err, hostPathsTestTauriDirectory(home), nil)

	// Prepared: the document's preferences directory is the shared state, and its resources are the Engine's.
	document, err := sjson.Marshal(map[string]any{"preferences_directory": shared, "resources": "/usr/share/msime-client/resources"})
	if err != nil {
		t.Fatal(err)
	}
	hostPathsTestWrite(t, options, document)
	got, err = hostPathsTestResolve(options, map[string]string{"HOME": home})
	hostPathsTestCheck(t, "prepared", got, err, shared, hostPathsTestString("/usr/share/msime-client/resources"))

	// XDG_DATA_HOME moves the fallback; MSIME_CLIENT_STATE_DIR replaces the state directory but not the resources.
	hostPathsTestWrite(t, options, []byte(`{"resources":"/r"}`))
	data := filepath.Join(root, "data")
	got, err = hostPathsTestResolve(options, map[string]string{"HOME": home, "XDG_DATA_HOME": data})
	hostPathsTestCheck(t, "moved", got, err, filepath.Join(data, edition.Full().Linux().TauriIdentifier), hostPathsTestString("/r"))
	state := filepath.Join(root, "state")
	got, err = hostPathsTestResolve(options, map[string]string{"HOME": home, "MSIME_CLIENT_STATE_DIR": state})
	hostPathsTestCheck(t, "overridden", got, err, state, hostPathsTestString("/r"))

	// MSIME_IBUS_OPTIONS names the document when init named none.
	got, err = hostPathsTestResolve("", map[string]string{"HOME": home, "MSIME_IBUS_OPTIONS": options})
	hostPathsTestCheck(t, "ibus", got, err, hostPathsTestTauriDirectory(home), hostPathsTestString("/r"))
}

func TestHostPathsRefuseWhatTheTauriShellRefused(t *testing.T) {
	root := t.TempDir()
	home := filepath.Join(root, "home")
	options := filepath.Join(root, "runtime-options.json")
	for _, c := range []struct {
		document string
		options  string
		vars     map[string]string
		want     string
	}{
		{`{"preferences_directory":"relative"}`, options, map[string]string{"HOME": home}, "Runtime preferences directory must be absolute"},
		{`{not json`, options, map[string]string{"HOME": home}, "Cannot parse runtime options for shared state"},
		{"", "", map[string]string{"HOME": home, "MSIME_CLIENT_STATE_DIR": "relative"}, "MSIME_CLIENT_STATE_DIR must be absolute"},
		{"", "", map[string]string{}, "HOME is not an absolute directory"},
	} {
		if c.document != "" {
			hostPathsTestWrite(t, options, []byte(c.document))
		}
		if got, err := hostPathsTestResolve(c.options, c.vars); err == nil || err.Error() != c.want {
			t.Errorf("%q %v: %+v, %v; want %q", c.document, c.vars, got, err, c.want)
		}
	}
}

func TestHostPathsWithoutANamedDocumentTheResourcesComeFromTheOneTheTauriShellFinds(t *testing.T) {
	root := t.TempDir()
	home := filepath.Join(root, "home")
	hostPathsTestWrite(t, filepath.Join(home, ".config/msime-client/runtime-options.json"), []byte(`{"preferences_directory":"/elsewhere","resources":"/locator"}`))
	// The Tauri shell's state directory follows only a document it was given.
	got, err := hostPathsTestResolve("", map[string]string{"HOME": home})
	hostPathsTestCheck(t, "locator", got, err, hostPathsTestTauriDirectory(home), hostPathsTestString("/locator"))
	hostPathsTestWrite(t, filepath.Join(hostPathsTestTauriDirectory(home), hostPathsOptionsFile), []byte(`{"resources":"/own"}`))
	got, err = hostPathsTestResolve("", map[string]string{"HOME": home})
	hostPathsTestCheck(t, "own", got, err, hostPathsTestTauriDirectory(home), hostPathsTestString("/own"))
}
