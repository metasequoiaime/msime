//go:build linux && !android

package svc

import (
	"context"
	"encoding/json"
	"io"
	"os"
	"strings"
	"sync"
	"sync/atomic"

	"msime/core/base/sjson"
	"msime/core/platform/linux"
	"msime/core/wire"
)

// This file is the linux_setup area, crates/settings-host/src/linux_setup.rs over crates/client-services/src/linux_setup.rs: first-run setup and the dictionary update through the packaged msime-linux-setup, with linux_setup.stage {stage} and linux_setup.output {line, error} events on the job, the manual download list, the framework's own settings, the restart of the input method, and the system input probe settings.oobe_status reports. core/platform/linux runs the script and the tools; this file reads their output and answers.
//
//   - linux.setup_status (no params) -> {dictionaryOutdated, directoryOccupied, notes, prepared, registration, setupAvailable, stateDirectory} for the runtime options this process reads: the HostOptions document Init named, else the fixed per-user locator.
//   - job linux.run_setup {download, cloud_candidates} -> the same status after the setup, with registration and notes; setup_unavailable, setup_directory_exists, setup_running, setup_failed, setup_timeout.
//   - job linux.run_dictionary_update (no params) -> the status after --update --download, once the runtime resources check out again (resources_not_ready otherwise).
//   - linux.dictionary_downloads (no params) -> {artifacts:[{mirrorUrl, name, sha256, size, url}], directory} from --list-downloads --json.
//   - linux.open_fcitx5_configtool, linux.open_input_method_settings (no params) -> null, or configtool_unavailable.
//   - linux.restart_input_method (no params) -> null, or restart_failed.

const (
	// linuxSetupStageEvent is the stage event of a running setup or update: {stage}, one of linux.SetupStages (linux_setup.rs:23-24).
	linuxSetupStageEvent = "linux_setup.stage"
	// linuxSetupOutputEvent is a line the setup printed for people: {line, error}, error when it came on stderr (linux_setup.rs:25-26).
	linuxSetupOutputEvent = "linux_setup.output"
	// linuxSetupMaxOptionsBytes is the largest runtime options document read back for the readiness check, as the Tauri shell reads it (linux_setup.rs:27-28).
	linuxSetupMaxOptionsBytes = 1024 * 1024
	// linuxSetupMaxNotes is how many notes the result card shows; the script reports at most two today, more stay in the detailed output (client-services linux_setup.rs:38-39).
	linuxSetupMaxNotes = 8
	// The prefixes of the script's machine-read lines (client-services linux_setup.rs:35-37).
	linuxSetupStagePrefix  = "msime-setup-stage: "
	linuxSetupResultPrefix = "msime-setup-result: "
	linuxSetupNotePrefix   = "msime-setup-note: "
)

// linuxSetupRunning allows one setup or update at a time in this process, as the Rust static RUNNING does (linux_setup.rs:30-31).
var linuxSetupRunning atomic.Bool

func init() {
	addArea("linux_setup", linuxSetupRegister)
}

// linuxSetupSpecs are the registrations of linux_setup.rs:181-225, every method without params except linux.run_setup's two booleans.
var linuxSetupSpecs = map[string]Spec{
	"linux.setup_status":               {Name: "linux.setup_status", Shape: wire.ShapeVoid},
	"linux.run_setup":                  {Name: "linux.run_setup", Flags: FlagJobRequired, Shape: wire.ShapeMulti, Args: []wire.Arg{{Name: "download", Enc: wire.EncBool}, {Name: "cloud_candidates", Enc: wire.EncBool}}},
	"linux.run_dictionary_update":      {Name: "linux.run_dictionary_update", Flags: FlagJobRequired, Shape: wire.ShapeVoid},
	"linux.dictionary_downloads":       {Name: "linux.dictionary_downloads", Flags: FlagJobAllowed, Shape: wire.ShapeVoid},
	"linux.open_fcitx5_configtool":     {Name: "linux.open_fcitx5_configtool", Shape: wire.ShapeVoid},
	"linux.open_input_method_settings": {Name: "linux.open_input_method_settings", Flags: FlagJobAllowed, Shape: wire.ShapeVoid},
	"linux.restart_input_method":       {Name: "linux.restart_input_method", Flags: FlagJobAllowed, Shape: wire.ShapeVoid},
}

// linuxSetupRegister adds the methods and installs the system input probe (register, linux_setup.rs:181-225).
func linuxSetupRegister(c *wire.Core, d *Deps) {
	a := &linuxSetupArea{d: d, running: &linuxSetupRunning}
	handlers := map[string]HandlerFunc{
		"linux.setup_status":               a.setupStatus,
		"linux.run_setup":                  a.runSetup,
		"linux.run_dictionary_update":      a.runDictionaryUpdate,
		"linux.dictionary_downloads":       a.dictionaryDownloads,
		"linux.open_fcitx5_configtool":     a.openFcitx5Configtool,
		"linux.open_input_method_settings": a.openInputMethodSettings,
		"linux.restart_input_method":       a.restartInputMethod,
	}
	for name, spec := range linuxSetupSpecs {
		Handle(c, spec, handlers[name])
	}
	SetSystemInputProbe(a.systemInputProbe)
}

// linuxSetupArea is the area's handlers over its Deps.
type linuxSetupArea struct {
	d       *Deps
	running *atomic.Bool
}

// optionsPath is the runtime options this process reads: the HostOptions document Init named, else the fixed per-user locator the Tauri shell falls back to (options_path, linux_setup.rs:33-38). "" when neither exists.
func (a *linuxSetupArea) optionsPath() string {
	if p, ok := a.d.HostParams(); ok && p.HostOptionsPath != "" {
		return p.HostOptionsPath
	}
	path, _ := linux.SetupUserRuntimeOptions(a.d.Getenv)
	return path
}

// program is the setup script of this process, "" when there is none.
func (a *linuxSetupArea) program() string {
	program, _ := linux.SetupProgram(a.d.Getenv)
	return program
}

// linuxSetupNoParams checks the params of a method that takes none: null or an empty object (no_params, linux_setup.rs:64-71). It returns nil, or the envelope to answer with.
func linuxSetupNoParams(r *Request) []byte {
	var v any
	if env := r.Parse(&v); env != nil {
		return env
	}
	switch v := v.(type) {
	case nil:
		return nil
	case map[string]any:
		if len(v) == 0 {
			return nil
		}
	}
	return InvalidParams(r.Method, "takes no params")
}

// linuxSetupAnswer is answer (linux_setup.rs:56-62): the value as serde_json::to_value writes it, or the error's code.
func linuxSetupAnswer(value any, err error) []byte {
	if err != nil {
		return Err(linux.SetupErrorCode(err), nil)
	}
	return OK(value)
}

func (a *linuxSetupArea) setupStatus(r *Request) []byte {
	if env := linuxSetupNoParams(r); env != nil {
		return env
	}
	return OK(linux.SetupWithDictionaryOutdated(linux.SetupStatusFor(a.optionsPath(), a.program()), linux.SetupSessionDictionaryOutdatedMarkers(a.d.Getenv)))
}

// linuxSetupParams is SetupParams (linux_setup.rs:80-87).
type linuxSetupParams struct {
	_               Serde `serde:"SetupParams,deny_unknown_fields"`
	Download        bool  `serde:"download,default"`
	CloudCandidates bool  `serde:"cloud_candidates,default"`
}

// linuxSetupEmitters are the job's event callbacks: stages and output lines go out tagged with it (emitters, linux_setup.rs:89-106). False when the call does not run as a job.
func linuxSetupEmitters(r *Request) (func(string), func(linux.SetupLine), bool) {
	job := wire.JobOf(r.Ctx)
	if job == nil {
		return nil, nil, false
	}
	emit := func(eventType string, data any) {
		raw, err := sjson.Marshal(data)
		if err != nil {
			return
		}
		job.Emit(eventType, json.RawMessage(raw))
	}
	return func(stage string) {
			emit(linuxSetupStageEvent, map[string]any{"stage": stage})
		}, func(line linux.SetupLine) {
			emit(linuxSetupOutputEvent, map[string]any{"line": line.Text, "error": line.Error})
		}, true
}

func (a *linuxSetupArea) runSetup(r *Request) []byte {
	var params linuxSetupParams
	if env := r.Parse(&params); env != nil {
		return env
	}
	onStage, onOutput, ok := linuxSetupEmitters(r)
	if !ok {
		return InvalidParams(r.Method, "runs as a job")
	}
	return linuxSetupAnswer(a.runFirstSetup(r.Ctx, a.optionsPath(), params.Download, params.CloudCandidates, onStage, onOutput))
}

func (a *linuxSetupArea) runDictionaryUpdate(r *Request) []byte {
	if env := linuxSetupNoParams(r); env != nil {
		return env
	}
	onStage, onOutput, ok := linuxSetupEmitters(r)
	if !ok {
		return InvalidParams(r.Method, "runs as a job")
	}
	options := a.optionsPath()
	return linuxSetupAnswer(a.runUpdate(r.Ctx, options, onStage, onOutput, func() bool {
		if options == "" {
			return false
		}
		document, ok := linuxSetupReadOptions(options)
		return ok && linuxSetupResourcesReadyNow(document)
	}))
}

func (a *linuxSetupArea) dictionaryDownloads(r *Request) []byte {
	if env := linuxSetupNoParams(r); env != nil {
		return env
	}
	text, err := linux.SetupDownloadsText(r.Ctx, a.d.Getenv)
	if err != nil {
		return linuxSetupAnswer(nil, err)
	}
	return linuxSetupAnswer(linuxSetupParseDownloads(text))
}

func (a *linuxSetupArea) openFcitx5Configtool(r *Request) []byte {
	if env := linuxSetupNoParams(r); env != nil {
		return env
	}
	return linuxSetupAnswer(nil, linux.SetupOpenFcitx5Configtool())
}

func (a *linuxSetupArea) openInputMethodSettings(r *Request) []byte {
	if env := linuxSetupNoParams(r); env != nil {
		return env
	}
	status, err := a.statusDocument(r.Ctx)
	if err != nil {
		return linuxSetupAnswer(nil, err)
	}
	return linuxSetupAnswer(nil, linux.SetupOpenInputMethodSettings(status))
}

func (a *linuxSetupArea) restartInputMethod(r *Request) []byte {
	if env := linuxSetupNoParams(r); env != nil {
		return env
	}
	return linuxSetupAnswer(nil, linux.SetupRestartInputMethod())
}

// statusDocument is the script's --status --json read as a serde_json::Value (input_method_status_document, client-services linux_setup.rs:516-525).
func (a *linuxSetupArea) statusDocument(ctx context.Context) (any, error) {
	text, err := linux.SetupStatusText(ctx, a.d.Getenv)
	if err != nil {
		return nil, err
	}
	value, err := ParseValue([]byte(text))
	if err != nil {
		return nil, &linux.SetupError{Code: "setup_failed"}
	}
	return value, nil
}

// systemInputProbe answers settings.oobe_status's system_enabled and system_current from --status --json: whether the input method is enabled and whether it is the current one, unknown when the script cannot tell (system_input_probe, linux_setup.rs:176-179, and input_method_status, client-services linux_setup.rs:508-514).
func (a *linuxSetupArea) systemInputProbe() SystemInputStatus {
	status, err := a.statusDocument(context.Background())
	if err != nil {
		return SystemInputStatus{}
	}
	object, _ := status.(map[string]any)
	var out SystemInputStatus
	if enabled, ok := object["enabled"].(bool); ok {
		out.Enabled = &enabled
	}
	if current, ok := object["current"].(bool); ok {
		out.Current = &current
	}
	return out
}

// linuxSetupReport is what a finished run hands the page besides its events: the last registration result and the notes (SetupReport, client-services linux_setup.rs:117-122).
type linuxSetupReport struct {
	registration *linux.SetupRegistration
	notes        []string
}

// linuxSetupLineKind is a ReportLine's kind (client-services linux_setup.rs:108-115).
type linuxSetupLineKind int

const (
	linuxSetupOutput linuxSetupLineKind = iota
	linuxSetupStage
	linuxSetupResult
	linuxSetupNote
)

// linuxSetupRegistrationLine is LinuxSetupRegistration as serde derives its Deserialize (client-services linux_setup.rs:82-88).
type linuxSetupRegistrationLine struct {
	_          Serde   `serde:"LinuxSetupRegistration"`
	Host       *string `serde:"host"`
	Registered bool    `serde:"registered"`
}

// linuxSetupReportLine recognises the script's machine-read lines (report_line, client-services linux_setup.rs:124-154): only on stdout, a stage among linux.SetupStages, a result whose framework is fcitx5 or ibus (or none), a note that is a non-empty string after trimming; anything else is output shown as it is. Notes stay out of the output: the script also prints the same words for people.
func linuxSetupReportLine(line linux.SetupLine) (linuxSetupLineKind, string, *linux.SetupRegistration) {
	if line.Error {
		return linuxSetupOutput, "", nil
	}
	if rest, ok := strings.CutPrefix(line.Text, linuxSetupStagePrefix); ok {
		var stage string
		if Parse([]byte(rest), &stage) == nil {
			for _, known := range linux.SetupStages {
				if known == stage {
					return linuxSetupStage, known, nil
				}
			}
		}
		return linuxSetupOutput, "", nil
	}
	if rest, ok := strings.CutPrefix(line.Text, linuxSetupNotePrefix); ok {
		var note string
		if Parse([]byte(rest), &note) == nil {
			if note = linuxSetupTrim(note); note != "" {
				return linuxSetupNote, note, nil
			}
		}
		return linuxSetupOutput, "", nil
	}
	if rest, ok := strings.CutPrefix(line.Text, linuxSetupResultPrefix); ok {
		var result linuxSetupRegistrationLine
		if Parse([]byte(rest), &result) == nil && (result.Host == nil || *result.Host == "fcitx5" || *result.Host == "ibus") {
			return linuxSetupResult, "", &linux.SetupRegistration{Host: result.Host, Registered: result.Registered}
		}
		return linuxSetupOutput, "", nil
	}
	return linuxSetupOutput, "", nil
}

// linuxSetupTrim is Rust's str::trim: leading and trailing White_Space removed, which is what unicode.IsSpace reports.
func linuxSetupTrim(s string) string {
	return strings.TrimSpace(s)
}

// runReporting runs the script: lines for people go to onOutput, stages to onStage, and the result and notes are kept for the answer (run_reporting, client-services linux_setup.rs:606-641). running admits one setup or update at a time in this process; a second is setup_running, and the flag is cleared however the run ends.
func linuxSetupRunReporting(ctx context.Context, running *atomic.Bool, program string, arguments []string, onStage func(string), onOutput func(linux.SetupLine)) (linuxSetupReport, error) {
	if running.Swap(true) {
		return linuxSetupReport{}, &linux.SetupError{Code: "setup_running"}
	}
	defer running.Store(false)
	var mu sync.Mutex
	report := linuxSetupReport{}
	err := linux.SetupRun(ctx, program, arguments, linux.SetupTimeout, func(line linux.SetupLine) {
		kind, text, registration := linuxSetupReportLine(line)
		switch kind {
		case linuxSetupStage:
			onStage(text)
		case linuxSetupResult:
			mu.Lock()
			report.registration = registration
			mu.Unlock()
		case linuxSetupNote:
			mu.Lock()
			if len(report.notes) < linuxSetupMaxNotes {
				report.notes = append(report.notes, text)
			}
			mu.Unlock()
		default:
			onOutput(line)
		}
	})
	if err != nil {
		return linuxSetupReport{}, err
	}
	return report, nil
}

// runFirstSetup runs the script for the state directory of options, download allowing the missing dictionary to be fetched and cloudCandidates turning cloud candidates on (run_first_setup, client-services linux_setup.rs:643-671). Prepared already, it answers the status without running; an occupied directory is setup_directory_exists.
func (a *linuxSetupArea) runFirstSetup(ctx context.Context, options string, download, cloudCandidates bool, onStage func(string), onOutput func(linux.SetupLine)) (linux.SetupStatus, error) {
	program := a.program()
	if program == "" || options == "" {
		return linux.SetupStatus{}, &linux.SetupError{Code: "setup_unavailable"}
	}
	status := linux.SetupStatusFor(options, program)
	if status.Prepared {
		return status, nil
	}
	if status.DirectoryOccupied {
		return linux.SetupStatus{}, &linux.SetupError{Code: "setup_directory_exists"}
	}
	state, ok := linux.SetupParent(options)
	if !ok {
		return linux.SetupStatus{}, &linux.SetupError{Code: "setup_unavailable"}
	}
	report, err := linuxSetupRunReporting(ctx, a.running, program, linux.SetupArguments(state, download, cloudCandidates), onStage, onOutput)
	if err != nil {
		return linux.SetupStatus{}, err
	}
	after := linux.SetupStatusFor(options, a.program())
	after.Registration = report.registration
	after.Notes = report.notes
	if after.Notes == nil {
		after.Notes = []string{}
	}
	return after, nil
}

// runUpdate is the settings app's Update now (run_dictionary_update, client-services linux_setup.rs:673-711): the terminal's msime-linux-setup --update --download. The script exiting 0 does not prove the options point at usable resources (an older script reported success when the generation did not change), so resourcesReady checks them again as the settings page does, and resources_not_ready leaves the marker in place; otherwise the host's markers are removed, as newer scripts already do themselves.
func (a *linuxSetupArea) runUpdate(ctx context.Context, options string, onStage func(string), onOutput func(linux.SetupLine), resourcesReady func() bool) (linux.SetupStatus, error) {
	program := a.program()
	if program == "" || options == "" || !linux.SetupStatusFor(options, program).Prepared {
		return linux.SetupStatus{}, &linux.SetupError{Code: "setup_unavailable"}
	}
	state, ok := linux.SetupParent(options)
	if !ok {
		return linux.SetupStatus{}, &linux.SetupError{Code: "setup_unavailable"}
	}
	if _, err := linuxSetupRunReporting(ctx, a.running, program, linux.SetupUpdateArguments(state), onStage, onOutput); err != nil {
		return linux.SetupStatus{}, err
	}
	if !resourcesReady() {
		return linux.SetupStatus{}, &linux.SetupError{Code: "resources_not_ready"}
	}
	markers := linux.SetupSessionDictionaryOutdatedMarkers(a.d.Getenv)
	linux.SetupRemoveMarkers(markers)
	return linux.SetupWithDictionaryOutdated(linux.SetupStatusFor(options, a.program()), markers), nil
}

// linuxSetupReadOptions reads the runtime options document at path as the Tauri shell's RuntimeOptionsState::snapshot does (read_options, linux_setup.rs:40-54): at most 1 MiB, an object, without the candidate_skin_catalog the Linux hosts drop before their own calls. False when it cannot be opened or read, is larger, or is not a JSON object.
func linuxSetupReadOptions(path string) (map[string]any, bool) {
	f, err := os.Open(path)
	if err != nil {
		return nil, false
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, linuxSetupMaxOptionsBytes+1))
	if err != nil || len(data) > linuxSetupMaxOptionsBytes {
		return nil, false
	}
	value, err := ParseValue(data)
	if err != nil {
		return nil, false
	}
	document, ok := value.(map[string]any)
	if !ok {
		return nil, false
	}
	delete(document, "candidate_skin_catalog")
	return document, true
}

// linuxSetupDownloads is LinuxDictionaryDownloads (client-services linux_setup.rs:90-106) as serde derives its Deserialize; the fields are in the order serde_json::to_value writes the members.
type linuxSetupDownloads struct {
	_         Serde                `serde:"LinuxDictionaryDownloads"`
	Artifacts []linuxSetupDownload `serde:"artifacts" json:"artifacts"`
	Directory string               `serde:"directory" json:"directory"`
}

// linuxSetupDownload is one LinuxDictionaryDownload.
type linuxSetupDownload struct {
	_         Serde   `serde:"LinuxDictionaryDownload"`
	MirrorURL *string `serde:"mirrorUrl" json:"mirrorUrl"`
	Name      string  `serde:"name" json:"name"`
	SHA256    string  `serde:"sha256" json:"sha256"`
	Size      uint64  `serde:"size" json:"size"`
	URL       *string `serde:"url" json:"url"`
}

// linuxSetupParseDownloads reads the download list the script printed as serde_json reads LinuxDictionaryDownloads (load_dictionary_downloads, client-services linux_setup.rs:583-589); anything else is setup_failed.
func linuxSetupParseDownloads(text string) (any, error) {
	var downloads linuxSetupDownloads
	if err := Parse([]byte(text), &downloads); err != nil {
		return nil, &linux.SetupError{Code: "setup_failed"}
	}
	if downloads.Artifacts == nil {
		downloads.Artifacts = []linuxSetupDownload{}
	}
	return downloads, nil
}
