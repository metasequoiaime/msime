//go:build darwin

package svc

import (
	"msime/core/edition"
	"msime/core/platform/macos"
	"path/filepath"
	"testing"
)

func desktopMonitorTestLookup(values map[string]string) func(string) (string, bool) {
	return func(key string) (string, bool) { value, ok := values[key]; return value, ok }
}

func TestDesktopMonitorOwnsInstalledHostOnlyForPackagedStandardLaunch(t *testing.T) {
	home := t.TempDir()
	identity := edition.Full().Macos()
	locator := filepath.Join(home, "Library/Application Support", identity.SettingsBundleID, "runtime-options.json")
	lookup := desktopMonitorTestLookup(map[string]string{"HOME": home, "MSIME_CLIENT_HOST_OPTIONS": locator})
	if got := desktopMonitorOwnedIdentity(HostParams{HostOptionsPath: locator}, lookup, "/synthetic/Settings.app/Contents/MacOS/settings"); got != identity {
		t.Fatal(got)
	}
	if got := desktopMonitorOwnedIdentity(HostParams{}, desktopMonitorTestLookup(map[string]string{"HOME": home}), "/synthetic/Settings.app/Contents/MacOS/settings"); got != identity {
		t.Fatal(got)
	}
}

func TestDesktopMonitorNeverOwnsInstalledHostForIsolatedRuns(t *testing.T) {
	home := t.TempDir()
	packaged := "/synthetic/Settings.app/Contents/MacOS/settings"
	for _, values := range []map[string]string{{}, {"HOME": "relative"}, {"HOME": home, "MSIME_IBUS_OPTIONS": ""}, {"HOME": home, "MSIME_CLIENT_STATE_DIR": "/synthetic/state"}, {"HOME": home, "MSIME_CLIENT_HOST_OPTIONS": "/synthetic/options.json"}, {"HOME": home, "MSIME_CLIENT_HOST_OPTIONS": ""}} {
		if got := desktopMonitorOwnedIdentity(HostParams{}, desktopMonitorTestLookup(values), packaged); got != nil {
			t.Fatal(values)
		}
	}
	if got := desktopMonitorOwnedIdentity(HostParams{}, desktopMonitorTestLookup(map[string]string{"HOME": home}), "/synthetic/target/debug/settings"); got != nil {
		t.Fatal(got)
	}
}

func TestDesktopMonitorRecognizesPackagedExecutables(t *testing.T) {
	for _, path := range []string{"/synthetic/Settings.app/Contents/MacOS/settings"} {
		if !macos.IsBundleExecutable(path) {
			t.Fatal(path)
		}
	}
	for _, path := range []string{"x", "/synthetic/Contents/MacOS/settings", "/synthetic/Settings.app/Contents/Resources/settings"} {
		if macos.IsBundleExecutable(path) {
			t.Fatal(path)
		}
	}
}
