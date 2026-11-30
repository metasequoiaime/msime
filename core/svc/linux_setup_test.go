//go:build linux && !android

package svc

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"msime/core/base/sjson"
	"msime/core/platform/linux"
	"msime/core/wire"
)

// The ports of the client-services linux_setup.rs tests of the report lines, the reporting run and the download list, the three settings-host linux_setup.rs tests, and the job, cancel and Close tests of the area over a wire core.

// linuxSetupTestShell runs body through /bin/sh -c with arguments as $1, $2, ... (client-services linux_setup.rs:898-903).
func linuxSetupTestShell(body string, arguments ...string) (string, []string) {
	return "/bin/sh", append([]string{"-c", body, "sh"}, arguments...)
}

func linuxSetupTestCode(err error) string {
	if err == nil {
		return ""
	}
	return linux.SetupErrorCode(err)
}

func TestLinuxSetupDownloadLinksReadJSONWithoutMixingDiagnosticsIntoTheManifest(t *testing.T) {
	program, arguments := linuxSetupTestShell(`
		[ "$1" = '--list-downloads' ] && [ "$2" = '--json' ] || exit 2
		printf 'synthetic diagnostic\n' >&2
		printf '%s\n' '{"directory":"/synthetic/resources","artifacts":[{"name":"synthetic.db","url":"https://example.invalid/fixed","mirrorUrl":null,"size":12,"sha256":"synthetic-hash"}]}'
	`, "--list-downloads", "--json")
	text, err := linux.SetupDownloadsTextOf(context.Background(), program, arguments)
	if err != nil {
		t.Fatal(err)
	}
	manifest, err := linuxSetupParseDownloads(text)
	if err != nil {
		t.Fatal(err)
	}
	got, err := sjson.Marshal(manifest)
	if err != nil {
		t.Fatal(err)
	}
	const want = `{"artifacts":[{"mirrorUrl":null,"name":"synthetic.db","sha256":"synthetic-hash","size":12,"url":"https://example.invalid/fixed"}],"directory":"/synthetic/resources"}`
	if string(got) != want {
		t.Errorf("manifest = %s, want %s", got, want)
	}
}

func TestLinuxSetupDownloadLinksRejectFailedOrIncompleteScriptOutput(t *testing.T) {
	for _, body := range []string{"printf 'not json'", "printf '{}'", "exit 2", `printf '{"directory":"/d","artifacts":[{"name":"a","size":-1,"sha256":"h"}]}'`} {
		program, arguments := linuxSetupTestShell(body)
		text, err := linux.SetupDownloadsTextOf(context.Background(), program, arguments)
		if err == nil {
			_, err = linuxSetupParseDownloads(text)
		}
		if code := linuxSetupTestCode(err); code != "setup_failed" {
			t.Errorf("%s: %q", body, code)
		}
	}
}

func TestLinuxSetupReportLinesAreRecognisedOnlyInTheirExactShape(t *testing.T) {
	fcitx5 := "fcitx5"
	type answer struct {
		kind         linuxSetupLineKind
		text         string
		registration *linux.SetupRegistration
	}
	check := func(text string, error bool, want answer) {
		t.Helper()
		kind, got, registration := linuxSetupReportLine(linux.SetupLine{Text: text, Error: error})
		if !reflect.DeepEqual(answer{kind, got, registration}, want) {
			t.Errorf("%q (stderr %v) = %v %q %+v, want %+v", text, error, kind, got, registration, want)
		}
	}
	check(`msime-setup-stage: "prepare"`, false, answer{linuxSetupStage, "prepare", nil})
	check(`msime-setup-result: {"host": "fcitx5", "registered": true}`, false, answer{linuxSetupResult, "", &linux.SetupRegistration{Host: &fcitx5, Registered: true}})
	check(`msime-setup-result: {"host": null, "registered": false}`, false, answer{linuxSetupResult, "", &linux.SetupRegistration{}})
	check(`msime-setup-note: "提示：当前是 GNOME 的 Wayland 会话"`, false, answer{linuxSetupNote, "提示：当前是 GNOME 的 Wayland 会话", nil})
	// Unknown stages, unknown frameworks, empty notes, notes that are not strings, the same words on stderr and ordinary output are all shown to the user as they are.
	for _, line := range []struct {
		text  string
		error bool
	}{
		{`msime-setup-note: "  "`, false},
		{`msime-setup-note: ["提示"]`, false},
		{`msime-setup-note: "提示"`, true},
		{`msime-setup-stage: "format-disk"`, false},
		{`msime-setup-result: {"host": "kime", "registered": true}`, false},
		{`msime-setup-result: not json`, false},
		{`msime-setup-result: {"host":"fcitx5","enabled":true}`, false},
		{`msime-setup-stage: "prepare"`, true},
		{`词库已校验：/usr/share/msime-client/resources`, false},
	} {
		check(line.text, line.error, answer{linuxSetupOutput, "", nil})
	}
}

func TestLinuxSetupReportsThroughTheEnvironmentAndKeepsReportLinesOutOfTheLog(t *testing.T) {
	program, arguments := linuxSetupTestShell(`echo "report=$MSIME_LINUX_SETUP_REPORT"; echo 'msime-setup-stage: "verify"'`)
	var mu sync.Mutex
	var output []bool
	err := linux.SetupRun(context.Background(), program, arguments, 10*time.Second, func(line linux.SetupLine) {
		kind, _, _ := linuxSetupReportLine(line)
		mu.Lock()
		output = append(output, kind == linuxSetupOutput && line.Text == "report=1")
		mu.Unlock()
	})
	if err != nil {
		t.Fatal(err)
	}
	sort.Slice(output, func(i, j int) bool { return !output[i] && output[j] })
	if !reflect.DeepEqual(output, []bool{false, true}) {
		t.Errorf("lines = %v", output)
	}
}

func TestLinuxSetupReportingStreamsStagesAndOutputAndKeepsTheResult(t *testing.T) {
	program, arguments := linuxSetupTestShell(`
		echo 'msime-setup-stage: "verify"'
		echo '词库已校验'
		echo 'msime-setup-note: "提示：托盘"'
		echo 'msime-setup-result: {"host": "ibus", "registered": true}'
		echo 'warning' >&2
	`)
	var running atomic.Bool
	var mu sync.Mutex
	var stages []string
	var output []linux.SetupLine
	report, err := linuxSetupRunReporting(context.Background(), &running, program, arguments, func(stage string) {
		mu.Lock()
		stages = append(stages, stage)
		mu.Unlock()
	}, func(line linux.SetupLine) {
		mu.Lock()
		output = append(output, line)
		mu.Unlock()
	})
	if err != nil {
		t.Fatal(err)
	}
	if running.Load() {
		t.Error("the flag stayed set")
	}
	if !reflect.DeepEqual(stages, []string{"verify"}) {
		t.Errorf("stages = %v", stages)
	}
	sort.Slice(output, func(i, j int) bool { return output[i].Error && !output[j].Error })
	if !reflect.DeepEqual(output, []linux.SetupLine{{Text: "warning", Error: true}, {Text: "词库已校验"}}) {
		t.Errorf("output = %+v", output)
	}
	if !reflect.DeepEqual(report.notes, []string{"提示：托盘"}) {
		t.Errorf("notes = %q", report.notes)
	}
	ibus := "ibus"
	if !reflect.DeepEqual(report.registration, &linux.SetupRegistration{Host: &ibus, Registered: true}) {
		t.Errorf("registration = %+v", report.registration)
	}
}

func TestLinuxSetupOnlyOneRunAtATimeAndAFailureFreesTheFlag(t *testing.T) {
	var running atomic.Bool
	running.Store(true)
	program, arguments := linuxSetupTestShell("true")
	_, err := linuxSetupRunReporting(context.Background(), &running, program, arguments, func(string) {}, func(linux.SetupLine) {})
	if code := linuxSetupTestCode(err); code != "setup_running" {
		t.Errorf("refused = %q", code)
	}
	if !running.Load() {
		t.Error("a refused run cleared the other one's flag")
	}
	running.Store(false)
	failing, failingArguments := linuxSetupTestShell("exit 3")
	_, err = linuxSetupRunReporting(context.Background(), &running, failing, failingArguments, func(string) {}, func(linux.SetupLine) {})
	if code := linuxSetupTestCode(err); code != "setup_failed" {
		t.Errorf("failed = %q", code)
	}
	if running.Load() {
		t.Error("a failed run kept the flag")
	}
}

// linuxSetupTestEnv is a test process environment: HOME and the XDG directories below a temporary directory, PATH the given directories only.
type linuxSetupTestEnv struct {
	home    string
	path    string
	options string
}

func (e *linuxSetupTestEnv) getenv(key string) string {
	switch key {
	case "HOME":
		return e.home
	case "PATH":
		return e.path
	}
	return ""
}

// linuxSetupTestCore is a wire core with only this area, over env, the HostOptions path env.options when it is set.
func linuxSetupTestCore(t *testing.T, env *linuxSetupTestEnv) *wire.Core {
	t.Helper()
	c := wire.New(wire.Options{})
	d := &Deps{Getenv: env.getenv, HostParams: func() (HostParams, bool) {
		return HostParams{HostOptionsPath: env.options}, env.options != ""
	}}
	d.fill()
	linuxSetupRegister(c, d)
	t.Cleanup(func() { _ = c.Close() })
	return c
}

func linuxSetupTestCall(t *testing.T, c *wire.Core, method string, params string) map[string]any {
	t.Helper()
	out, err := c.Call(context.Background(), method, []byte(params))
	if err != nil {
		t.Fatalf("%s: %v", method, err)
	}
	var v map[string]any
	if err := json.Unmarshal(out, &v); err != nil {
		t.Fatalf("%s: %s: %v", method, out, err)
	}
	return v
}

// linuxSetupTestWriteScript writes the stand-in setup script into directory. Nothing else forks while it is written, since the tests of this package do not run in parallel, so the exec that follows cannot meet ETXTBSY.
func linuxSetupTestWriteScript(t *testing.T, directory, body string) {
	t.Helper()
	if err := os.MkdirAll(directory, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(directory, linux.SetupProgramName()), []byte("#!/bin/sh\n"+body+"\n"), 0o700); err != nil {
		t.Fatal(err)
	}
}

func TestLinuxSetupMethodsRefuseParamsTheyDoNotTakeAndRunSetupOnlyAsAJob(t *testing.T) {
	c := linuxSetupTestCore(t, &linuxSetupTestEnv{home: t.TempDir(), path: t.TempDir()})
	for _, method := range []string{"linux.setup_status", "linux.dictionary_downloads", "linux.open_fcitx5_configtool", "linux.open_input_method_settings", "linux.restart_input_method"} {
		if got := linuxSetupTestCall(t, c, method, `{"x":1}`); got["error"] != wire.CodeInvalidParams || got["detail"] != "takes no params" {
			t.Errorf("%s: %v", method, got)
		}
	}
	for method, params := range map[string]string{"linux.run_setup": `{"download":false,"cloud_candidates":false}`, "linux.run_dictionary_update": `null`} {
		if got := linuxSetupTestCall(t, c, method, params); got["error"] != wire.CodeRequiresJob {
			t.Errorf("%s: %v", method, got)
		}
	}
	// Describe entries equal the registrations of linux_setup.rs:181-225.
	for name, want := range map[string][2]string{
		"linux.setup_status": {wire.JobNever, wire.ShapeVoid}, "linux.run_setup": {wire.JobRequired, wire.ShapeMulti}, "linux.run_dictionary_update": {wire.JobRequired, wire.ShapeVoid},
		"linux.dictionary_downloads": {wire.JobAllowed, wire.ShapeVoid}, "linux.open_fcitx5_configtool": {wire.JobNever, wire.ShapeVoid}, "linux.open_input_method_settings": {wire.JobAllowed, wire.ShapeVoid}, "linux.restart_input_method": {wire.JobAllowed, wire.ShapeVoid},
	} {
		m, ok := c.Lookup(name)
		if !ok || m.Job != want[0] || m.Shape != want[1] || string(m.Cancel) != "null" {
			t.Errorf("%s = %+v", name, m)
		}
	}
	if m, _ := c.Lookup("linux.run_setup"); !reflect.DeepEqual(m.Args, []wire.Arg{{Name: "download", Enc: wire.EncBool}, {Name: "cloud_candidates", Enc: wire.EncBool}}) {
		t.Errorf("run_setup args = %+v", m.Args)
	}
}

func TestLinuxSetupStatusReportsTheRuntimeOptionsOfThisProcess(t *testing.T) {
	home := t.TempDir()
	c := linuxSetupTestCore(t, &linuxSetupTestEnv{home: home, path: t.TempDir()})
	got := linuxSetupTestCall(t, c, "linux.setup_status", "null")
	if got["ok"] != true {
		t.Fatalf("status = %v", got)
	}
	value, _ := got["value"].(map[string]any)
	for _, key := range []string{"prepared", "stateDirectory", "directoryOccupied", "setupAvailable", "dictionaryOutdated", "registration", "notes"} {
		if _, ok := value[key]; !ok {
			t.Errorf("%s missing: %v", key, value)
		}
	}
	// Without a HostOptions path the fixed per-user locator is read.
	if value["stateDirectory"] != filepath.Join(home, ".config", "msime-client") {
		t.Errorf("state directory = %v", value["stateDirectory"])
	}
}

func TestLinuxSetupOptionsAreReadBackWithoutTheSkinCatalogAndWithinTheBound(t *testing.T) {
	path := filepath.Join(t.TempDir(), "runtime-options.json")
	if err := os.WriteFile(path, []byte(`{"resources":"/r","candidate_skin_catalog":{"packages":[]}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if got, ok := linuxSetupReadOptions(path); !ok || !reflect.DeepEqual(got, map[string]any{"resources": "/r"}) {
		t.Errorf("document = %v %v", got, ok)
	}
	if err := os.WriteFile(path, []byte(`[]`), 0o600); err != nil {
		t.Fatal(err)
	}
	if got, ok := linuxSetupReadOptions(path); ok {
		t.Errorf("array = %v", got)
	}
	if err := os.WriteFile(path, []byte(strings.Repeat(" ", linuxSetupMaxOptionsBytes+1)), 0o600); err != nil {
		t.Fatal(err)
	}
	if got, ok := linuxSetupReadOptions(path); ok {
		t.Errorf("oversized = %v", got)
	}
	if got, ok := linuxSetupReadOptions(filepath.Join(filepath.Dir(path), "missing.json")); ok {
		t.Errorf("missing = %v", got)
	}
}

// linuxSetupTestStub stands in for msime-linux-setup as the P2 corpus stand-in does (core/internal/difftest/p2corpus/family_linux_setup.go), printing every line on stdout so the events keep one order, plus a pid file a test can watch when LINUX_SETUP_TEST_HANG names one.
const linuxSetupTestStub = `case " $* " in
*" --list-downloads "*)
  echo '{"directory":"/d","artifacts":[]}'
  exit 0 ;;
*" --status "*)
  echo '{"enabled":true,"current":false,"host":"fcitx5","list":"fcitx5"}'
  exit 0 ;;
esac
state=$2
echo 'msime-setup-stage: "verify"'
echo 'checking the dictionaries'
case " $* " in
*" --update "*)
  echo 'msime-setup-stage: "update"'
  exit 0 ;;
esac
echo 'msime-setup-stage: "prepare"'
mkdir -p "$state" && chmod 700 "$state" || exit 1
printf '{}\n' > "$state/runtime-options.json" && chmod 600 "$state/runtime-options.json" || exit 1
echo 'msime-setup-note: "log out and back in to finish"'
echo 'msime-setup-result: {"host":"fcitx5","registered":true}'
exit 0`

// linuxSetupTestJob starts method as a job and returns its events, in order, and its envelope.
func linuxSetupTestJob(t *testing.T, c *wire.Core, method, params string) (uint64, []wire.Event, map[string]any) {
	t.Helper()
	start := linuxSetupTestCall(t, c, "job.start", fmt.Sprintf(`{"method":%q,"params":%s}`, method, params))
	value, _ := start["value"].(map[string]any)
	if value["cancellable"] != false {
		t.Fatalf("job.start = %v", start)
	}
	job := uint64(value["job"].(float64))
	var events []wire.Event
	after := uint64(0)
	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) {
		out, err := c.Call(context.Background(), "events.poll", fmt.Appendf(nil, `{"after":%d,"max":256,"wait_ms":200}`, after))
		if err != nil {
			t.Fatal(err)
		}
		var poll struct {
			Value wire.Poll `json:"value"`
		}
		if err := json.Unmarshal(out, &poll); err != nil {
			t.Fatal(err)
		}
		after = poll.Value.Next
		done := false
		for _, ev := range poll.Value.Events {
			if ev.Job != job {
				continue
			}
			if ev.Type == wire.EventJobDone {
				done = true
				continue
			}
			events = append(events, ev)
		}
		if done {
			result := linuxSetupTestCall(t, c, "job.result", fmt.Sprintf(`{"job":%d}`, job))
			envelope, _ := result["value"].(map[string]any)
			return job, events, envelope
		}
	}
	t.Fatalf("%s did not finish", method)
	return 0, nil, nil
}

func linuxSetupTestEvents(events []wire.Event) []string {
	out := make([]string, len(events))
	for i, ev := range events {
		out[i] = ev.Type + " " + string(ev.Data)
	}
	return out
}

func TestLinuxSetupFirstSetupAndUpdateRunAsJobsWithTaggedEvents(t *testing.T) {
	home := t.TempDir()
	bin := filepath.Join(home, "bin")
	linuxSetupTestWriteScript(t, bin, linuxSetupTestStub)
	env := &linuxSetupTestEnv{home: home, path: bin, options: filepath.Join(home, "state", "runtime-options.json")}
	c := linuxSetupTestCore(t, env)
	SetLinuxSetupResourcesReady(nil)
	t.Cleanup(func() { SetLinuxSetupResourcesReady(nil) })

	// Before setup the update has nothing to update.
	if _, _, envelope := linuxSetupTestJob(t, c, "linux.run_dictionary_update", "null"); envelope["error"] != "setup_unavailable" {
		t.Errorf("update before setup = %v", envelope)
	}
	_, events, envelope := linuxSetupTestJob(t, c, "linux.run_setup", `{"download":true}`)
	want := []string{
		`linux_setup.stage {"stage":"verify"}`,
		`linux_setup.output {"error":false,"line":"checking the dictionaries"}`,
		`linux_setup.stage {"stage":"prepare"}`,
	}
	if got := linuxSetupTestEvents(events); !reflect.DeepEqual(got, want) {
		t.Errorf("events = %q, want %q", got, want)
	}
	value, _ := envelope["value"].(map[string]any)
	if envelope["ok"] != true || value["prepared"] != true || !reflect.DeepEqual(value["notes"], []any{"log out and back in to finish"}) || !reflect.DeepEqual(value["registration"], map[string]any{"host": "fcitx5", "registered": true}) {
		t.Errorf("setup = %v", envelope)
	}
	// Without the readiness check installed the update answers resources_not_ready and keeps the marker.
	marker := filepath.Join(home, ".cache", "msime-client", "dictionary-outdated")
	if err := os.MkdirAll(filepath.Dir(marker), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(marker, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if status := linuxSetupTestCall(t, c, "linux.setup_status", "{}"); status["value"].(map[string]any)["dictionaryOutdated"] != true {
		t.Errorf("status with the marker = %v", status)
	}
	_, events, envelope = linuxSetupTestJob(t, c, "linux.run_dictionary_update", "null")
	if envelope["error"] != "resources_not_ready" {
		t.Errorf("update = %v", envelope)
	}
	if got := linuxSetupTestEvents(events); !slices.Contains(got, `linux_setup.stage {"stage":"update"}`) {
		t.Errorf("update events = %q", got)
	}
	if _, err := os.Lstat(marker); err != nil {
		t.Errorf("the marker went: %v", err)
	}
	var seen map[string]any
	SetLinuxSetupResourcesReady(func(document map[string]any) bool {
		seen = document
		return true
	})
	_, _, envelope = linuxSetupTestJob(t, c, "linux.run_dictionary_update", "null")
	if value, _ := envelope["value"].(map[string]any); envelope["ok"] != true || value["dictionaryOutdated"] != false {
		t.Errorf("ready update = %v", envelope)
	}
	if seen == nil {
		t.Error("the readiness check did not see the document")
	}
	if _, err := os.Lstat(marker); !os.IsNotExist(err) {
		t.Errorf("the marker stayed: %v", err)
	}
	// Prepared, a second setup answers the status without running.
	if _, events, envelope := linuxSetupTestJob(t, c, "linux.run_setup", "{}"); envelope["ok"] != true || len(events) != 0 {
		t.Errorf("second setup = %v, %d events", envelope, len(events))
	}
	if got := linuxSetupTestCall(t, c, "linux.dictionary_downloads", "null"); !reflect.DeepEqual(got["value"], map[string]any{"artifacts": []any{}, "directory": "/d"}) {
		t.Errorf("downloads = %v", got)
	}
	// settings.oobe_status's probe reads --status --json.
	a := &linuxSetupArea{d: &Deps{Getenv: env.getenv}}
	if probe := a.systemInputProbe(); probe.Enabled == nil || !*probe.Enabled || probe.Current == nil || *probe.Current {
		t.Errorf("probe = %+v", probe)
	}
	if probe := (&linuxSetupArea{d: &Deps{Getenv: (&linuxSetupTestEnv{home: home, path: t.TempDir()}).getenv}}).systemInputProbe(); probe.Enabled != nil || probe.Current != nil {
		t.Errorf("probe without a script = %+v", probe)
	}
}

// linuxSetupTestHang is a stand-in that prints a line, records the pid of a child in its group and waits for it.
const linuxSetupTestHang = `sleep 60 & echo $! > "$HOME/child.pid"
echo 'msime-setup-stage: "verify"'
wait`

func linuxSetupTestWaitGone(t *testing.T, pidFile string) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	var pid int
	for pid == 0 {
		data, err := os.ReadFile(pidFile)
		if n, convErr := strconv.Atoi(strings.TrimSpace(string(data))); err == nil && convErr == nil {
			pid = n
		} else if time.Now().After(deadline) {
			t.Fatalf("no pid in %s", pidFile)
		} else {
			time.Sleep(20 * time.Millisecond)
		}
	}
	for {
		stat, err := os.ReadFile(filepath.Join("/proc", strconv.Itoa(pid), "stat"))
		text := string(stat)
		if err != nil || syscall.Kill(pid, 0) != nil || strings.Fields(text[strings.LastIndexByte(text, ')')+1:])[0] == "Z" {
			return
		}
		if time.Now().After(deadline) {
			_ = syscall.Kill(pid, syscall.SIGKILL)
			t.Fatalf("child %d survived", pid)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func TestLinuxSetupCancelAndCloseKillTheRunningSetup(t *testing.T) {
	for _, how := range []string{"cancel", "close"} {
		t.Run(how, func(t *testing.T) {
			home := t.TempDir()
			bin := filepath.Join(home, "bin")
			linuxSetupTestWriteScript(t, bin, linuxSetupTestHang)
			env := &linuxSetupTestEnv{home: home, path: bin, options: filepath.Join(home, "state", "runtime-options.json")}
			c := linuxSetupTestCore(t, env)
			// SetupRun hands the script the core process's environment; HOME is where the stand-in leaves its child's pid.
			t.Setenv("HOME", home)
			start := linuxSetupTestCall(t, c, "job.start", `{"method":"linux.run_setup","params":{}}`)
			job := uint64(start["value"].(map[string]any)["job"].(float64))
			pidFile := filepath.Join(home, "child.pid")
			deadline := time.Now().Add(10 * time.Second)
			for {
				if _, err := os.Stat(pidFile); err == nil {
					break
				}
				if time.Now().After(deadline) {
					t.Fatal("the stand-in did not start")
				}
				time.Sleep(20 * time.Millisecond)
			}
			if how == "cancel" {
				got := linuxSetupTestCall(t, c, "job.cancel", fmt.Sprintf(`{"job":%d}`, job))
				if !reflect.DeepEqual(got["value"], map[string]any{"cancelled": false, "detached": true}) {
					t.Errorf("job.cancel = %v", got)
				}
			} else {
				_ = c.Close()
			}
			linuxSetupTestWaitGone(t, pidFile)
			if how == "cancel" {
				for {
					got := linuxSetupTestCall(t, c, "job.result", fmt.Sprintf(`{"job":%d}`, job))
					if got["error"] == wire.CodeJobPending {
						time.Sleep(20 * time.Millisecond)
						continue
					}
					if envelope, _ := got["value"].(map[string]any); envelope["error"] != "setup_failed" {
						t.Errorf("cancelled result = %v", got)
					}
					break
				}
			}
			// The flag is free again once the killed run returned.
			deadline = time.Now().Add(10 * time.Second)
			for linuxSetupRunning.Load() {
				if time.Now().After(deadline) {
					t.Fatal("the running flag stayed set")
				}
				time.Sleep(20 * time.Millisecond)
			}
		})
	}
}
