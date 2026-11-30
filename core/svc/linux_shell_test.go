//go:build linux && !android

package svc

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"msime/core/edition"
	"msime/core/platform/linux"
	"msime/core/wire"
)

// The envelope tests of crates/settings-host/src/linux_shell.rs (open_directory_creates_the_directory_before_the_opener_runs, open_directory_refuses_redirected_and_file_paths, only_https_urls_without_user_information_reach_the_opener, :547-642) and linux_dictionary.rs (is_described_with_one_text_argument, :131-146), with the openers and the speech start injected, so no test runs xdg-open or spd-say; and the resolver the area installs.

// linuxShellTestArea is an area whose system fails the test when it is reached, unless a test replaces a member.
func linuxShellTestArea(t *testing.T, getenv func(string) string) *linuxShellArea {
	t.Helper()
	d := &Deps{Getenv: getenv}
	d.fill()
	return &linuxShellArea{d: d, sys: linuxShellSystem{
		openDirectory: func(path string) bool { t.Errorf("the directory opener ran for %s", path); return false },
		openURL:       func(url string) bool { t.Errorf("the URL opener ran for %s", url); return false },
		startSpeech:   func(program string, _ []string) bool { t.Errorf("spd-say %s started", program); return false },
	}}
}

func linuxShellTestCall(t *testing.T, a *linuxShellArea, method, params string) string {
	t.Helper()
	c := wire.New(wire.Options{})
	a.handle(c)
	env, err := c.Call(context.Background(), method, []byte(params))
	if err != nil {
		t.Fatal(err)
	}
	return string(env)
}

const (
	linuxShellTestOK      = `{"ok":true,"value":null}`
	linuxShellTestStorage = `{"error":"storage","ok":false}`
)

func TestLinuxShellOpenDirectoryCreatesTheDirectoryBeforeTheOpenerRuns(t *testing.T) {
	target := filepath.Join(t.TempDir(), "state & spaces/skins")
	var opened string
	answer := linuxShellOpenDirectoryWith(target, func(path string) bool {
		opened = path
		info, err := os.Stat(path)
		return err == nil && info.IsDir()
	})
	if string(answer) != linuxShellTestOK || opened != target {
		t.Errorf("%s, opened %q", answer, opened)
	}
	if answer := linuxShellOpenDirectoryWith(target, func(string) bool { return false }); string(answer) != linuxShellTestStorage {
		t.Errorf("a failing opener: %s", answer)
	}
}

func TestLinuxShellOpenDirectoryRefusesRedirectedAndFilePaths(t *testing.T) {
	root, outside := t.TempDir(), t.TempDir()
	linked := filepath.Join(root, "linked")
	if err := os.Symlink(outside, linked); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(root, "file")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{filepath.Join(linked, "skins"), filepath.Join(file, "skins"), file} {
		answer := linuxShellOpenDirectoryWith(path, func(string) bool { t.Errorf("the opener ran for %s", path); return true })
		if string(answer) != linuxShellTestStorage {
			t.Errorf("%s: %s", path, answer)
		}
	}
	if _, err := os.Lstat(filepath.Join(outside, "skins")); !os.IsNotExist(err) {
		t.Errorf("created through the link: %v", err)
	}
	a := linuxShellTestArea(t, nil)
	want := `{"detail":"path must be absolute","error":"dispatch_invalid_params","method":"linux.open_directory","ok":false}`
	for _, params := range []string{`{"path":"relative"}`, `{"path":"/` + strings.Repeat("a", linux.ShellMaxPathBytes) + `"}`} {
		if got := linuxShellTestCall(t, a, "linux.open_directory", params); got != want {
			t.Errorf("%.40s: %s", params, got)
		}
	}
}

func TestLinuxShellOnlyHTTPSURLsWithoutUserInformationReachTheOpener(t *testing.T) {
	for _, url := range []string{
		"https://msime.app/",
		"https://msime.app",
		"https://msime.app:8443/feedback?title=a%20b&body=c#top",
		"https://[::1]:8443/path",
		"https://例子.测试/路径",
	} {
		if !linux.ShellExternalURLIsSafe(url) {
			t.Errorf("%s: refused", url)
		}
		var seen string
		answer := linuxShellOpenURLWith(url, func(argument string) bool { seen = argument; return true })
		if string(answer) != linuxShellTestOK || seen != url {
			t.Errorf("%s: %s, the opener got %q", url, answer, seen)
		}
	}
	for _, url := range []string{
		"http://msime.app/",
		"file:///etc/passwd",
		"mailto:someone@example.com",
		"https:///path",
		"https://user:pass@msime.app/",
		"https://msime.app/a b",
		"https://msime.app/\"",
		"https://msime.app/`id`",
		"https://msime.app:99999/",
		"https://:443/",
		"https://a%zz^b/",
		"https://[::1]8443/",
		"https://[::1/",
		"https://msime.app:80x/",
		"-https://msime.app/",
		"",
	} {
		if linux.ShellExternalURLIsSafe(url) {
			t.Errorf("%s: accepted", url)
		}
		answer := linuxShellOpenURLWith(url, func(string) bool { t.Errorf("the opener ran for %s", url); return true })
		if string(answer) != `{"error":"invalid_url","ok":false}` {
			t.Errorf("%s: %s", url, answer)
		}
	}
	if linux.ShellExternalURLIsSafe("https://msime.app/" + strings.Repeat("a", linux.ShellMaxURLBytes)) {
		t.Error("an overlong URL was accepted")
	}
	if answer := linuxShellOpenURLWith("https://msime.app/", func(string) bool { return false }); string(answer) != `{"error":"unavailable","ok":false}` {
		t.Errorf("a failing opener: %s", answer)
	}
}

func TestLinuxShellReadAloudIsDescribedWithOneTextArgument(t *testing.T) {
	a := linuxShellTestArea(t, func(string) string { return "" })
	if got := linuxShellTestCall(t, a, "linux.read_aloud", `{"text":"面试"}`); got != `{"error":"read_aloud_not_english","ok":false}` {
		t.Errorf("面试: %s", got)
	}
	if got := linuxShellTestCall(t, a, "linux.read_aloud", `{"word":"x"}`); !strings.Contains(got, `"error":"dispatch_invalid_params"`) {
		t.Errorf("an unknown member: %s", got)
	}
	c := wire.New(wire.Options{})
	a.handle(c)
	for _, spec := range []struct{ method, arg string }{{"linux.read_aloud", "text"}, {"linux.open_directory", "path"}, {"linux.open_url", "url"}} {
		m, ok := c.Lookup(spec.method)
		if !ok || m.Shape != wire.ShapeMulti || m.Job != wire.JobNever || !reflect.DeepEqual(m.Args, []wire.Arg{{Name: spec.arg, Enc: wire.EncText}}) {
			t.Errorf("%s described %+v", spec.method, m)
		}
	}
}

func TestLinuxShellReadAloudStartsSpdSayFromThePathWithTheEnglishPart(t *testing.T) {
	bin := t.TempDir()
	program := filepath.Join(bin, linux.ReadAloudProgram)
	if err := os.WriteFile(program, []byte("#!/bin/sh\nexit 0\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	path := map[string]string{"PATH": bin}
	a := linuxShellTestArea(t, func(key string) string { return path[key] })
	var started []string
	a.sys.startSpeech = func(p string, arguments []string) bool {
		started = append([]string{p}, arguments...)
		return true
	}
	if got := linuxShellTestCall(t, a, "linux.read_aloud", `{"text":"  interview "}`); got != linuxShellTestOK {
		t.Errorf("interview: %s", got)
	}
	if want := []string{program, "-l", "en", "interview"}; !reflect.DeepEqual(started, want) {
		t.Errorf("started %v, want %v", started, want)
	}
	a.sys.startSpeech = func(string, []string) bool { return false }
	if got := linuxShellTestCall(t, a, "linux.read_aloud", `{"text":"interview"}`); got != `{"error":"read_aloud_failed","ok":false}` {
		t.Errorf("a start that fails: %s", got)
	}
	path["PATH"] = filepath.Join(bin, "empty")
	if got := linuxShellTestCall(t, a, "linux.read_aloud", `{"text":"interview"}`); got != `{"error":"read_aloud_unavailable","ok":false}` {
		t.Errorf("without spd-say: %s", got)
	}
	want := `{"detail":"text is too long","error":"dispatch_invalid_params","method":"linux.read_aloud","ok":false}`
	if got := linuxShellTestCall(t, a, "linux.read_aloud", `{"text":"`+strings.Repeat("a", linux.ReadAloudMaxTextBytes+1)+`"}`); got != want {
		t.Errorf("too long: %s", got)
	}
}

func TestLinuxShellTheAreaResolvesTheLinuxHostPaths(t *testing.T) {
	home := filepath.Join(t.TempDir(), "home")
	a := linuxShellTestArea(t, func(key string) string { return map[string]string{"HOME": home}[key] })
	paths, err := a.hostPaths(HostParams{Edition: edition.Full()})
	want := filepath.Join(home, ".local/share", edition.Full().Linux().TauriIdentifier)
	if err != nil || paths.PreferencesDirectory != want || paths.AccountDirectory != want || paths.StateDirectory != want || paths.Resources != nil {
		t.Errorf("%+v, %v; want %s", paths, err, want)
	}
	if _, err := a.hostPaths(HostParams{Edition: edition.Full(), HostOptionsPath: "/"}); err == nil || err.Error() != "Cannot read runtime options for shared state" {
		t.Errorf("a document without a file name: %v", err)
	}
}
