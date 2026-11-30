// Package voice is the 语音输入 settings page (route settings:voice), ported from the shared React page (voice-settings-content.tsx and its sections): turning voice input on, the recognition service and its configuration, Doubao's options, on-device models, text polishing, the voice hotkeys, recording behavior and the capture devices.
//
// Every choice is saved at once through prefs, as the shared page's draft was saved. A service switch is computed by the Rust core (voice_provider_update), which moves credentials between their slots and fills or clears the endpoint and model by the platform's policy, so the page never keeps a copy of the provider defaults. Text fields are checked by the same Rust rules the preferences store applies (voice_endpoint_issue, voice_credential_issue, voice_model_setting_check) before they are saved.
//
// Desktops show two tabs, 识别与输入 and 录音行为, with the service's configuration in a 服务配置 view of the page; phones show one column. HarmonyOS, the shared page's third layout, has no NSGo target.
package voice

import (
	"context"
	"strings"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"

	"msime/settings-nsgo/internal/pages/voice/locales"
	"msime/settings-nsgo/internal/platform"
	"msime/settings-nsgo/internal/prefs"
	"msime/settings-nsgo/internal/rust"
	"msime/settings-nsgo/internal/shell"
	"msime/settings-nsgo/internal/widgets/row"
	"msime/settings-nsgo/internal/widgets/selectrow"
	"msime/settings-nsgo/internal/widgets/switchrow"
	applocales "msime/settings-nsgo/locales"
)

// ID is the page's route id.
const ID = "voice"

// PanelSurface is the desktop surface route of the voice panel.
const PanelSurface = "voice"

func init() {
	shell.Register(shell.Page{ID: ID, Title: locales.Title, Icon: lucide.Mic, New: New,
		Keywords: func(cx *core.Scope) []string { return strings.Fields(locales.Keywords(cx)) }})
}

// New builds the page for the host it runs in.
func New(cx *core.Scope) core.Node {
	st := prefs.Use(cx)
	if st == nil {
		return core.View{}
	}
	p := newPage(cx, st)
	p.watchRuntime(cx)
	shape := core.NewMemo(cx, p.currentShape)
	asr := newSwitcher(cx, p, "asr")
	polish := newSwitcher(cx, p, "polish")
	asrTest := newTester(cx, p, "voice.asr")
	polishTest := newTester(cx, p, "voice.polish")
	if p.mobile {
		return core.View{TestID: "voice", Style: core.Style{Gap: 20}, Children: []core.Node{core.Dynamic(func(cx *core.Scope) core.Node {
			return p.mobileGroups(cx, shape.Get(), asr, polish, asrTest, polishTest)
		})}}
	}
	return core.View{TestID: "voice", Style: core.Style{Gap: 16}, Children: []core.Node{core.Show{
		When: p.serviceOpen.Get,
		Then: func(cx *core.Scope) core.Node {
			return core.Dynamic(func(cx *core.Scope) core.Node { return p.serviceView(cx, shape.Get(), polish, asrTest, polishTest) })
		},
		Else: func(cx *core.Scope) core.Node { return p.desktopMain(cx, shape, asr) },
	}}}
}

// desktopMain is the desktop page: 识别与输入 and 录音行为.
func (p *page) desktopMain(cx *core.Scope, shape *core.Memo[shape], asr *switcher) core.Node {
	tabs := ui.Tabs[string]{Label: locales.TabsLabel(cx), Value: p.tab.Get, OnChange: p.tab.Set, TestID: "voice-tabs", Options: []ui.Option[string]{
		{Value: "input", Label: locales.TabInput(cx), TestID: "voice-tab-input"},
		{Value: "recording", Label: locales.TabRecording(cx), TestID: "voice-tab-recording"},
	}}
	content := core.Dynamic(func(cx *core.Scope) core.Node {
		s := shape.Get()
		if p.tab.Get() == "recording" {
			return column("voice-recording", p.recordingGroup(cx), p.cueGroup(cx), p.devicesGroup(cx))
		}
		intro, help := p.intro(cx, s)
		return column("voice-input", intro, p.coreGroup(cx, s, asr, help, true), p.resultGroup(cx, false), p.hotkeysGroup(cx, s), p.toggleGroup(cx))
	})
	return core.View{Style: core.Style{Gap: 16}, Children: []core.Node{tabs, content}}
}

// serviceView is the desktop 服务配置 view: the recognition service's connection, then polishing. Back returns to the tabs.
func (p *page) serviceView(cx *core.Scope, s shape, polish *switcher, asrTest, polishTest *tester) core.Node {
	colors := ui.ColorsOf(cx)
	title := ui.Text(locales.ServiceConfig(cx), 17, ui.Medium, colors.Text)
	title.Role = core.RoleHeader
	header := core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 6}, Children: []core.Node{
		ui.IconButton{Icon: lucide.ChevronLeft, Label: applocales.Back(cx), OnPress: func() { p.serviceOpen.Set(false) }, TestID: "service-back"},
		title,
	}}
	var groups []core.Node
	if s.config {
		var advanced []core.Node
		if s.doubaoOptions {
			advanced = p.doubaoOptionRows(cx, false)
		}
		rows := p.asrRows(cx, s, true, advanced)
		if s.asrCreds {
			rows = append(rows, p.linuxCredentialRows(cx, "asr")...)
		}
		rows = append(rows, p.localRows(cx, s)...)
		rows = append(rows, nonNil(p.linuxAsrTestRow(cx), p.asrTestRow(cx, s, asrTest))...)
		groups = append(groups, row.Group{Title: locales.AsrServiceGroup(cx), Help: p.serviceHelp(cx, s), Rows: rows, TestID: "asr-service-group"})
	}
	groups = append(groups, p.polishGroup(cx, s, polish, polishTest))
	return column("voice-service", append([]core.Node{header}, groups...)...)
}

// serviceHelp is the 识别服务 group's "?": where Doubao's options go, while they show.
func (p *page) serviceHelp(cx *core.Scope, s shape) []string {
	if s.doubaoOptions {
		return []string{p.doubaoOptionsHelp(cx)}
	}
	return nil
}

// mobileGroups are the phone page, one column (the shared page's Android and iOS layout): the service first and its configuration, ending in its check, then the hotkeys, recording, how results are used, polishing as another service, and the rarely changed capture devices last.
func (p *page) mobileGroups(cx *core.Scope, s shape, asr, polish *switcher, asrTest, polishTest *tester) core.Node {
	intro, help := p.intro(cx, s)
	var config core.Node
	if s.config {
		rows := p.asrRows(cx, s, false, nil)
		if s.asrCreds {
			rows = append(rows, p.linuxCredentialRows(cx, "asr")...)
		}
		if s.doubaoOptions {
			rows = append(rows, p.doubaoOptionRows(cx, true)...)
		}
		rows = append(rows, p.localRows(cx, s)...)
		rows = append(rows, nonNil(p.linuxAsrTestRow(cx), p.asrTestRow(cx, s, asrTest))...)
		config = row.Group{Title: locales.AsrConfigGroup(cx), Help: p.serviceHelp(cx, s), Rows: rows, TestID: "asr-service-group"}
	}
	return column("voice-mobile", intro, p.coreGroup(cx, s, asr, help, false), config, p.hotkeysGroup(cx, s), p.recordingGroup(cx),
		p.cueGroup(cx), p.resultGroup(cx, p.showStreamPreedit()), p.polishGroup(cx, s, polish, polishTest), p.devicesGroup(cx))
}

func column(id string, nodes ...core.Node) core.Node {
	return core.View{TestID: id, Style: core.Style{Gap: 20}, Children: nonNil(nodes...)}
}

// intro is how voice starts on this host (VoiceInputIntroSection): a group of its own where it has an action (the desktop voice panel, iOS's in-app voice), else paragraphs for the "?" of the 识别 group.
func (p *page) intro(cx *core.Scope, s shape) (core.Node, []string) {
	switch {
	case s.local:
		if p.models != nil {
			return nil, []string{locales.LocalIntroModels(cx)}
		}
		return nil, []string{locales.LocalIntroPath(cx)}
	case s.system:
		if p.windows {
			return nil, []string{locales.SystemIntroWindows(cx)}
		}
		return nil, []string{locales.SystemIntro(cx)}
	case p.android:
		if p.showProviderSettings() {
			return nil, []string{locales.AndroidIntro(cx)}
		}
		return nil, []string{locales.AndroidSystemIntro(cx)}
	case p.ios:
		if p.canOpenPanel() {
			return row.Group{Title: locales.IosGroup(cx), Help: []string{locales.IosIntro(cx)}, TestID: "voice-intro",
				Rows: []core.Node{p.openPanelRow(cx, locales.IosVoice(cx), nil, locales.IosVoiceButton(cx))}}, nil
		}
		return nil, nil
	case p.macos:
		return nil, []string{locales.MacosIntro(cx)}
	}
	var help []string
	if p.linux {
		help = []string{locales.LinuxIntro(cx)}
	}
	if !p.canOpenPanel() {
		return nil, help
	}
	panelHelp := locales.OpenPanelHelp(cx)
	if p.linux {
		panelHelp = locales.OpenPanelHelpLinux(cx)
	}
	return row.Group{Title: locales.PanelGroup(cx), Help: help, TestID: "voice-intro",
		Rows: []core.Node{p.openPanelRow(cx, locales.OpenPanel(cx), []string{panelHelp}, locales.Open(cx))}}, nil
}

func (p *page) canOpenPanel() bool { return p.shell != nil && p.shell.Can(platform.CanOpenPanel) }

// openPanelRow opens the voice panel of the desktop client.
func (p *page) openPanelRow(cx *core.Scope, title string, help []string, label string) core.Node {
	problem := core.NewSignal(cx, "")
	sh := p.shell
	return buttonRow(title, help, label, ui.ButtonSecondary, func() {
		problem.Set("")
		rust.Do(cx, func(ctx context.Context) error { return sh.OpenPanel(ctx, PanelSurface) }, func(err error) {
			if err != nil {
				problem.Set(locales.OpenPanelFailed(cx, err.Error()))
			}
		})
	}, nil, nil, problem.Get, "open-panel")
}

// coreGroup is 识别 (VoiceInputCoreSection): voice input on or off, the recognition service, on desktops the 服务配置 entry with its state, and the language, which Doubao on macOS and Windows does not read and so does not show there (its value stays). Desktops add Doubao's 自动添加标点 and the live display here.
func (p *page) coreGroup(cx *core.Scope, s shape, asr *switcher, help []string, desktop bool) core.Node {
	rows := []core.Node{switchrow.Row{Title: locales.VoiceInput(cx), Help: []string{locales.VoiceInputHelp(cx)}, Checked: func() bool { return p.flag("enabled", true) },
		OnChange: p.setBool("enabled"), Disabled: p.busy, TestID: "voice-enabled"}}
	if p.showProviderSettings() {
		rows = append(rows, choiceRow(locales.AsrProvider(cx), nil, p.asrProviderOptions(cx, s), asr.value(p.provider),
			func(v string) { asr.change(v, p.asrExtra(v)) }, p.busy, asr.problem.Get, "asr-provider"))
	}
	if desktop && (s.config || p.polishVisible()) {
		rows = append(rows, linkRow(cx, locales.ServiceConfig(cx), func() string { return p.serviceStatusText(cx) }, func() { p.serviceOpen.Set(true) }, "service-config"))
	}
	if !(desktop && s.doubao && !p.linux) {
		var langHelp []string
		if s.system {
			langHelp = []string{locales.LanguageSystemHelp(cx)}
		}
		var opts []ui.Option[string]
		for _, l := range languageChoices(s.system) {
			opts = append(opts, ui.Option[string]{Value: l.Value, Label: l.Label, TestID: "voice-language-option-" + l.Value})
		}
		rows = append(rows, picker{Title: locales.Language(cx), Help: langHelp, CustomTitle: locales.LanguageCode(cx), Options: opts, MaxBytes: 64,
			Value: func() string { return p.str("language") }, OnChange: p.setString("language"), Disabled: p.busy, TestID: "voice-language"})
	}
	if desktop {
		if s.doubaoOptions {
			var puncHelp []string
			if p.showPunctuation() {
				puncHelp = []string{locales.AutoPunctuationHelp(cx)}
			}
			rows = append(rows, switchrow.Row{Title: locales.AutoPunctuation(cx), Help: puncHelp, Checked: func() bool { return p.flag("doubao_enable_punc", true) },
				OnChange: p.setBool("doubao_enable_punc"), Disabled: p.busy, TestID: "voice-auto-punctuation"})
		}
		if p.showStreamPreedit() {
			rows = append(rows, p.streamPreeditRow(cx))
		}
	}
	return row.Group{Title: locales.RecognitionGroup(cx), Help: help, Rows: rows, TestID: "voice-core-group"}
}

// serviceStatusText says serviceStatus.
func (p *page) serviceStatusText(cx *core.Scope) string {
	switch p.serviceStatus() {
	case statusModelChosen:
		return locales.StatusModelChosen(cx)
	case statusNoModel:
		return locales.StatusNoModel(cx)
	case statusFilled:
		return locales.StatusFilled(cx)
	case statusEmpty:
		return locales.StatusEmpty(cx)
	case statusIncomplete:
		return locales.StatusIncomplete(cx)
	}
	return ""
}

func (p *page) streamPreeditRow(cx *core.Scope) core.Node {
	return switchrow.Row{Title: locales.StreamPreedit(cx), Help: []string{locales.StreamPreeditHelp(cx)}, Checked: func() bool { return p.flag("stream_inline_preedit", false) },
		OnChange: p.setBool("stream_inline_preedit"), Disabled: p.busy, TestID: "voice-stream-preedit"}
}

// resultGroup is 识别结果 (VoiceRecognitionResultSection): the live display where asked, how the result reaches the application, and the punctuation of the result, as the host reads them.
func (p *page) resultGroup(cx *core.Scope, streamPreedit bool) core.Node {
	var rows []core.Node
	if streamPreedit {
		rows = append(rows, p.streamPreeditRow(cx))
	}
	if p.showCommitMode() {
		help := locales.CommitModeHelp(cx)
		if p.macos {
			help = locales.CommitModeHelpMacOS(cx)
		}
		rows = append(rows, selectrow.Row[string]{Title: locales.CommitMode(cx), Help: []string{help}, TestID: "voice-commit-mode",
			Options: options("voice-commit-mode", [2]string{"tsf", locales.CommitTsf(cx)}, [2]string{"sendinput", locales.CommitSendInput(cx)}, [2]string{"ctrl_v", locales.CommitPaste(cx)}),
			Value: func() string {
				if v := p.str("commit_mode"); v != "" {
					return v
				}
				return "tsf"
			},
			OnChange: p.setString("commit_mode"), Disabled: p.busy})
	}
	if p.showPunctuation() {
		rows = append(rows, selectrow.Row[string]{Title: locales.Punctuation(cx), Help: []string{locales.PunctuationHelp(cx)}, TestID: "voice-punctuation",
			Options: options("voice-punctuation", [2]string{"auto", locales.PunctuationAuto(cx)}, [2]string{"omit_trailing", locales.PunctuationOmitTrailing(cx)},
				[2]string{"omit_all", locales.PunctuationOmitAll(cx)}, [2]string{"space", locales.PunctuationSpace(cx)}),
			Value: func() string {
				if v := p.str("punctuation_mode"); v != "" {
					return v
				}
				return "auto"
			},
			OnChange: p.setString("punctuation_mode"), Disabled: p.busy})
	}
	if len(rows) == 0 {
		return nil
	}
	return row.Group{Title: locales.ResultGroup(cx), Rows: rows, TestID: "voice-result-group"}
}

// recordingGroup is 录音行为 (VoiceRecordingBehaviorSection); Android's keyboard handles both itself, so it has none.
func (p *page) recordingGroup(cx *core.Scope) core.Node {
	if p.android {
		return nil
	}
	help := locales.RecordingHelp(cx)
	if p.linux {
		help = locales.RecordingHelpLinux(cx)
	}
	return row.Group{Title: locales.RecordingGroup(cx), Help: []string{help}, TestID: "voice-recording-group", Rows: []core.Node{
		switchrow.Row{Title: locales.Sound(cx), Checked: func() bool { return p.flag("sound_enabled", true) }, OnChange: p.setBool("sound_enabled"),
			Disabled: p.busy, TestID: "voice-sound"},
		switchrow.Row{Title: locales.MuteSystemAudio(cx), Checked: func() bool { return p.flag("mute_system_audio", false) }, OnChange: p.setBool("mute_system_audio"),
			Disabled: p.busy, TestID: "voice-mute"},
	}}
}

// cueGroup is 提示音 (VoiceCueSwitchesSection), on hosts that read the start and end cues apart; with the cues off both are greyed.
func (p *page) cueGroup(cx *core.Scope) core.Node {
	if !p.showCueSwitches() || p.android {
		return nil
	}
	off := func() bool { return p.busy() || !p.flag("sound_enabled", true) }
	return row.Group{Title: locales.CueGroup(cx), TestID: "voice-cue-group", Rows: []core.Node{
		switchrow.Row{Title: locales.StartSound(cx), Checked: func() bool { return p.flag("start_sound", true) }, OnChange: p.setBool("start_sound"),
			Disabled: off, TestID: "voice-start-sound"},
		switchrow.Row{Title: locales.EndSound(cx), Checked: func() bool { return p.flag("end_sound", true) }, OnChange: p.setBool("end_sound"),
			Disabled: off, TestID: "voice-end-sound"},
	}}
}
