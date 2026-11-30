//go:build linux && !android

package linux

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"msime/core/base/sjson"
	"msime/core/edition"
)

// The ports of the tests of crates/client-services/src/linux_setup.rs that exercise this package (the report-line, reporting and download-list tests are core/svc's, beside the code they test), plus the cancellation and orphan tests the Go context adds.

// linuxSetupTestScript writes an executable stand-in for the setup script into directory, as the Rust script helper does (linux_setup.rs:891-896). It is only used where nothing executes it: a test that writes an executable and execs it races every fork in the binary (ETXTBSY).
func linuxSetupTestScript(t *testing.T, directory, body string) string {
	t.Helper()
	path := filepath.Join(directory, SetupProgramName())
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+body+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}

// linuxSetupTestShell runs body through /bin/sh -c with arguments as $1, $2, ... instead of an executable written first (linux_setup.rs:898-903).
func linuxSetupTestShell(body string, arguments ...string) (string, []string) {
	return "/bin/sh", append([]string{"-c", body, "sh"}, arguments...)
}

// linuxSetupTestLines collects what SetupRun emits.
type linuxSetupTestLines struct {
	mu    sync.Mutex
	lines []SetupLine
}

func (l *linuxSetupTestLines) emit(line SetupLine) {
	l.mu.Lock()
	l.lines = append(l.lines, line)
	l.mu.Unlock()
}

func (l *linuxSetupTestLines) sorted() []SetupLine {
	l.mu.Lock()
	defer l.mu.Unlock()
	out := slices.Clone(l.lines)
	sort.Slice(out, func(i, j int) bool {
		if out[i].Error != out[j].Error {
			return out[i].Error
		}
		return out[i].Text < out[j].Text
	})
	return out
}

func linuxSetupTestCode(err error) string {
	if err == nil {
		return ""
	}
	return SetupErrorCode(err)
}

// linuxSetupTestMode sets path's permission bits.
func linuxSetupTestMode(t *testing.T, path string, mode os.FileMode) {
	t.Helper()
	if err := os.Chmod(path, mode); err != nil {
		t.Fatal(err)
	}
}

func TestLinuxSetupInputMethodSettingsOpenTheToolThatEditsTheReportedList(t *testing.T) {
	type command struct {
		program   string
		arguments []string
		ok        bool
	}
	run := func(status any, version func() (string, bool)) command {
		program, arguments, ok := SetupInputMethodSettingsCommand(status, version)
		return command{program, arguments, ok}
	}
	versionOf := func(v string, ok bool) func() (string, bool) {
		return func() (string, bool) { return v, ok }
	}
	gnome := map[string]any{"host": "ibus", "list": "gnome", "enabled": false}
	// GNOME enables IBus input methods only through its input sources; ibus-setup only edits the preloaded engines (2026-10-25 Ubuntu 24.04 acceptance).
	if got := run(gnome, versionOf("gnome-control-center 46.0\n", true)); !reflect.DeepEqual(got, command{setupGnomeSettings, []string{"keyboard"}, true}) {
		t.Errorf("GNOME 46 = %+v", got)
	}
	// Before GNOME 40 the input sources were in the Region & Language panel.
	if got := run(map[string]any{"host": "ibus", "list": "gnome"}, versionOf("gnome-control-center 3.36.8", true)); !reflect.DeepEqual(got, command{setupGnomeSettings, []string{"region"}, true}) {
		t.Errorf("GNOME 3.36 = %+v", got)
	}
	// A version that cannot be read opens the current Keyboard panel.
	for _, version := range []func() (string, bool){versionOf("", false), versionOf("", true), versionOf("gnome-control-center 46.alpha", true), versionOf("unexpected", true)} {
		if got := run(map[string]any{"host": "ibus", "list": "gnome"}, version); !reflect.DeepEqual(got, command{setupGnomeSettings, []string{"keyboard"}, true}) {
			t.Errorf("unreadable version = %+v", got)
		}
	}
	// Other desktops and Fcitx5 are unchanged and never ask GNOME's settings for a version.
	unexpected := func() (string, bool) {
		t.Fatal("only GNOME input sources need the version")
		return "", false
	}
	for status, want := range map[string]command{
		`{"host":"ibus","list":"ibus"}`:     {"ibus-setup", []string{}, true},
		`{"host":"ibus"}`:                   {"ibus-setup", []string{}, true},
		`{"host":"fcitx5","list":"fcitx5"}`: {"fcitx5-configtool", []string{}, true},
		`{"host":null}`:                     {"", nil, false},
	} {
		var value any
		if err := sjson.Unmarshal([]byte(status), &value); err != nil {
			t.Fatal(err)
		}
		if got := run(value, unexpected); !reflect.DeepEqual(got, want) {
			t.Errorf("%s = %+v, want %+v", status, got, want)
		}
	}
}

func TestLinuxSetupTheCopyBesideTheBinaryWinsOverPath(t *testing.T) {
	root := t.TempDir()
	installed := filepath.Join(root, "bin")
	other := filepath.Join(root, "other")
	for _, directory := range []string{installed, other} {
		if err := os.MkdirAll(directory, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	onPath := linuxSetupTestScript(t, other, "true")
	search := "relative:" + other
	if got, ok := SetupFindProgram(SetupProgramName(), installed, search); !ok || got != onPath {
		t.Errorf("on PATH = %q %v, want %q", got, ok, onPath)
	}
	beside := linuxSetupTestScript(t, installed, "true")
	if got, ok := SetupFindProgram(SetupProgramName(), installed, search); !ok || got != beside {
		t.Errorf("beside = %q %v, want %q", got, ok, beside)
	}
	if got, ok := SetupFindProgram(SetupProgramName(), "", ""); ok {
		t.Errorf("nothing = %q", got)
	}
}

func TestLinuxSetupStatusDistinguishesMissingPreparedAndOccupiedState(t *testing.T) {
	root := t.TempDir()
	options := filepath.Join(root, "msime-client", "runtime-options.json")
	program := "/usr/bin/msime-linux-setup"
	missing := SetupStatusFor(options, "")
	if missing.Prepared || missing.DirectoryOccupied || missing.SetupAvailable {
		t.Errorf("missing = %+v", missing)
	}
	if err := os.MkdirAll(filepath.Dir(options), 0o700); err != nil {
		t.Fatal(err)
	}
	if occupied := SetupStatusFor(options, program); occupied.Prepared || !occupied.DirectoryOccupied || !occupied.SetupAvailable {
		t.Errorf("occupied = %+v", occupied)
	}
	if err := os.WriteFile(options, []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	prepared := SetupStatusFor(options, program)
	if !prepared.Prepared || prepared.DirectoryOccupied {
		t.Errorf("prepared = %+v", prepared)
	}
	if prepared.StateDirectory == nil || *prepared.StateDirectory != filepath.Join(root, "msime-client") {
		t.Errorf("state directory = %v", prepared.StateDirectory)
	}
}

func TestLinuxSetupStatusSerializesWithTheNamesTheSettingsPagesRead(t *testing.T) {
	got, err := sjson.Marshal(SetupStatusFor("", ""))
	if err != nil {
		t.Fatal(err)
	}
	// serde_json::to_value of the Rust status: every member, sorted.
	const want = `{"dictionaryOutdated":false,"directoryOccupied":false,"notes":[],"prepared":false,"registration":null,"setupAvailable":false,"stateDirectory":null}`
	if string(got) != want {
		t.Errorf("status = %s, want %s", got, want)
	}
	host := "fcitx5"
	got, err = sjson.Marshal(SetupRegistration{Host: &host, Registered: true})
	if err != nil || string(got) != `{"host":"fcitx5","registered":true}` {
		t.Errorf("registration = %s, %v", got, err)
	}
}

func TestLinuxSetupStatusLetsSetupContinueOverTheInstallerAnonymousAccount(t *testing.T) {
	root := t.TempDir()
	directory := filepath.Join(root, "msime-client")
	options := filepath.Join(directory, "runtime-options.json")
	program := "/usr/bin/msime-linux-setup"
	if err := os.MkdirAll(directory, 0o700); err != nil {
		t.Fatal(err)
	}
	linuxSetupTestMode(t, directory, 0o700)
	for _, name := range setupAnonymousAccountFiles {
		if err := os.WriteFile(filepath.Join(directory, name), []byte("{}"), 0o600); err != nil {
			t.Fatal(err)
		}
		linuxSetupTestMode(t, filepath.Join(directory, name), 0o600)
	}
	if status := SetupStatusFor(options, program); status.Prepared || status.DirectoryOccupied {
		t.Errorf("anonymous account only = %+v", status)
	}
	// msime-linux-prepare refuses state other users can read, so the page cannot offer setup over it either.
	session := filepath.Join(directory, "anonymous-session.json")
	linuxSetupTestMode(t, session, 0o644)
	if !SetupStatusFor(options, program).DirectoryOccupied {
		t.Error("a readable session file is not occupied")
	}
	linuxSetupTestMode(t, session, 0o600)
	linuxSetupTestMode(t, directory, 0o755)
	if !SetupStatusFor(options, program).DirectoryOccupied {
		t.Error("a readable directory is not occupied")
	}
	linuxSetupTestMode(t, directory, 0o700)
	preferences := filepath.Join(directory, "preferences.json")
	if err := os.WriteFile(preferences, []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	if !SetupStatusFor(options, program).DirectoryOccupied {
		t.Error("preferences are not occupied")
	}
	if err := os.Remove(preferences); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(directory, "anonymous-session.json.d"), 0o700); err != nil {
		t.Fatal(err)
	}
	if !SetupStatusFor(options, program).DirectoryOccupied {
		t.Error("a directory entry is not occupied")
	}
}

func TestLinuxSetupStatusDoesNotTreatASymlinkedLocatorAsPrepared(t *testing.T) {
	root := t.TempDir()
	options := filepath.Join(root, "msime-client", "runtime-options.json")
	if err := os.MkdirAll(filepath.Dir(options), 0o700); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(root, "outside.json")
	if err := os.WriteFile(outside, []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, options); err != nil {
		t.Fatal(err)
	}
	status := SetupStatusFor(options, "")
	if status.Prepared || !status.DirectoryOccupied {
		t.Errorf("symlinked locator = %+v", status)
	}
}

func TestLinuxSetupConfigHomeFollowsXDGAndIgnoresRelativeValues(t *testing.T) {
	if got, ok := SetupConfigHome("/xdg", "/home/user"); !ok || got != "/xdg" {
		t.Errorf("xdg = %q %v", got, ok)
	}
	if got, ok := SetupConfigHome("relative", "/home/user"); !ok || got != "/home/user/.config" {
		t.Errorf("relative xdg = %q %v", got, ok)
	}
	if got, ok := SetupConfigHome("", "relative"); ok {
		t.Errorf("relative home = %q", got)
	}
}

func TestLinuxSetupDictionaryOutdatedFollowsTheGuideMarkerOncePrepared(t *testing.T) {
	root := t.TempDir()
	markers := SetupDictionaryOutdatedMarkers("msime-client", filepath.Join(root, "runtime"), "", filepath.Join(root, "home"))
	want := []string{filepath.Join(root, "runtime/msime-client/dictionary-outdated"), filepath.Join(root, "home/.cache/msime-client/dictionary-outdated")}
	if !reflect.DeepEqual(markers, want) {
		t.Fatalf("markers = %v, want %v", markers, want)
	}
	// Each edition's guide script is rewritten to write to the edition's own directory (edition_linux.py's CLIENT_DIRECTORY rule) and this reads the same one: two editions installed side by side each see their own marker, and an update only removes its own.
	var editionMarkers []string
	for _, e := range edition.All() {
		if linux := e.Linux(); linux != nil {
			editionMarkers = append(editionMarkers, SetupDictionaryOutdatedMarkers(linux.ClientDirectory, filepath.Join(root, "runtime"), "", "")...)
		}
	}
	count := len(editionMarkers)
	if count <= 1 {
		t.Fatalf("%d editions with Linux markers", count)
	}
	for _, marker := range editionMarkers {
		if filepath.Base(marker) != "dictionary-outdated" {
			t.Errorf("marker %s", marker)
		}
	}
	sort.Strings(editionMarkers)
	if len(slices.Compact(editionMarkers)) != count {
		t.Errorf("editions share a marker: %v", editionMarkers)
	}
	// Relative paths do not count, as in the guide script.
	if got := SetupDictionaryOutdatedMarkers("msime-client", "relative", "relative", ""); len(got) != 0 {
		t.Errorf("relative markers = %v", got)
	}
	options := filepath.Join(root, "config/msime-client/runtime-options.json")
	if err := os.MkdirAll(filepath.Dir(options), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(options, []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	prepared := SetupStatusFor(options, "")
	if SetupWithDictionaryOutdated(prepared, markers).DictionaryOutdated {
		t.Error("outdated without a marker")
	}
	if err := os.MkdirAll(filepath.Dir(markers[1]), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(markers[1], nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if !SetupWithDictionaryOutdated(prepared, markers).DictionaryOutdated {
		t.Error("not outdated with the cache marker")
	}
	// Before setup the first setup brings the current dictionary anyway, so no update is offered.
	if SetupWithDictionaryOutdated(SetupStatusFor(filepath.Join(root, "missing/runtime-options.json"), ""), markers).DictionaryOutdated {
		t.Error("outdated before setup")
	}
	SetupRemoveMarkers(markers)
	if _, err := os.Lstat(markers[1]); !os.IsNotExist(err) {
		t.Errorf("marker after removal: %v", err)
	}
}

func TestLinuxSetupDictionaryUpdateRunsTheSameUpdateAsTheTerminalCommand(t *testing.T) {
	if got := SetupUpdateArguments("/home/user/.config/msime-client"); !reflect.DeepEqual(got, []string{"--state", "/home/user/.config/msime-client", "--update", "--download"}) {
		t.Errorf("update arguments = %v", got)
	}
}

func TestLinuxSetupDownloadIsOnlyRequestedWhenTheUserAllowedIt(t *testing.T) {
	state := "/home/user/.config/msime-client"
	if got := SetupArguments(state, false, false); !reflect.DeepEqual(got, []string{"--state", state}) {
		t.Errorf("without download = %v", got)
	}
	if got := SetupArguments(state, true, false); !reflect.DeepEqual(got, []string{"--state", state, "--download"}) {
		t.Errorf("with download = %v", got)
	}
}

func TestLinuxSetupCloudCandidatesAreOnlyRequestedWhenTheUserAllowedThem(t *testing.T) {
	state := "/home/user/.config/msime-client"
	if got := SetupArguments(state, false, true); !reflect.DeepEqual(got, []string{"--state", state, "--cloud-candidates"}) {
		t.Errorf("cloud candidates = %v", got)
	}
}

func TestLinuxSetupLongLinesAreCutAndLineEndingsRemoved(t *testing.T) {
	long := strings.Repeat("x", setupMaxLineBytes+10)
	var lines []string
	SetupReadLines(strings.NewReader("first\r\n"+long+"\nlast"), func(line string) { lines = append(lines, line) })
	want := []string{"first", strings.Repeat("x", setupMaxLineBytes), strings.Repeat("x", 10), "last"}
	if !reflect.DeepEqual(lines, want) {
		t.Errorf("lines = %q", lines)
	}
	// Invalid UTF-8 is replaced as String::from_utf8_lossy replaces it: one U+FFFD per maximal invalid subpart.
	lines = nil
	SetupReadLines(strings.NewReader("a\xe2\x82b\xffc\n"), func(line string) { lines = append(lines, line) })
	if !reflect.DeepEqual(lines, []string{"a�b�c"}) {
		t.Errorf("lossy = %q", lines)
	}
}

func TestLinuxSetupOutputIsStreamedWithItsChannelAndFailureIsReported(t *testing.T) {
	arguments := SetupArguments("/state", false, true)
	program, streaming := linuxSetupTestShell(`echo "state $2"; echo problem >&2`, arguments...)
	var lines linuxSetupTestLines
	if err := SetupRun(context.Background(), program, streaming, 10*time.Second, lines.emit); err != nil {
		t.Fatal(err)
	}
	if got := lines.sorted(); !reflect.DeepEqual(got, []SetupLine{{"problem", true}, {"state /state", false}}) {
		t.Errorf("lines = %+v", got)
	}
	failing, failingArguments := linuxSetupTestShell("exit 1", arguments...)
	if code := linuxSetupTestCode(SetupRun(context.Background(), failing, failingArguments, 10*time.Second, func(SetupLine) {})); code != "setup_failed" {
		t.Errorf("failing = %q", code)
	}
	hanging, hangingArguments := linuxSetupTestShell("exec sleep 30", arguments...)
	if code := linuxSetupTestCode(SetupRun(context.Background(), hanging, hangingArguments, 200*time.Millisecond, func(SetupLine) {})); code != "setup_timeout" {
		t.Errorf("hanging = %q", code)
	}
	if code := linuxSetupTestCode(SetupRun(context.Background(), "/nonexistent/msime-linux-setup", nil, time.Second, func(SetupLine) {})); code != "setup_unavailable" {
		t.Errorf("missing = %q", code)
	}
}

func TestLinuxSetupLinesArriveWhileTheScriptStillRuns(t *testing.T) {
	// The second line is printed only after the first one was seen, so a runner that buffered until exit would time out.
	seen := filepath.Join(t.TempDir(), "seen")
	program, arguments := linuxSetupTestShell(`echo first; i=0; while [ ! -e "$1" ] && [ $i -lt 100 ]; do sleep 0.05; i=$((i+1)); done; [ -e "$1" ] && echo second`, seen)
	var mu sync.Mutex
	var lines []string
	err := SetupRun(context.Background(), program, arguments, 10*time.Second, func(line SetupLine) {
		if line.Text == "first" {
			if err := os.WriteFile(seen, nil, 0o600); err != nil {
				t.Error(err)
			}
		}
		mu.Lock()
		lines = append(lines, line.Text)
		mu.Unlock()
	})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(lines, []string{"first", "second"}) {
		t.Errorf("lines = %q", lines)
	}
}

// linuxSetupTestAlive reports whether pid still runs; a zombie counts as gone, since only its parent's wait is missing.
func linuxSetupTestAlive(pid int) bool {
	if syscall.Kill(pid, 0) != nil {
		return false
	}
	stat, err := os.ReadFile(filepath.Join("/proc", strconv.Itoa(pid), "stat"))
	if err != nil {
		return false
	}
	text := string(stat)
	fields := strings.Fields(text[strings.LastIndexByte(text, ')')+1:])
	return len(fields) > 0 && fields[0] != "Z"
}

// linuxSetupTestWaitGone waits until pid no longer runs.
func linuxSetupTestWaitGone(t *testing.T, pid int) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for linuxSetupTestAlive(pid) {
		if time.Now().After(deadline) {
			_ = syscall.Kill(pid, syscall.SIGKILL)
			t.Fatalf("process %d survived", pid)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// linuxSetupTestPid reads the pid a stand-in wrote to path.
func linuxSetupTestPid(t *testing.T, path string) int {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	pid := 0
	for _, c := range strings.TrimSpace(string(data)) {
		if c < '0' || c > '9' {
			t.Fatalf("pid file %q", data)
		}
		pid = pid*10 + int(c-'0')
	}
	return pid
}

func TestLinuxSetupABackgroundChildCannotHoldTheSetupOutputOpen(t *testing.T) {
	pidFile := filepath.Join(t.TempDir(), "pid")
	program, arguments := linuxSetupTestShell(`sleep 3 & echo $! > "$1"`, pidFile)
	started := time.Now()
	if err := SetupRun(context.Background(), program, arguments, time.Second, func(SetupLine) {}); err != nil {
		t.Fatal(err)
	}
	if elapsed := time.Since(started); elapsed >= 2*time.Second {
		t.Errorf("took %v", elapsed)
	}
	// The script's group is killed once it ended: the background child does not survive the run.
	linuxSetupTestWaitGone(t, linuxSetupTestPid(t, pidFile))
}

func TestLinuxSetupCancelKillsTheScriptAndItsGroup(t *testing.T) {
	dir := t.TempDir()
	pidFile := filepath.Join(dir, "pid")
	program, arguments := linuxSetupTestShell(`sleep 60 & echo $! > "$1"; echo started; wait`, pidFile)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- SetupRun(ctx, program, arguments, time.Minute, func(line SetupLine) {
			if line.Text == "started" {
				cancel()
			}
		})
	}()
	select {
	case err := <-done:
		if code := linuxSetupTestCode(err); code != "setup_failed" {
			t.Errorf("cancelled run = %q", code)
		}
	case <-time.After(10 * time.Second):
		cancel()
		t.Fatal("the cancelled run did not end")
	}
	linuxSetupTestWaitGone(t, linuxSetupTestPid(t, pidFile))
}

func TestLinuxSetupOnlyTheFirstTwoThousandLinesArrive(t *testing.T) {
	program, arguments := linuxSetupTestShell(`i=0; while [ $i -lt 2100 ]; do echo $i; i=$((i+1)); done`)
	var lines linuxSetupTestLines
	if err := SetupRun(context.Background(), program, arguments, 10*time.Second, lines.emit); err != nil {
		t.Fatal(err)
	}
	if got := len(lines.sorted()); got != setupMaxLines {
		t.Errorf("%d lines", got)
	}
}

func TestLinuxSetupRestartPrefersTheRunningFramework(t *testing.T) {
	program, arguments := setupRestartCommand(true, "msime")
	if program != "gdbus" || arguments[len(arguments)-1] != "'msime'" || !slices.Contains(arguments, "org.fcitx.Fcitx.Controller1.ReloadAddonConfig") {
		t.Errorf("fcitx5 = %s %q", program, arguments)
	}
	if program, arguments := setupRestartCommand(false, "msime"); program != "ibus" || !reflect.DeepEqual(arguments, []string{"restart"}) {
		t.Errorf("ibus = %s %q", program, arguments)
	}
}

func TestLinuxSetupLaunchAndReadTextReportHowTheCommandEnded(t *testing.T) {
	if !setupLaunch("/bin/sh", []string{"-c", "exit 0"}, 300*time.Millisecond) {
		t.Error("exit 0 not launched")
	}
	if setupLaunch("/bin/sh", []string{"-c", "exit 1"}, 300*time.Millisecond) {
		t.Error("exit 1 launched")
	}
	if !setupLaunch("/bin/sh", []string{"-c", "sleep 1"}, 100*time.Millisecond) {
		t.Error("a running tool not launched")
	}
	if setupLaunch("/nonexistent/msime-tool", nil, 100*time.Millisecond) {
		t.Error("a missing tool launched")
	}
	if got, ok := setupReadText("/bin/sh", []string{"-c", "echo gnome-control-center 46.0"}, 256, 3*time.Second); !ok || got != "gnome-control-center 46.0\n" {
		t.Errorf("read text = %q %v", got, ok)
	}
	if got, ok := setupReadText("/bin/sh", []string{"-c", "exit 2"}, 256, 3*time.Second); ok {
		t.Errorf("exit 2 = %q", got)
	}
	if got, ok := setupReadText("/bin/sh", []string{"-c", `head -c 600 /dev/zero | tr '\0' x`}, 256, 3*time.Second); ok {
		t.Errorf("too long = %q", got)
	}
	if !setupRunStatus("/bin/sh", []string{"-c", "exit 0"}, 3*time.Second) {
		t.Error("exit 0 status")
	}
	if setupRunStatus("/bin/sh", []string{"-c", "sleep 5"}, 200*time.Millisecond) {
		t.Error("sleep 5 status")
	}
}

func TestLinuxSetupReadTextAndRunStatusKillWhatOverstaysTheirDeadline(t *testing.T) {
	dir := t.TempDir()
	statusPid := filepath.Join(dir, "status")
	if setupRunStatus("/bin/sh", []string{"-c", `sleep 60 & echo $! > "$0"; wait`, statusPid}, 300*time.Millisecond) {
		t.Error("a hanging command succeeded")
	}
	linuxSetupTestWaitGone(t, linuxSetupTestPid(t, statusPid))
	textPid := filepath.Join(dir, "text")
	// The descendant keeps stdout open after the command exits, so the output never ends.
	if got, ok := setupReadText("/bin/sh", []string{"-c", `sleep 60 & echo $! > "$0"; echo partial`, textPid}, 256, 300*time.Millisecond); ok {
		t.Errorf("held stdout = %q", got)
	}
	linuxSetupTestWaitGone(t, linuxSetupTestPid(t, textPid))
}

func TestLinuxSetupGnomeSettingsMajorReadsTheLastWord(t *testing.T) {
	for version, want := range map[string]int{"gnome-control-center 46.0": 46, "3.36.8": 3, "x +41.2": 41, "x 040": 40} {
		if got, ok := setupGnomeSettingsMajor(version); !ok || int(got) != want {
			t.Errorf("%q = %d %v", version, got, ok)
		}
	}
	for _, version := range []string{"", "  ", "x -3.0", "x +", "x 46_0", "x 4294967296", "x alpha"} {
		if got, ok := setupGnomeSettingsMajor(version); ok {
			t.Errorf("%q = %d", version, got)
		}
	}
}

func TestLinuxSetupParentKeepsTheBytesRustKeeps(t *testing.T) {
	for path, want := range map[string]string{"/a/b/c": "/a/b", "/a//b/c": "/a//b", "/a/b/": "/a", "/a/b/.": "/a", "/a": "/", "a": "", "a/b": "a", "./a": ".", "a/./b": "a"} {
		if got, ok := SetupParent(path); !ok || got != want {
			t.Errorf("parent of %q = %q %v, want %q", path, got, ok, want)
		}
	}
	for _, path := range []string{"", "/"} {
		if got, ok := SetupParent(path); ok {
			t.Errorf("parent of %q = %q", path, got)
		}
	}
}

func TestLinuxSetupCheckDirectoryAncestorsRefusesLinksAndFiles(t *testing.T) {
	root := t.TempDir()
	real := filepath.Join(root, "real")
	if err := os.MkdirAll(filepath.Join(real, "inner"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := CheckDirectoryAncestors(filepath.Join(real, "inner", "missing", "deeper")); err != nil {
		t.Errorf("missing levels: %v", err)
	}
	link := filepath.Join(root, "link")
	if err := os.Symlink(real, link); err != nil {
		t.Fatal(err)
	}
	if err := CheckDirectoryAncestors(filepath.Join(link, "inner")); err == nil {
		t.Error("a user's symbolic link was accepted")
	}
	file := filepath.Join(root, "file")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := CheckDirectoryAncestors(filepath.Join(file, "below")); err == nil {
		t.Error("a file ancestor was accepted")
	}
}
