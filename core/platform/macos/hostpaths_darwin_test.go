//go:build darwin

package macos_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"msime/core/base/sjson"
	"msime/core/edition"
	"msime/core/platform/macos"
	"msime/core/svc"
)

// These are macos_shell.rs's host_paths tests (macos_shell.rs:301-487).

// macosHostPathsEnv is the environment with HOME and, when state is not empty, MSIME_CLIENT_STATE_DIR.
func macosHostPathsEnv(home, state string) func(string) string {
	return func(key string) string {
		switch key {
		case "HOME":
			return home
		case "MSIME_CLIENT_STATE_DIR":
			return state
		}
		return ""
	}
}

// macosHostPathsSupport is the Application Support directory of ed's settings bundle below home.
func macosHostPathsSupport(t *testing.T, home string, ed *edition.Edition) string {
	t.Helper()
	return filepath.Join(home, "Library/Application Support", ed.Macos().SettingsBundleID)
}

// macosHostPathsResolve resolves with the launcher's document path (empty for none) and init's edition (nil for none).
func macosHostPathsResolve(path string, ed *edition.Edition, getenv func(string) string) (macos.HostPaths, error) {
	return macos.ResolveHostPaths(macos.HostPathsRequest{HostOptionsPath: path, Edition: ed, Getenv: getenv, ParseJSON: svc.ParseValue})
}

// macosHostPathsWrite writes value as serde_json writes it to path.
func macosHostPathsWrite(t *testing.T, path string, value any) {
	t.Helper()
	data, err := sjson.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
}

func macosHostPathsResources(p macos.HostPaths) string {
	if p.Resources == nil {
		return "<none>"
	}
	return *p.Resources
}

func TestMacosHostPathsTheLaunchersDocumentNamesThePreferencesAndResources(t *testing.T) {
	root := t.TempDir()
	home := filepath.Join(root, "home")
	options := filepath.Join(root, "共享 配置/runtime-options.json")
	if err := os.MkdirAll(filepath.Dir(options), 0o700); err != nil {
		t.Fatal(err)
	}
	state := filepath.Join(root, "state")
	macosHostPathsWrite(t, options, map[string]any{"preferences_directory": state, "resources": filepath.Join(root, "resources")})
	paths, err := macosHostPathsResolve(options, nil, macosHostPathsEnv(home, ""))
	if err != nil {
		t.Fatal(err)
	}
	full := macosHostPathsSupport(t, home, edition.Full())
	if paths.PreferencesDirectory != state || macosHostPathsResources(paths) != filepath.Join(root, "resources") || paths.AccountDirectory != full || paths.StateDirectory != full {
		t.Errorf("paths %+v (resources %s)", paths, macosHostPathsResources(paths))
	}
	if _, err := os.Lstat(home); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("resolving creates nothing: %v", err)
	}
}

func TestMacosHostPathsWithoutALauncherDocumentTheStandardLocatorIsRead(t *testing.T) {
	root := t.TempDir()
	home := filepath.Join(root, "home")
	full := macosHostPathsSupport(t, home, edition.Full())
	locator := filepath.Join(full, macos.LocatorFile)
	_, err := macosHostPathsResolve("", nil, macosHostPathsEnv(home, ""))
	if err == nil || !strings.Contains(err.Error(), "no HostOptions document") {
		t.Fatalf("a missing locator: %v", err)
	}
	if _, err := os.Lstat(home); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("a missing locator is not prepared here: %v", err)
	}
	if err := os.MkdirAll(full, 0o700); err != nil {
		t.Fatal(err)
	}
	// The Tauri shell's document without a preferences directory keeps the preferences beside the locator.
	macosHostPathsWrite(t, locator, map[string]any{"api_version": 1})
	paths, err := macosHostPathsResolve("", nil, macosHostPathsEnv(home, ""))
	if err != nil {
		t.Fatal(err)
	}
	if paths.PreferencesDirectory != full || paths.Resources != nil {
		t.Errorf("paths %+v", paths)
	}
	for _, empty := range []any{nil, ""} {
		macosHostPathsWrite(t, locator, map[string]any{"preferences_directory": empty})
		paths, err := macosHostPathsResolve("", nil, macosHostPathsEnv(home, ""))
		if err != nil || paths.PreferencesDirectory != full {
			t.Errorf("preferences_directory %#v: %+v, %v", empty, paths, err)
		}
	}
}

func TestMacosHostPathsTheEditionPicksTheLocatorAndTheAccountDirectory(t *testing.T) {
	root := t.TempDir()
	home := filepath.Join(root, "home")
	wubi := edition.ByID("wubi")
	if wubi == nil {
		t.Fatal("no wubi edition")
	}
	directory := macosHostPathsSupport(t, home, wubi)
	if err := os.MkdirAll(directory, 0o700); err != nil {
		t.Fatal(err)
	}
	macosHostPathsWrite(t, filepath.Join(directory, macos.LocatorFile), map[string]any{"edition": "wubi"})
	paths, err := macosHostPathsResolve("", wubi, macosHostPathsEnv(home, ""))
	if err != nil {
		t.Fatal(err)
	}
	if paths.AccountDirectory != directory || paths.PreferencesDirectory != directory {
		t.Errorf("paths %+v", paths)
	}
	if directory == macosHostPathsSupport(t, home, edition.Full()) {
		t.Error("wubi shares full's directory")
	}
	// Without an edition from init, the document's edition decides where the account lives.
	options := filepath.Join(root, "runtime-options.json")
	macosHostPathsWrite(t, options, map[string]any{"edition": "wubi", "preferences_directory": filepath.Join(root, "state")})
	paths, err = macosHostPathsResolve(options, nil, macosHostPathsEnv(home, ""))
	if err != nil || paths.AccountDirectory != directory {
		t.Errorf("the document's edition: %+v, %v", paths, err)
	}
	macosHostPathsWrite(t, options, map[string]any{"edition": "no-such-edition"})
	if _, err := macosHostPathsResolve(options, nil, macosHostPathsEnv(home, "")); err == nil {
		t.Error("an unknown edition resolved")
	}
}

func TestMacosHostPathsTheStateOverrideReplacesThePreferencesDirectoryOnly(t *testing.T) {
	root := t.TempDir()
	home := filepath.Join(root, "home")
	options := filepath.Join(root, "runtime-options.json")
	macosHostPathsWrite(t, options, map[string]any{"preferences_directory": filepath.Join(root, "native")})
	state := filepath.Join(root, "explicit-state")
	paths, err := macosHostPathsResolve(options, nil, macosHostPathsEnv(home, state))
	if err != nil {
		t.Fatal(err)
	}
	if paths.PreferencesDirectory != state || paths.AccountDirectory != macosHostPathsSupport(t, home, edition.Full()) {
		t.Errorf("paths %+v", paths)
	}
	_, err = macosHostPathsResolve(options, nil, macosHostPathsEnv(home, "relative"))
	if err == nil || err.Error() != "Runtime preferences directory must be an absolute path" {
		t.Errorf("a relative state directory: %v", err)
	}
}

func TestMacosHostPathsBadDocumentsAndEnvironmentsNeverResolve(t *testing.T) {
	root := t.TempDir()
	home := filepath.Join(root, "home")
	options := filepath.Join(root, "runtime-options.json")
	relative, err := sjson.Marshal(map[string]any{"preferences_directory": "relative"})
	if err != nil {
		t.Fatal(err)
	}
	for _, data := range []string{
		"synthetic-private-config",
		"[]",
		string(relative),
		`{"preferences_directory":42}`,
		strings.Repeat("x", macos.MaxOptionsBytes+1),
	} {
		if err := os.WriteFile(options, []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
		_, err := macosHostPathsResolve(options, nil, macosHostPathsEnv(home, ""))
		if err == nil {
			t.Errorf("%.40q resolved", data)
			continue
		}
		if strings.Contains(err.Error(), "synthetic-private-config") || strings.Contains(err.Error(), root) {
			t.Errorf("the detail quotes the document or a path: %v", err)
		}
	}
	_, err = macosHostPathsResolve(filepath.Join(root, "missing.json"), nil, macosHostPathsEnv(home, ""))
	if err == nil || err.Error() != "Cannot read prepared HostOptions JSON" {
		t.Errorf("a missing launcher document: %v", err)
	}
	if err := os.WriteFile(options, []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := macosHostPathsResolve(options, nil, macosHostPathsEnv("home", "")); err == nil {
		t.Error("a relative HOME resolved")
	}
	if _, err := macosHostPathsResolve(options, nil, func(string) string { return "" }); err == nil {
		t.Error("no HOME resolved")
	}
}

func TestMacosHostPathsSymbolicLinksToTheDocumentAreRefused(t *testing.T) {
	root := t.TempDir()
	home := filepath.Join(root, "home")
	outside := filepath.Join(root, "outside.json")
	macosHostPathsWrite(t, outside, map[string]any{"preferences_directory": filepath.Join(root, "outside-state")})
	full := macosHostPathsSupport(t, home, edition.Full())
	if err := os.MkdirAll(full, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(full, macos.LocatorFile)); err != nil {
		t.Fatal(err)
	}
	if _, err := macosHostPathsResolve("", nil, macosHostPathsEnv(home, "")); err == nil {
		t.Error("a linked locator resolved")
	}
	linked := filepath.Join(root, "linked")
	if err := os.Symlink(root, linked); err != nil {
		t.Fatal(err)
	}
	if _, err := macosHostPathsResolve(filepath.Join(linked, "outside.json"), nil, macosHostPathsEnv(home, "")); err == nil {
		t.Error("a document in a linked directory resolved")
	}
	if _, err := macosHostPathsResolve(outside, nil, macosHostPathsEnv(home, "")); err != nil {
		t.Errorf("the document itself: %v", err)
	}
}
