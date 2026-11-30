//go:build darwin && !ios

package platform

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestLegacyApplicationPrefersTheEnclosingTauriApp(t *testing.T) {
	root := t.TempDir()
	host := filepath.Join(root, "水杉 设置.app")
	exe := filepath.Join(host, "Contents", "Helpers", "msime-settings-nsgo.app", "Contents", "MacOS", "msime-settings-nsgo")
	if err := os.MkdirAll(filepath.Dir(exe), 0o755); err != nil {
		t.Fatal(err)
	}
	getenv := func(key string) string {
		if key == EnvLegacyBundleID {
			return "app.msime.wubi.macos"
		}
		return ""
	}
	// Without the outer bundle's Info.plist the path only looks like a packaged app.
	if got := legacyApplication(exe, getenv); !slices.Equal(got, []string{"-b", "app.msime.wubi.macos"}) {
		t.Fatalf("legacyApplication without Info.plist = %q", got)
	}
	if err := os.WriteFile(filepath.Join(host, "Contents", "Info.plist"), []byte("<plist/>"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := legacyApplication(exe, getenv); !slices.Equal(got, []string{"-a", host}) {
		t.Fatalf("legacyApplication = %q, want the enclosing %s", got, host)
	}
}

func TestLegacyApplicationFallsBackToTheBundleIdentifier(t *testing.T) {
	none := func(string) string { return "" }
	for _, exe := range []string{
		"",
		"relative/msime-settings-nsgo.app/Contents/MacOS/msime-settings-nsgo",
		"/Applications/msime-settings-nsgo.app/Contents/MacOS/msime-settings-nsgo",
		"/x/Tauri.app/Contents/Resources/msime-settings-nsgo.app/Contents/MacOS/msime-settings-nsgo",
		"/x/Tauri/Contents/Helpers/msime-settings-nsgo.app/Contents/MacOS/msime-settings-nsgo",
	} {
		if got := legacyApplication(exe, none); !slices.Equal(got, []string{"-b", defaultLegacyBundleID}) {
			t.Errorf("legacyApplication(%q) = %q, want the full edition's", exe, got)
		}
	}
	for _, id := range []string{"-a/Applications/Evil.app", ".hidden", "app.msime macos", "app.msime.macos\n", "应用"} {
		got := legacyApplication("", func(key string) string {
			if key == EnvLegacyBundleID {
				return id
			}
			return ""
		})
		if !slices.Equal(got, []string{"-b", defaultLegacyBundleID}) {
			t.Errorf("legacyApplication with %s=%q = %q, want the identifier refused", EnvLegacyBundleID, id, got)
		}
	}
}

func TestMacShellCapabilities(t *testing.T) {
	s := &macShell{legacy: []string{"-b", defaultLegacyBundleID}}
	for _, c := range []Capability{CanOpenPanel, CanOpenLegacy, CanOpenURL, CanOpenDirectory} {
		if !s.Can(c) {
			t.Errorf("Can(%d) = false", c)
		}
	}
	if s.Can(CanCallNative) {
		t.Error("macOS has no native.* host")
	}
	if err := s.OpenDirectory(t.Context(), "relative"); err == nil {
		t.Error("OpenDirectory accepted a relative path")
	}
	if err := s.OpenLegacy(t.Context(), "settings:a:b"); err == nil {
		t.Error("OpenLegacy accepted a malformed route")
	}
}

// fakeCore answers macos.open_directory with err and records the paths it was asked for.
type fakeCore struct {
	err   error
	paths []string
}

func (c *fakeCore) Has(method string) bool { return method == methodOpenDirectory }

func (c *fakeCore) Call(_ context.Context, method string, params, out any) error {
	if method != methodOpenDirectory || out != nil {
		return fmt.Errorf("unexpected call %s", method)
	}
	c.paths = append(c.paths, params.(map[string]string)["path"])
	return c.err
}

func TestOpenDirectoryLeavesCreatingAndCheckingTheFolderToTheCore(t *testing.T) {
	s := &macShell{legacy: []string{"-b", defaultLegacyBundleID}}
	// Through a symbolic link, the core refuses the folder with storage; the shell must not open it another way.
	refused := errors.New("storage")
	c := &fakeCore{err: refused}
	Bind(s, c)
	dir := filepath.Join(t.TempDir(), "skins")
	if err := s.OpenDirectory(t.Context(), dir); !errors.Is(err, refused) {
		t.Fatalf("OpenDirectory = %v, want the core's storage error", err)
	}
	c.err = nil
	if err := s.OpenDirectory(t.Context(), dir); err != nil {
		t.Fatalf("OpenDirectory = %v", err)
	}
	if !slices.Equal(c.paths, []string{dir, dir}) {
		t.Errorf("macos.open_directory paths %q, want %q twice", c.paths, dir)
	}
	if _, err := os.Lstat(dir); !os.IsNotExist(err) {
		t.Errorf("the shell created %s itself: %v", dir, err)
	}
	if err := s.OpenDirectory(t.Context(), "relative"); err == nil || len(c.paths) != 2 {
		t.Error("a relative path reached the core")
	}
}
