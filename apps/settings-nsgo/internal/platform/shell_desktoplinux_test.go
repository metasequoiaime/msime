//go:build linux && !android

package platform

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"msime/settings-nsgo/internal/hostenv"
)

// fakeCore is a connected core that records its calls.
type fakeCore struct {
	methods map[string]bool
	calls   []string
	err     error
}

func (c *fakeCore) Has(method string) bool { return c.methods[method] }

func (c *fakeCore) Call(_ context.Context, method string, params, _ any) error {
	c.calls = append(c.calls, fmt.Sprintf("%s %v", method, params))
	return c.err
}

// fakeLegacy writes a stand-in for msime-linux-desktop into dir that records its arguments and the variables the shell must and must not pass in record, then exits with code.
func fakeLegacy(t *testing.T, dir, record string, code int) string {
	t.Helper()
	path := filepath.Join(dir, legacyBinary)
	script := fmt.Sprintf("#!/bin/sh\nprintf '%%s|%%s|%%s|%%s\\n' \"$*\" \"${%s-unset}\" \"${%s-unset}\" \"${%s-unset}\" > %q\nexit %d\n",
		hostenv.EnvHostLibrary, hostenv.EnvBridge, hostenv.EnvHostOptions, record, code)
	if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestLinuxShellStartsTheTauriShellOnTheRoute(t *testing.T) {
	dir := t.TempDir()
	record := filepath.Join(dir, "record")
	t.Setenv(hostenv.EnvHostLibrary, "/usr/lib/msime-client/libmsime_host_api.so")
	t.Setenv(hostenv.EnvBridge, "/tmp/bridge")
	t.Setenv(hostenv.EnvHostOptions, "/home/u/.config/msime-client/runtime-options.json")
	s := &linuxShell{legacy: fakeLegacy(t, dir, record, 0)}
	for _, c := range []Capability{CanOpenPanel, CanOpenLegacy, CanOpenURL, CanOpenDirectory} {
		if !s.Can(c) {
			t.Errorf("Can(%d) = false", c)
		}
	}
	if s.Can(CanCallNative) {
		t.Error("desktop Linux has no native.* host")
	}
	for _, tc := range []struct {
		open  func(context.Context, string) error
		route string
	}{{s.OpenLegacy, "settings:skin"}, {s.OpenPanel, "handwriting"}} {
		if err := tc.open(t.Context(), tc.route); err != nil {
			t.Fatalf("open %s: %v", tc.route, err)
		}
		got, err := os.ReadFile(record)
		if err != nil {
			t.Fatal(err)
		}
		// The route is the one argument; the launcher's host options pass through, this app's own variables do not.
		want := "--route=" + tc.route + "|unset|unset|/home/u/.config/msime-client/runtime-options.json\n"
		if string(got) != want {
			t.Errorf("the Tauri shell got %q, want %q", got, want)
		}
	}
	if err := s.OpenLegacy(t.Context(), "settings:a:b"); err == nil {
		t.Error("OpenLegacy accepted a malformed route")
	}
	if err := s.OpenLegacy(t.Context(), "settings; rm -rf ~"); !errors.Is(err, hostenv.ErrRouteChar) {
		t.Errorf("OpenLegacy with a shell word = %v", err)
	}
}

func TestLinuxShellReportsATauriShellThatFailsAtOnce(t *testing.T) {
	dir := t.TempDir()
	s := &linuxShell{legacy: fakeLegacy(t, dir, filepath.Join(dir, "record"), 3)}
	if err := s.OpenLegacy(t.Context(), "settings"); err == nil {
		t.Error("a Tauri shell that exited 3 counted as started")
	}
	// One still running after the check has opened its window.
	slow := filepath.Join(dir, "slow")
	if err := os.WriteFile(slow, []byte("#!/bin/sh\nsleep 2\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	s.legacy = slow
	start := time.Now()
	if err := s.OpenPanel(t.Context(), "emoji"); err != nil {
		t.Fatalf("a running Tauri shell: %v", err)
	}
	if d := time.Since(start); d > legacyStartCheck+time.Second {
		t.Errorf("OpenPanel waited %v for a shell that keeps running", d)
	}
}

func TestLinuxShellWithoutTheTauriShell(t *testing.T) {
	s := &linuxShell{}
	if s.Can(CanOpenPanel) || s.Can(CanOpenLegacy) {
		t.Error("panels offered without msime-linux-desktop")
	}
	if err := s.OpenPanel(t.Context(), "emoji"); !errors.Is(err, ErrUnavailable) {
		t.Errorf("OpenPanel = %v, want ErrUnavailable", err)
	}
}

func TestLinuxShellOpensThroughTheCore(t *testing.T) {
	c := &fakeCore{methods: map[string]bool{methodLinuxOpenDirectory: true, methodLinuxOpenURL: true}}
	s := &linuxShell{}
	Bind(s, c)
	dir := filepath.Join(t.TempDir(), "skins")
	if err := s.OpenDirectory(t.Context(), dir); err != nil {
		t.Fatal(err)
	}
	if err := s.OpenURL(t.Context(), "https://msime.app/help"); err != nil {
		t.Fatal(err)
	}
	want := []string{
		fmt.Sprintf("%s map[path:%s]", methodLinuxOpenDirectory, dir),
		methodLinuxOpenURL + " map[url:https://msime.app/help]",
	}
	if !slices.Equal(c.calls, want) {
		t.Errorf("core calls = %q, want %q", c.calls, want)
	}
	if err := s.OpenDirectory(t.Context(), "relative"); err == nil || len(c.calls) != 2 {
		t.Errorf("a relative directory reached the core: %v", err)
	}
	c.err = errors.New("rust: storage")
	if err := s.OpenDirectory(t.Context(), dir); err == nil || !strings.Contains(err.Error(), "storage") {
		t.Errorf("a refused directory = %v", err)
	}
}

func TestLinuxShellFallsBackToXDGOpenForAnExistingDirectory(t *testing.T) {
	bin := t.TempDir()
	record := filepath.Join(bin, "record")
	if err := os.WriteFile(filepath.Join(bin, opener), []byte(fmt.Sprintf("#!/bin/sh\nprintf %%s \"$1\" > %q\n", record)), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	s := &linuxShell{}
	dir := t.TempDir()
	if err := s.OpenDirectory(t.Context(), dir); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(record); string(got) != dir {
		t.Errorf("xdg-open got %q, want %q", got, dir)
	}
	if err := s.OpenDirectory(t.Context(), filepath.Join(dir, "missing")); err == nil {
		t.Error("the fallback opened a directory that does not exist")
	}
}

func TestFindLegacyPrefersTheOneBesideTheExecutable(t *testing.T) {
	dir := t.TempDir()
	exe := filepath.Join(dir, "msime-linux-settings-nsgo")
	lookPath := func(string) (string, error) { return "/usr/bin/" + legacyBinary, nil }
	if got, err := findLegacy(exe, lookPath); err != nil || got != "/usr/bin/"+legacyBinary {
		t.Errorf("findLegacy without a sibling = %q, %v", got, err)
	}
	// A sibling that is not executable is not the shell.
	beside := filepath.Join(dir, legacyBinary)
	if err := os.WriteFile(beside, []byte("#!/bin/sh\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got, _ := findLegacy(exe, lookPath); got == beside {
		t.Error("findLegacy took a sibling that is not executable")
	}
	if err := os.Chmod(beside, 0o755); err != nil {
		t.Fatal(err)
	}
	if got, err := findLegacy(exe, lookPath); err != nil || got != beside {
		t.Errorf("findLegacy = %q, %v, want %s", got, err, beside)
	}
	missing := func(string) (string, error) { return "", errors.New("not found") }
	if _, err := findLegacy("", missing); err == nil {
		t.Error("findLegacy found a shell nowhere")
	}
}

func TestLegacyEnvironDropsOnlyThisAppsVariables(t *testing.T) {
	got := legacyEnviron([]string{
		"HOME=/home/u",
		hostenv.EnvHostLibrary + "=/usr/lib/msime-client/libmsime_host_api.so",
		hostenv.EnvBridge + "=/tmp/bridge",
		hostenv.EnvHostLibrary + "_EXTRA=kept",
		hostenv.EnvHostOptions + "=/o.json",
		"WEBKIT_DISABLE_DMABUF_RENDERER=1",
	})
	want := []string{"HOME=/home/u", hostenv.EnvHostLibrary + "_EXTRA=kept", hostenv.EnvHostOptions + "=/o.json", "WEBKIT_DISABLE_DMABUF_RENDERER=1"}
	if !slices.Equal(got, want) {
		t.Errorf("legacyEnviron = %q, want %q", got, want)
	}
}
