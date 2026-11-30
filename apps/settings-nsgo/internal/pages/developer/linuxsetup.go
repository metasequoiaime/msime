package developer

import (
	"context"
	"encoding/json"
	"math"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"

	"msime/settings-nsgo/internal/caps"
	"msime/settings-nsgo/internal/hostenv"
	"msime/settings-nsgo/internal/pages/about/appinfo"
	"msime/settings-nsgo/internal/pages/developer/locales"
	"msime/settings-nsgo/internal/rust"
	"msime/settings-nsgo/internal/shell"
	"msime/settings-nsgo/internal/widgets/banner"
	"msime/settings-nsgo/internal/widgets/row"
	"msime/settings-nsgo/internal/widgets/switchrow"
)

// Linux setup methods of the settings host (linux_setup.rs). The setup and the update run as jobs that report linux_setup.stage {stage} and, line by line as the script prints it, linux_setup.output {line, error}.
const (
	MethodSetupStatus      = "linux.setup_status"
	MethodRunSetup         = "linux.run_setup"
	MethodDictionaryUpdate = "linux.run_dictionary_update"
	MethodDownloads        = "linux.dictionary_downloads"
	MethodFcitx5Config     = "linux.open_fcitx5_configtool"
	MethodOOBEStatus       = "settings.oobe_status"
)

// SetupStatus is linux.setup_status's value and the setup's result.
type SetupStatus struct {
	Prepared           bool          `json:"prepared"`
	StateDirectory     *string       `json:"stateDirectory"`
	DirectoryOccupied  bool          `json:"directoryOccupied"`
	SetupAvailable     bool          `json:"setupAvailable"`
	DictionaryOutdated bool          `json:"dictionaryOutdated"`
	Registration       *Registration `json:"registration"`
	Notes              []string      `json:"notes"`
}

// Registration is how the setup left the input method list: the framework running (fcitx5, ibus, or none) and whether the input method is in its list.
type Registration struct {
	Host       *string `json:"host"`
	Registered bool    `json:"registered"`
}

// Downloads is the manual download list of this package's dictionary lock.
type Downloads struct {
	Directory string     `json:"directory"`
	Artifacts []Artifact `json:"artifacts"`
}

// Artifact is one file to download by hand.
type Artifact struct {
	Name      string  `json:"name"`
	URL       *string `json:"url"`
	MirrorURL *string `json:"mirrorUrl"`
	Size      uint64  `json:"size"`
	SHA256    string  `json:"sha256"`
}

// Line is one line the setup printed.
type Line struct {
	Text  string `json:"line"`
	Error bool   `json:"error"`
}

// stageProgress is where the bar is at least when a stage starts and how far it may go within it (linux-setup-page.tsx). Downloading and switching the dictionary report no progress, so within a stage the bar creeps by a small part of what is left and stops before the next stage's floor, rather than pretend to be done.
var stageProgress = map[string][2]float64{
	"start":    {2, 8},
	"verify":   {8, 48},
	"download": {14, 48},
	"prepare":  {52, 72},
	"services": {74, 86},
	"register": {88, 96},
	"update":   {60, 96},
}

// NextProgress is the bar's next step: first up to the stage's floor, then 3% of what is left to its ceiling, at least 0.05.
func NextProgress(current float64, stage string) float64 {
	bounds, ok := stageProgress[stage]
	if !ok {
		bounds = stageProgress["start"]
	}
	floor, ceiling := bounds[0], bounds[1]
	if current < floor {
		return floor
	}
	if current >= ceiling {
		return current
	}
	return math.Min(ceiling, current+math.Max(0.05, (ceiling-current)*0.03))
}

// setupFailure is what the page says about a failed setup or update (linux-setup-errors.ts), with this edition's command.
func setupFailure(cx *core.Scope, err error, command string) string {
	switch {
	case rust.IsCode(err, "setup_unavailable"):
		return locales.SetupUnavailable(cx, command)
	case rust.IsCode(err, "setup_directory_exists"):
		return locales.SetupDirectoryExists(cx)
	case rust.IsCode(err, "setup_running"):
		return locales.SetupRunning(cx)
	case rust.IsCode(err, "setup_timeout"):
		return locales.SetupTimeout(cx)
	case rust.IsCode(err, "resources_not_ready"):
		return locales.ResourcesNotReady(cx, command)
	}
	return locales.SetupFailed(cx)
}

// setupLines collects a job's output and stages by job id, also those that arrive before the job's start returned its id.
type setupLines struct {
	mu     sync.Mutex
	lines  map[uint64][]Line
	stages map[uint64]string
}

func (s *setupLines) add(job uint64, l Line) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.lines == nil {
		s.lines = map[uint64][]Line{}
	}
	s.lines[job] = append(s.lines[job], l)
}

func (s *setupLines) stage(job uint64, stage string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.stages == nil {
		s.stages = map[uint64]string{}
	}
	s.stages[job] = stage
}

func (s *setupLines) of(job uint64) ([]Line, string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Line(nil), s.lines[job]...), s.stages[job]
}

// setupFlow is the Linux first-run setup and dictionary update of the page.
type setupFlow struct {
	cx     *core.Scope
	client *rust.Client
	names  appinfo.LinuxNames
	status *core.Signal[*SetupStatus]
	ready  *core.Signal[int] // runtime resources: 0 unknown, 1 ready, 2 not ready
	phase  *core.Signal[string]
	// mode is what the last run was: setup or update.
	mode    *core.Signal[string]
	stage   *core.Signal[string]
	percent *core.Signal[float64]
	result  *core.Signal[*SetupStatus]
	failure *core.Signal[string]
	lines   *core.Signal[[]Line]
	outputs *setupLines
	job     uint64
	// download and cloud are the first setup's choices.
	download, cloud *core.Signal[bool]
}

func (f *setupFlow) updating() bool {
	s := f.status.Get()
	return s != nil && s.Prepared && (s.DictionaryOutdated || f.ready.Get() == 2)
}

func (f *setupFlow) repair() bool {
	s := f.status.Get()
	return s != nil && s.Prepared && !s.DictionaryOutdated && f.ready.Get() == 2
}

func (f *setupFlow) directory() string {
	if s := f.status.Get(); s != nil && s.StateDirectory != nil {
		return *s.StateDirectory
	}
	return "~/.config/msime-client"
}

// blocked is why the setup cannot start, "" when it can.
func (f *setupFlow) blocked() string {
	s := f.status.Get()
	switch {
	case s == nil:
		return ""
	case f.updating():
		if !f.client.Has(MethodDictionaryUpdate) {
			return locales.SetupUnavailable(f.cx, f.names.SetupCommand)
		}
	case !s.SetupAvailable:
		return locales.SetupUnavailable(f.cx, f.names.SetupCommand)
	case !s.Prepared && s.DirectoryOccupied:
		return locales.SetupOccupied(f.cx, f.directory())
	}
	return ""
}

func (f *setupFlow) load() {
	paths := hostenv.UsePaths(f.cx)
	rust.Do(f.cx, func(ctx context.Context) error {
		var s SetupStatus
		if err := f.client.Call(ctx, MethodSetupStatus, nil, &s); err != nil {
			return err
		}
		ready := 0
		if paths.PreferencesDirectory != "" && f.client.Has(MethodOOBEStatus) {
			var oobe struct {
				ResourcesReady *bool `json:"resources_ready"`
			}
			if f.client.Call(ctx, MethodOOBEStatus, map[string]string{"directory": paths.PreferencesDirectory}, &oobe) == nil && oobe.ResourcesReady != nil {
				ready = 2
				if *oobe.ResourcesReady {
					ready = 1
				}
			}
		}
		f.cx.Post(func() {
			f.status.Set(&s)
			f.ready.Set(ready)
		})
		return nil
	}, func(error) {})
}

// tick moves the bar while the run lasts.
func (f *setupFlow) tick() {
	f.cx.Run(func() {
		f.cx.AfterFunc(120*time.Millisecond, func() {
			if f.phase.GetUntracked() != "running" {
				return
			}
			f.percent.Set(NextProgress(f.percent.GetUntracked(), f.stage.GetUntracked()))
			f.tick()
		})
	})
}

func (f *setupFlow) refreshOutput() {
	lines, stage := f.outputs.of(f.job)
	f.lines.Set(lines)
	if stage != "" {
		f.stage.Set(stage)
	}
}

func (f *setupFlow) start() {
	if f.phase.GetUntracked() == "running" || core.Untracked(f.cx, f.blocked) != "" {
		return
	}
	updating := core.Untracked(f.cx, f.updating)
	method, params := MethodRunSetup, any(map[string]bool{"download": f.download.GetUntracked(), "cloud_candidates": f.cloud.GetUntracked()})
	if updating {
		method, params = MethodDictionaryUpdate, nil
	}
	f.mode.Set(map[bool]string{false: "setup", true: "update"}[updating])
	f.failure.Set("")
	f.lines.Set(nil)
	f.stage.Set("start")
	f.percent.Set(0)
	f.phase.Set("running")
	f.job = 0
	f.tick()
	var outcome SetupStatus
	rust.Do(f.cx, func(ctx context.Context) error {
		job, err := f.client.Start(ctx, method, params)
		if err != nil {
			return err
		}
		f.cx.Post(func() {
			f.job = job.ID
			f.refreshOutput()
		})
		return job.Wait(ctx, &outcome)
	}, func(err error) {
		f.refreshOutput()
		f.job = 0
		if err != nil {
			f.phase.Set("ready")
			f.failure.Set(setupFailure(f.cx, err, f.names.SetupCommand))
			return
		}
		if !outcome.Prepared {
			f.phase.Set("ready")
			f.failure.Set(locales.SetupFailed(f.cx))
			return
		}
		f.percent.Set(100)
		f.result.Set(&outcome)
		f.phase.Set("done")
		if updating {
			f.ready.Set(1)
		}
		f.status.Set(&outcome)
	})
}

// setupGroup is 首次配置与词库 on Linux: the first setup while the runtime options are missing, the update while the host reports the downloaded dictionary outdated or the runtime resources fail their check, and otherwise where the configuration lives.
func setupGroup(cx *core.Scope, c caps.Caps) core.Node {
	client := rust.Use(cx)
	if c.Platform != hostenv.PlatformLinux || client == nil || !client.Has(MethodSetupStatus) {
		return nil
	}
	f := &setupFlow{cx: cx, client: client, names: appinfo.LinuxNamesOf(appinfo.EditionOf(c)),
		status: core.NewSignal[*SetupStatus](cx, nil), ready: core.NewSignal(cx, 0), phase: core.NewSignal(cx, "ready"), mode: core.NewSignal(cx, ""), stage: core.NewSignal(cx, "start"),
		percent: core.NewSignal(cx, 0.0), result: core.NewSignal[*SetupStatus](cx, nil), failure: core.NewSignal(cx, ""),
		lines: core.NewSignalFunc[[]Line](cx, nil, func(a, b []Line) bool { return len(a) == len(b) }), outputs: &setupLines{},
		download: core.NewSignal(cx, false), cloud: core.NewSignal(cx, false)}
	listen := func(eventType string, apply func(job uint64, data json.RawMessage)) {
		stop := client.On(eventType, func(ev rust.Event) {
			apply(ev.Job, ev.Data)
			if ev.Job == f.job && f.job != 0 {
				f.refreshOutput()
			}
		})
		cx.Cleanup(stop)
	}
	listen(rust.EventLinuxSetupOutput, func(job uint64, data json.RawMessage) {
		var l Line
		if json.Unmarshal(data, &l) == nil {
			f.outputs.add(job, l)
		}
	})
	listen(rust.EventLinuxSetupStage, func(job uint64, data json.RawMessage) {
		var s struct {
			Stage string `json:"stage"`
		}
		if json.Unmarshal(data, &s) == nil && s.Stage != "" {
			f.outputs.stage(job, s.Stage)
		}
	})
	f.load()
	// Made once on the group's scope, so what the user opened stays open while the group renders again.
	output, manual := outputRow(cx, f), manualRow(cx, f)
	return core.Dynamic(func(cx *core.Scope) core.Node {
		if f.status.Get() == nil {
			return nil
		}
		return f.render(cx, output, manual)
	})
}

func (f *setupFlow) render(cx *core.Scope, output, manual core.Node) core.Node {
	s := f.status.Get()
	updating, repair := f.updating(), f.repair()
	done := f.phase.Get() == "done"
	command := f.names.SetupCommand
	title, help := locales.SetupFirst(cx), locales.SetupFirstHelp(cx, f.directory(), command)
	switch {
	case done && f.mode.Get() == "update":
		title, help = locales.DoneUpdate(cx), ""
	case done:
		title, help = locales.DoneSetup(cx), ""
	case repair:
		title, help = locales.SetupRepair(cx), locales.SetupRepairHelp(cx, command)
	case updating:
		title, help = locales.SetupOutdated(cx), locales.SetupOutdatedHelp(cx, command)
	case s.Prepared:
		title, help = locales.SetupPrepared(cx), ""
	}
	main := row.Row{Title: title, TestID: "setup", Problem: func() string {
		if b := f.blocked(); b != "" && !done {
			return b
		}
		return f.failure.Get()
	}}
	if help != "" {
		main.Help = []string{help}
	}
	switch {
	case done && f.mode.Get() == "update":
		main.Status = func() string { return locales.DoneUpdateHelp(cx) }
	case s.Prepared && !updating:
		main.Status = func() string { return locales.SetupPreparedIn(cx, f.directory()) }
	}
	if (!s.Prepared || updating) && !done {
		main.Control = appinfo.Button{Text: func() string {
			failed := f.failure.Get() != ""
			switch {
			case updating && failed:
				return locales.Retry(cx)
			case repair:
				return locales.RepairNow(cx)
			case updating:
				return locales.Update(cx)
			case failed:
				return locales.StartAgain(cx)
			}
			return locales.Start(cx)
		}, Disabled: func() bool { return f.phase.Get() == "running" || f.blocked() != "" }, OnPress: f.start, TestID: "setup-button"}
	}
	rows := []core.Node{main}
	if !s.Prepared && !updating && f.phase.Get() == "ready" && f.blocked() == "" {
		rows = append(rows,
			switchrow.Row{Title: locales.OptionDownload(cx), Checked: f.download.Get, OnChange: f.download.Set, TestID: "setup-download"},
			switchrow.Row{Title: locales.OptionCloud(cx), Help: []string{locales.OptionCloudHelp(cx)}, Checked: f.cloud.Get, OnChange: f.cloud.Set, TestID: "setup-cloud"})
	}
	if f.phase.Get() == "running" {
		label := locales.RunningSetup
		if f.mode.Get() == "update" {
			label = locales.RunningUpdate
		}
		rows = append(rows, row.Row{Title: label(cx), Stacked: true, TestID: "setup-progress",
			Status: func() string {
				return locales.ProgressStatus(cx, strconv.Itoa(int(math.Floor(f.percent.Get()))), f.stageText(cx, f.stage.Get()))
			},
			Control: ui.Progress{Value: func() float32 { return float32(f.percent.Get()) }, Label: title, TestID: "setup-bar"}})
	}
	if done && f.mode.Get() == "setup" && f.result.Get() != nil {
		rows = append(rows, noticeRows(cx, f, f.result.Get())...)
	}
	if !s.Prepared && !updating && f.phase.Get() == "ready" && f.client.Has(MethodDownloads) {
		rows = append(rows, manual)
	}
	rows = append(rows, output)
	return row.Group{Title: locales.SetupGroup(cx), Help: []string{locales.SetupGroupHelp(cx)}, TestID: "setup-group", Rows: rows}
}

func (f *setupFlow) stageText(cx *core.Scope, stage string) string {
	switch stage {
	case "verify":
		return locales.StageVerify(cx)
	case "download":
		return locales.StageDownload(cx)
	case "prepare":
		return locales.StagePrepare(cx)
	case "services":
		return locales.StageServices(cx)
	case "register":
		return locales.StageRegister(cx)
	case "update":
		return locales.StageUpdate(cx)
	}
	return locales.StageStart(cx)
}

// outputRow is 显示详细输出: the script's lines as it printed them, open by itself after a failure.
func outputRow(cx *core.Scope, f *setupFlow) core.Node {
	open := core.NewSignal(cx, false)
	return core.Show{When: func() bool { return len(f.lines.Get()) > 0 }, Then: func(cx *core.Scope) core.Node {
		shown := func() bool { return open.Get() || f.failure.Get() != "" && f.phase.Get() == "ready" }
		return row.Row{Title: locales.Output(cx), Stacked: true, TestID: "setup-output",
			Control: core.View{Style: core.Style{Gap: 6}, Children: []core.Node{
				ui.Switch{Checked: shown, OnChange: open.Set, Label: locales.Output(cx), TestID: "setup-output-switch"},
				core.Show{When: shown, Then: func(cx *core.Scope) core.Node {
					colors := ui.ColorsOf(cx)
					return core.Dynamic(func(cx *core.Scope) core.Node {
						var texts []core.Node
						for i, l := range f.lines.Get() {
							color := colors.Text
							if l.Error {
								color = colors.Danger
							}
							t := ui.Text(l.Text, 12, ui.Regular, color)
							t.TestID = "setup-line-" + strconv.Itoa(i)
							texts = append(texts, t)
						}
						// As tall as its lines, up to 200 points; longer output scrolls inside.
						height := math.Min(200, float64(len(texts))*18+16)
						return ui.ScrollView{Style: core.Style{Height: core.Pt(core.Points(height))}, ContentStyle: core.Style{Gap: 2, Padding: core.All(8)}, TestID: "setup-log", Children: texts}
					})
				}},
			}}}
	}}
}

// noticeRows say how the setup left the input method list (linux-input-method-notice.tsx): added, or the steps to add it by hand with the button that helps, and the notes the script reported.
func noticeRows(cx *core.Scope, f *setupFlow, result *SetupStatus) []core.Node {
	n := f.names
	host := ""
	if result.Registration != nil && result.Registration.Host != nil {
		host = *result.Registration.Host
	}
	registered := result.Registration != nil && result.Registration.Registered && host != ""
	var title, detail string
	var steps []string
	switch {
	case registered && host == "fcitx5":
		title, detail = locales.FcitxAdded(cx), locales.FcitxAddedHelp(cx, n.Name)
	case registered:
		title, detail = locales.IbusAdded(cx), locales.IbusAddedHelp(cx, n.IBusLabel)
	case host == "fcitx5":
		title, detail = locales.FcitxManual(cx, n.Name), locales.ManualSteps(cx)
		steps = []string{locales.FcitxStep1(cx), locales.FcitxStep2(cx, n.Fcitx5Label), locales.FcitxStep3(cx, n.Name)}
	case host == "ibus":
		title, detail = locales.IbusManual(cx, n.Name), locales.ManualSteps(cx)
		steps = []string{locales.IbusStep1(cx), locales.IbusStep2(cx, n.IBusLabel), locales.IbusStep3(cx)}
	case result.Registration != nil:
		title, detail = locales.NoFramework(cx), locales.NoFrameworkHelp(cx, n.SetupCommand)
		steps = []string{locales.BothFcitx(cx, n.Fcitx5Label), locales.BothIBus(cx, n.IBusLabel)}
	default:
		title, detail = locales.UnknownList(cx), locales.UnknownListHelp(cx, n.Name)
		steps = []string{locales.BothFcitx(cx, n.Fcitx5Label), locales.BothIBus(cx, n.IBusLabel)}
	}
	lines := []string{detail}
	for i, s := range steps {
		lines = append(lines, strconv.Itoa(i+1)+". "+s)
	}
	lines = append(lines, result.Notes...)
	message := core.NewSignal(cx, "")
	notice := row.Row{Title: title, Status: func() string { return strings.Join(lines, "\n") }, Problem: message.Get, Stacked: true, TestID: "setup-notice"}
	switch {
	case !registered && host == "fcitx5" && f.client.Has(MethodFcitx5Config):
		notice.Control = ui.Button{Text: locales.OpenFcitx(cx), Variant: ui.ButtonSecondary, TestID: "open-fcitx5", OnPress: func() {
			message.Set("")
			rust.Do(cx, func(ctx context.Context) error { return f.client.Call(ctx, MethodFcitx5Config, nil, nil) }, func(err error) {
				if err != nil {
					message.Set(locales.OpenFcitxFailed(cx))
				}
			})
		}}
	case !registered && host == "ibus":
		copied := core.NewSignal(cx, false)
		notice.Control = appinfo.Button{Text: func() string {
			if copied.Get() {
				return locales.IbusCopied(cx)
			}
			return locales.CopyIBus(cx)
		}, Variant: ui.ButtonSecondary, TestID: "copy-ibus", OnPress: func() {
			cx.SetClipboard("ibus restart")
			copied.Set(true)
		}}
	}
	return []core.Node{notice}
}

// manualRow is 手动下载词库: the list of files to fetch by hand, read only when the user opens it.
func manualRow(cx *core.Scope, f *setupFlow) core.Node {
	open := core.NewSignal(cx, false)
	loading := core.NewSignal(cx, false)
	failed := core.NewSignal(cx, "")
	list := core.NewSignal[*Downloads](cx, nil)
	copied := core.NewSignal(cx, "")
	read := func() {
		if loading.GetUntracked() || list.GetUntracked() != nil {
			return
		}
		failed.Set("")
		loading.Set(true)
		var d Downloads
		rust.Do(cx, func(ctx context.Context) error { return f.client.Call(ctx, MethodDownloads, nil, &d) }, func(err error) {
			loading.Set(false)
			if err != nil {
				failed.Set(locales.ManualFailed(cx, f.names.SetupCommand))
				return
			}
			list.Set(&d)
		})
	}
	copyText := func(text, what string) {
		cx.SetClipboard(text)
		copied.Set(locales.Copied(cx, what))
	}
	return row.Row{Title: locales.Manual(cx), Help: []string{locales.ManualHelp(cx)}, Stacked: true, TestID: "setup-manual", Problem: failed.Get,
		Status: func() string {
			if loading.Get() {
				return locales.ManualLoading(cx)
			}
			return copied.Get()
		},
		Control: core.View{Style: core.Style{Gap: 8}, Children: []core.Node{
			ui.Switch{Checked: open.Get, OnChange: func(on bool) {
				open.Set(on)
				if on {
					read()
				}
			}, Label: locales.Manual(cx), TestID: "setup-manual-switch"},
			core.Show{When: func() bool { return open.Get() && failed.Get() != "" }, Then: func(cx *core.Scope) core.Node {
				return ui.Button{Text: locales.ManualRetry(cx), Variant: ui.ButtonGhost, TestID: "setup-manual-retry", OnPress: read}
			}},
			core.Dynamic(func(cx *core.Scope) core.Node {
				d := list.Get()
				if !open.Get() || d == nil {
					return nil
				}
				colors := ui.ColorsOf(cx)
				var urls []string
				for _, a := range d.Artifacts {
					if a.URL != nil {
						urls = append(urls, *a.URL)
					}
				}
				children := []core.Node{
					ui.Text(locales.ManualDirectory(cx, d.Directory), 12, ui.Regular, colors.Text),
					core.View{Style: core.Style{Direction: core.Row, Gap: 8}, Children: []core.Node{
						ui.Button{Text: locales.CopyDirectory(cx), Variant: ui.ButtonGhost, TestID: "copy-directory", OnPress: func() { copyText(d.Directory, locales.WhatDirectory(cx)) }},
						ui.Button{Text: locales.CopyAll(cx), Variant: ui.ButtonGhost, TestID: "copy-all", Disabled: func() bool { return len(urls) == 0 },
							OnPress: func() { copyText(strings.Join(urls, "\n"), locales.WhatAll(cx)) }},
					}},
				}
				for i, a := range d.Artifacts {
					a := a
					lines := []string{a.Name + "（" + locales.FileSize(cx, strconv.FormatUint(a.Size, 10)) + "）", locales.FileSHA(cx, a.SHA256)}
					if a.URL != nil {
						lines = append(lines, locales.FileURL(cx, *a.URL))
					} else {
						lines = append(lines, locales.FileNoURL(cx))
					}
					if a.MirrorURL != nil {
						lines = append(lines, locales.FileMirror(cx, *a.MirrorURL))
					}
					t := ui.Text(strings.Join(lines, "\n"), 12, ui.Regular, colors.Muted)
					t.TestID = "artifact-" + strconv.Itoa(i)
					buttons := []core.Node{}
					if a.URL != nil {
						buttons = append(buttons, ui.Button{Text: locales.CopyURL(cx), Variant: ui.ButtonGhost, TestID: "copy-url-" + strconv.Itoa(i),
							OnPress: func() { copyText(*a.URL, a.Name+locales.WhatAll(cx)) }})
						if a.MirrorURL != nil {
							buttons = append(buttons, ui.Button{Text: locales.CopyMirror(cx), Variant: ui.ButtonGhost, TestID: "copy-mirror-" + strconv.Itoa(i),
								OnPress: func() { copyText(*a.MirrorURL, a.Name+locales.CopyMirror(cx)) }})
						}
					}
					children = append(children, t, core.View{Style: core.Style{Direction: core.Row, Gap: 8}, Children: buttons})
				}
				return core.View{TestID: "setup-manual-list", Style: core.Style{Gap: 6}, Children: children}
			}),
		}}}
}

// SetupBanner is the window banner on Linux while the setup is not done or the dictionary is outdated, leading to this page; the page itself needs none.
func SetupBanner(cx *core.Scope, page string) core.Node {
	c := caps.Use(cx)
	client := rust.Use(cx)
	if page == ID || c.Platform != hostenv.PlatformLinux || client == nil || !client.Has(MethodSetupStatus) {
		return nil
	}
	status := core.NewSignal[*SetupStatus](cx, nil)
	rust.Do(cx, func(ctx context.Context) error {
		var s SetupStatus
		if err := client.Call(ctx, MethodSetupStatus, nil, &s); err != nil {
			return err
		}
		cx.Post(func() { status.Set(&s) })
		return nil
	}, func(error) {})
	return core.Dynamic(func(cx *core.Scope) core.Node {
		s := status.Get()
		if s == nil || s.Prepared && !s.DictionaryOutdated {
			return nil
		}
		title, text := locales.BannerFirst(cx), locales.BannerFirstText(cx)
		if s.Prepared {
			title, text = locales.BannerOutdated(cx), locales.BannerOutdatedText(cx)
		}
		return banner.Banner{Kind: banner.Warning, Title: title, Text: func() string { return text }, TestID: "setup-banner",
			Actions: []banner.Action{{Label: locales.BannerGo(cx), Primary: true, TestID: "setup-banner-go", OnPress: func() { shell.Navigate(cx, "settings:"+ID) }}}}
	})
}
