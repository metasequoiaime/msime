package dictionary

import (
	"context"
	"errors"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"

	"msime/settings-nsgo/internal/hostenv"
	"msime/settings-nsgo/internal/pages/dictionary/locales"
	"msime/settings-nsgo/internal/pages/dictionary/textfile"
	"msime/settings-nsgo/internal/platform"
	"msime/settings-nsgo/internal/rust"
	"msime/settings-nsgo/internal/shell"
	"msime/settings-nsgo/internal/widgets/row"
	"msime/settings-nsgo/internal/widgets/selectrow"
	"msime/settings-nsgo/internal/widgets/switchrow"
)

// millisecond keeps the delays below readable.
const millisecond = time.Millisecond

// importTypes are the files the import picker offers.
var importTypes = []string{".txt", ".tsv", ".yaml", ".yml", ".scel", "text/plain"}

// cloudDictionarySurface is the desktop panel route of the 云词库.
const cloudDictionarySurface = "cloud-dictionary"

// vocabularyRoute is the 背单词 sub-page.
const vocabularyRoute = "settings:vocabulary"

// manageGroups are the 管理词库 tab's groups: imports and exports, the dictionary sync, the 云词库 panel, the dictionary updates, the sub-pages and, last as the dangerous one, the learned data.
func (p *page) manageGroups(cx *core.Scope) []core.Node {
	groups := []core.Node{p.transferGroup(cx)}
	if p.sync != nil {
		groups = append(groups, p.sync.settingsGroup(cx), p.sync.devicesGroup(cx))
	}
	if !p.mobile && p.shell != nil && p.shell.Can(platform.CanOpenPanel) {
		groups = append(groups, p.cloudGroup(cx))
	}
	groups = append(groups, newUpdates(cx, p).group(cx))
	if p.caps.Page("vocabulary") {
		if _, ok := shell.Lookup("vocabulary"); ok {
			groups = append(groups, p.moreGroup(cx))
		}
	}
	if p.resetOffered() {
		groups = append(groups, p.learnedGroup(cx))
	}
	return groups
}

// resetOffered reports whether clearing the learned data is offered: only the desktop input methods' learning lives in the dictionary this page reaches; a phone's keyboard keeps its own.
func (p *page) resetOffered() bool {
	return p.platform == hostenv.PlatformMacOS || p.platform == hostenv.PlatformLinux || p.platform == hostenv.PlatformWindows
}

// transferGroup is 导入与导出: the personal dictionary and the file format of the next import or export, and the three actions.
func (p *page) transferGroup(cx *core.Scope) core.Node {
	m := locales.For(cx)
	kindOptions := make([]ui.Option[Kind], 0, len(kinds))
	for _, k := range kinds {
		kindOptions = append(kindOptions, ui.Option[Kind]{Value: k, Label: kindTitle(m, k)})
	}
	kindRow := selectrow.Row[Kind]{Title: locales.PersonalKind(cx), Options: kindOptions, Value: p.kind.Get, Disabled: p.busy.Get, TestID: "transfer-kind",
		OnChange: func(k Kind) {
			p.kind.Set(k)
			p.format.Set(formatForKind(k, p.format.GetUntracked()))
		}}
	formatRow := core.Dynamic(func(cx *core.Scope) core.Node {
		var options []ui.Option[Format]
		for _, f := range formats(p.kind.Get(), p.scelAvailable()) {
			options = append(options, ui.Option[Format]{Value: f, Label: formatTitle(locales.For(cx), f)})
		}
		return selectrow.Row[Format]{Title: locales.FileFormat(cx), Options: options, Value: p.format.Get, OnChange: p.format.Set,
			Disabled: p.busy.Get, TestID: "transfer-format"}
	})
	actions := core.View{Style: core.Style{Direction: core.Row, Gap: 8, Padding: core.Symmetric(8, 12), Wrap: core.Wrap}, Children: []core.Node{
		ui.Button{Text: locales.Import(cx), Variant: ui.ButtonSecondary, Disabled: p.busy.Get, TestID: "import", OnPress: p.pickImport},
		ui.Button{Text: locales.ExportKind(cx), Variant: ui.ButtonSecondary, TestID: "export",
			Disabled: func() bool { return p.busy.Get() || p.format.Get().importOnly() }, OnPress: p.exportKind},
		ui.Button{Text: locales.ExportAll(cx), Variant: ui.ButtonSecondary, Disabled: p.busy.Get, TestID: "export-all", OnPress: p.exportAll},
	}}
	help := locales.TransferHelpNoScel(cx)
	if p.scelAvailable() {
		help = locales.TransferHelp(cx)
	}
	return row.Group{Title: locales.TransferGroup(cx), Help: []string{help}, TestID: "transfer",
		Rows: []core.Node{kindRow, formatRow, actions}}
}

// scelAvailable reports whether the core turns Sogou cell dictionaries into text, which adds the format for pinyin.
func (p *page) scelAvailable() bool { return p.api.client.Has(methodScelText) }

// pickImport shows the file picker and imports the file picked.
func (p *page) pickImport() {
	if p.actionBusy || p.busy.GetUntracked() {
		return
	}
	p.cx.PickFiles(core.PickFilesOptions{Types: importTypes}, func(files []core.File, err error) {
		if err != nil {
			p.clearFeedback()
			p.err.Set(locales.PickFailed(p.cx, err.Error()))
			return
		}
		if len(files) == 0 {
			return
		}
		p.importFile(files[0])
	})
}

// readFile reads at most limit bytes of f, tooLarge the page's sentence for a larger file.
func readFile(f core.File, limit int, tooLarge string) ([]byte, error) {
	data, err := textfile.Read(f, limit)
	if errors.Is(err, textfile.ErrTooLarge) {
		return nil, &pageError{tooLarge}
	}
	return data, err
}

// importFile imports f into the current kind. The format is decided here, from the file name, since the format select's new value is not what this import should wait for. A Sogou cell dictionary (chosen, or recognised by its header) is turned into standard text through dictionary_scel_text first and then imported like any text file.
func (p *page) importFile(f core.File) {
	kind := p.kind.GetUntracked()
	chosen := p.format.GetUntracked()
	format := fileFormat(f.Name, chosen)
	if format != chosen && (format != FormatScel || kind == KindPinyin) {
		p.format.Set(format)
	}
	m := locales.For(p.cx)
	label := kindLabel(m, kind)
	var result ImportResult
	var source string
	var scel bool
	p.action(func(ctx context.Context) error {
		limit := MaxFileBytes
		if format == FormatScel {
			limit = MaxScelBytes
		}
		tooLarge := m.FileTooLarge(textfile.SizeLabel(limit))
		if format == FormatScel {
			tooLarge = m.ScelTooLarge(textfile.SizeLabel(limit))
		}
		data, err := readFile(f, limit, tooLarge)
		if err != nil {
			return err
		}
		text := ""
		textFormat := format
		if scel = format == FormatScel || (p.scelAvailable() && isScel(data)); scel {
			if kind != KindPinyin {
				return &pageError{m.ScelPinyinOnly()}
			}
			if len(data) > MaxScelBytes {
				return &pageError{m.ScelTooLarge(textfile.SizeLabel(MaxScelBytes))}
			}
			converted, err := p.api.scelText(ctx, data)
			if err != nil {
				return err
			}
			text, textFormat, source = converted.Text, FormatStandard, scelSource(m, converted.Name, converted.Entries)
		} else if text, err = textfile.Decode(data); err != nil {
			return &pageError{m.FileUnreadable()}
		}
		result, err = p.api.importText(ctx, kind, textFormat, text, newRequestID("ui-import"))
		return err
	}, func() {
		notice := describeImport(m, label, result, source)
		if scel {
			notice += m.ScelPersonalUse()
		}
		p.notice.Set(notice)
		p.changed()
		p.reload(0)
	}, func(err error) string { return importFailure(m, label, err) }, false)
}

// begin and end bracket an action that ends on the graph goroutine after a dialog, such as an export waiting for the save dialog.
func (p *page) begin() bool {
	if p.actionBusy || p.busy.GetUntracked() {
		return false
	}
	p.actionBusy = true
	p.clearFeedback()
	p.busy.Set(true)
	return true
}

func (p *page) end() {
	p.actionBusy = false
	p.busy.Set(false)
}

// deliver shows the save dialog for body named name and reports the outcome: saved says what was exported and where.
func (p *page) deliver(name, body string, saved func(path string) string) {
	p.cx.SaveFile(core.SaveOptions{Name: name, MIME: "text/plain", Data: []byte(body)}, func(ok bool, path string, err error) {
		p.end()
		switch {
		case err != nil:
			p.notice.Set("")
			p.err.Set(locales.SaveFileFailed(p.cx, err.Error()))
		case !ok:
			p.notice.Set(locales.ExportCancelled(p.cx))
		default:
			p.notice.Set(saved(path))
		}
	})
}

// exportKind exports the user's entries of the current kind in the chosen format.
func (p *page) exportKind() {
	kind, format := p.kind.GetUntracked(), p.format.GetUntracked()
	m := locales.For(p.cx)
	switch format {
	case FormatHans:
		p.err.Set(m.HansImportOnly())
		return
	case FormatScel:
		p.err.Set(m.ScelImportOnly())
		return
	}
	if !p.begin() {
		return
	}
	host := format
	if host == FormatRime {
		host = FormatStandard
	}
	var body string
	var rows int
	rust.Do(p.cx, func(ctx context.Context) error {
		text, err := p.api.exportText(ctx, kind, host)
		if err != nil {
			return err
		}
		body, rows, err = exportPayload(kind, format, text)
		return err
	}, func(err error) {
		if err != nil {
			p.end()
			p.err.Set(errorMessage(m, err, m.ExportFailed(), ""))
			return
		}
		if rows == 0 {
			p.end()
			p.err.Set(m.NothingToExport())
			return
		}
		p.deliver(exportName(m, kind), body, func(path string) string {
			if path == "" {
				return m.Exported(itoa(rows))
			}
			return m.ExportedTo(itoa(rows), path)
		})
	})
}

// exportAll exports every user entry of every kind in one file.
func (p *page) exportAll() {
	if !p.begin() {
		return
	}
	m := locales.For(p.cx)
	p.notice.Set(m.ReadingAll())
	var body string
	var rows int
	rust.Do(p.cx, func(ctx context.Context) error {
		entries, err := p.api.allUserEntries(ctx, func(e Entry) int { return len(personalExportRow(m, e)) })
		if err != nil {
			return err
		}
		body, rows, err = personalExportPayload(m, entries)
		return err
	}, func(err error) {
		if err != nil {
			p.end()
			p.notice.Set("")
			p.err.Set(errorMessage(m, err, m.ExportAllFailed(), ""))
			return
		}
		if rows == 0 {
			p.end()
			p.notice.Set(m.NothingToExportAll())
			return
		}
		p.deliver(m.ExportNameAll(), body, func(path string) string {
			if path == "" {
				return m.ExportedAll(itoa(rows))
			}
			return m.ExportedAllTo(itoa(rows), path)
		})
	})
}

// cloudGroup is 云词库: the panel that manages the words synced to the account and their backups opens beside the settings.
func (p *page) cloudGroup(cx *core.Scope) core.Node {
	failed := core.NewSignal(cx, "")
	return actionGroup(cx, groupSpec{title: locales.CloudGroup(cx), testID: "cloud", rows: []actionRow{{
		title: locales.CloudTitle(cx), help: []string{locales.CloudHelp(cx)}, button: locales.CloudOpen(cx), testID: "cloud-open",
		status: failed.Get,
		press: func() {
			failed.Set("")
			shell := p.shell
			rust.Do(p.cx, func(ctx context.Context) error { return shell.OpenPanel(ctx, cloudDictionarySurface) }, func(err error) {
				if err != nil {
					failed.Set(locales.CloudOpenFailed(p.cx))
				}
			})
		}}}})
}

// moreGroup is 更多: the sub-pages reached from this page.
func (p *page) moreGroup(cx *core.Scope) core.Node {
	return actionGroup(cx, groupSpec{title: locales.MoreGroup(cx), testID: "more", rows: []actionRow{{
		title: locales.VocabularyTitle(cx), help: []string{locales.VocabularyHelp(cx)}, button: locales.OpenPage(cx), testID: "more-vocabulary",
		press: func() { shell.Navigate(p.cx, vocabularyRoute) }}}})
}

// learnedGroup is 学习数据: clearing the frequencies, the user dictionary and the pinyin learning, with its outcome under the button that caused it.
func (p *page) learnedGroup(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	outcome := core.Show{When: func() bool { return p.learnedErr.Get() != "" || p.learnedNotice.Get() != "" }, Then: func(cx *core.Scope) core.Node {
		children := []core.Node{}
		if p.learnedErr.GetUntracked() != "" {
			t := ui.Textf(p.learnedErr.Get, 12, ui.Regular, colors.Danger)
			t.TestID = "learned-error"
			children = append(children, t)
		}
		if p.learnedNotice.GetUntracked() != "" {
			t := ui.Textf(p.learnedNotice.Get, 12, ui.Regular, colors.Muted)
			t.TestID = "learned-notice"
			children = append(children, t)
		}
		return core.View{Style: core.Style{Gap: 4, Padding: core.Symmetric(6, 12)}, Children: children}
	}}
	return actionGroup(cx, groupSpec{title: locales.LearnedGroup(cx), testID: "learned", extra: []core.Node{outcome}, rows: []actionRow{{
		title: locales.LearnedTitle(cx), help: []string{locales.LearnedHelp(cx)}, button: locales.LearnedButton(cx), danger: true,
		disabled: p.busy.Get, testID: "reset-learned", press: p.askReset}}})
}

func (p *page) askReset() {
	if p.actionBusy || p.busy.GetUntracked() {
		return
	}
	m := locales.For(p.cx)
	p.confirm.ask(confirmation{title: m.ResetTitle(), message: m.ResetMessage(), confirm: m.ResetConfirm(), danger: true, yes: p.reset})
}

// reset clears all learned data; the page then shows the cleared dictionary, and a list sent before the reset can no longer bring old entries back.
func (p *page) reset() {
	m := locales.For(p.cx)
	p.action(func(ctx context.Context) error { return p.api.reset(ctx) }, func() {
		p.listGen++
		p.entries.Set(nil)
		p.offset.Set(0)
		p.hasMore.Set(false)
		p.status.Set(m.ResetStatus())
		p.pending.Set(0)
		p.failures.Set(nil)
		p.snapshotErr.Set("")
		p.learnedNotice.Set(m.ResetDone())
		p.changed()
	}, func(err error) string { return errorMessage(m, err, m.ResetFailed(), "") }, true)
}

// updatePoll is how often the update status is read while the group shows (useDictionaryUpdates).
const updatePoll = 2 * time.Second

// updates is 词库更新: the official dictionary's independent updates, run by the shared host.
type updates struct {
	p       *page
	cx      *core.Scope
	status  *core.Signal[*UpdateStatus]
	failed  *core.Signal[bool]
	gen     int
	pending int
}

func newUpdates(cx *core.Scope, p *page) *updates {
	u := &updates{p: p, cx: cx, status: core.NewSignal[*UpdateStatus](cx, nil), failed: core.NewSignal(cx, false)}
	// The settings ask for the daily automatic check as they open; the host throttles it.
	rust.Do(cx, func(ctx context.Context) error {
		_, err := p.api.updates(ctx, "automatic", nil)
		return err
	}, nil)
	u.run("status", nil)
	var tick func()
	tick = func() {
		u.run("status", nil)
		cx.AfterFunc(updatePoll, tick)
	}
	cx.AfterFunc(updatePoll, tick)
	return u
}

// run sends command; a poll waits for a request still on its way rather than overtaking it, and only the latest request's answer lands.
func (u *updates) run(command string, enabled *bool) {
	if command == "status" && u.pending != 0 && u.pending == u.gen {
		return
	}
	u.gen++
	gen := u.gen
	u.pending = gen
	var got UpdateStatus
	rust.Do(u.cx, func(ctx context.Context) error {
		var err error
		got, err = u.p.api.updates(ctx, command, enabled)
		return err
	}, func(err error) {
		if u.pending == gen {
			u.pending = 0
		}
		if gen != u.gen {
			return
		}
		if err != nil {
			u.failed.Set(true)
			return
		}
		u.failed.Set(false)
		u.status.Set(&got)
	})
}

func (u *updates) running() bool {
	s := u.status.Get()
	return s != nil && (s.Phase == "checking" || s.Phase == "downloading")
}

// message is the group's note: a failure, the phase, or what the last check found.
func (u *updates) message(cx *core.Scope) string {
	if u.failed.Get() {
		return locales.UpdatesUnavailable(cx)
	}
	s := u.status.Get()
	switch {
	case s == nil:
		return ""
	case s.Error != nil:
		return locales.UpdateFailed(cx)
	case s.Phase == "checking":
		return locales.UpdateChecking(cx)
	case s.Phase == "downloading":
		return locales.UpdateDownloading(cx, itoa(int(s.DownloadedBytes/(1<<20))), itoa(int((s.TotalBytes+(1<<20)-1)/(1<<20))))
	case s.PendingRestart:
		return locales.UpdateReady(cx)
	case s.Phase == "current":
		return locales.UpdateCurrent(cx)
	}
	return ""
}

func (u *updates) group(cx *core.Scope) core.Node {
	noStatus := func() bool { return u.status.Get() == nil }
	auto := switchrow.Row{Title: locales.AutoUpdate(cx), Help: []string{locales.AutoUpdateHelp(cx)}, TestID: "auto-update", Disabled: noStatus,
		Checked: func() bool {
			if s := u.status.Get(); s != nil {
				return s.Enabled
			}
			return true
		},
		OnChange: func(on bool) { u.run("configure", &on) }}
	version := row.Row{Title: locales.DictionaryVersion(cx), TestID: "dictionary-version", Status: func() string {
		if s := u.status.Get(); s != nil {
			return s.Version
		}
		return locales.Reading(cx)
	}}
	check := actionRow{title: locales.CheckUpdates(cx), button: locales.CheckButton(cx), testID: "check-updates",
		buttonText: func() string {
			if u.running() {
				return locales.Updating(cx)
			}
			return locales.CheckButton(cx)
		},
		disabled: func() bool { return u.running() || noStatus() }, press: func() { u.run("check", nil) }}
	rollback := core.Show{When: func() bool { s := u.status.Get(); return s != nil && s.CanRollback }, Then: func(cx *core.Scope) core.Node {
		return actionRow{title: locales.Rollback(cx), help: []string{locales.RollbackHelp(cx)}, button: locales.RollbackButton(cx), testID: "rollback",
			disabled: u.running, press: func() { u.run("rollback", nil) }}.node(cx)
	}}
	return row.Group{Title: locales.UpdatesGroup(cx), TestID: "updates", Note: func() string { return u.message(cx) },
		Rows: []core.Node{auto, version, check.node(cx), rollback}}
}
