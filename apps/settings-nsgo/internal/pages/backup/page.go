// Package backup is Android's 备份 settings page (route settings:backup), as BackupPage draws it: exporting the settings, custom skins, common phrases, personal dictionary and input records into one zip on the device, and restoring from such a file after a new phone, a reinstall or a downgrade. Nothing goes through the cloud or needs an account. The file is not encrypted and shows typing habits, so the page warns about keeping it and an export asks for the system's device authentication first.
//
// The packing, checking and restoring are Android's LocalBackup and the files go through the storage access framework, so the host does them: native.backup_export remembers or forgets an export folder and exports, native.backup_import picks and checks a file, restores it or discards it. The page decides what to ask and says what happened.
package backup

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"

	"msime/settings-nsgo/internal/pages/backup/locales"
	"msime/settings-nsgo/internal/platform"
	"msime/settings-nsgo/internal/rust"
	"msime/settings-nsgo/internal/shell"
	"msime/settings-nsgo/internal/widgets/banner"
	"msime/settings-nsgo/internal/widgets/row"
)

// ID is the page's route id.
const ID = "backup"

func init() {
	shell.Register(shell.Page{ID: ID, Title: locales.Title, Icon: lucide.Archive, New: New,
		Keywords: func(cx *core.Scope) []string { return strings.Fields(locales.Keywords(cx)) }})
}

// Compatibility values of a prepared file (LocalBackupPolicy.Compatibility).
const (
	CompatibleOK = "ok"
	NotABackup   = "not_a_backup"
	NewerFormat  = "newer_format"
	Damaged      = "damaged"
)

// Prepared is a file the host copied in and checked, waiting for the user's word: its token and what its manifest says.
type Prepared struct {
	Prepared      bool   `json:"prepared"`
	Cancelled     bool   `json:"cancelled"`
	Token         string `json:"token"`
	Compatibility string `json:"compatibility"`
	App           string `json:"app"`
	AppVersion    string `json:"app_version"`
	CreatedAt     string `json:"created_at"`
	Phrases       int    `json:"phrases"`
	Words         int    `json:"words"`
	Learning      int    `json:"learning"`
}

// Created is when the backup was made in the device's time, as TimestampDisplayPolicy.formatLocal writes it, "" when the manifest's time is unusable.
func Created(iso string, loc *time.Location) string {
	t, err := time.Parse(time.RFC3339Nano, iso)
	if iso == "" || err != nil {
		return ""
	}
	return t.In(loc).Format("2006-01-02 15:04")
}

// Summary is the restore confirmation's message: where and when the backup came from, as far as its manifest says, what it holds (input records only when it has any, which older backups do not), and what restoring does.
func Summary(m locales.Messages, p Prepared, loc *time.Location) string {
	var b strings.Builder
	b.WriteString(m.PreviewStart())
	if source := strings.TrimSpace(p.App + " " + p.AppVersion); source != "" {
		b.WriteString(m.PreviewSource(source))
	}
	if created := Created(p.CreatedAt, loc); created != "" {
		b.WriteString(m.PreviewCreated(created))
	}
	b.WriteString(m.PreviewCounts(strconv.Itoa(max(p.Phrases, 0)), strconv.Itoa(max(p.Words, 0))))
	if p.Learning > 0 {
		b.WriteString(m.PreviewLearning(strconv.Itoa(p.Learning)))
	}
	b.WriteString(m.PreviewEnd())
	b.WriteString("\n\n")
	b.WriteString(m.PreviewMerge())
	return b.String()
}

// decode reads a host answer into out.
func decode(res any, out any) error {
	raw, err := json.Marshal(res)
	if err != nil {
		return err
	}
	return json.Unmarshal(raw, out)
}

// native calls the host's backup handler name with operation and the rest of data, and decodes the answer into out unless it is nil.
func native(ctx context.Context, sh platform.Shell, name, operation string, data map[string]any, out any) error {
	req := map[string]any{"operation": operation}
	for k, v := range data {
		req[k] = v
	}
	res, err := sh.CallNative(ctx, name, req)
	if err != nil || out == nil {
		return err
	}
	return decode(res, out)
}

// result is a dialog saying how an export or a restore went.
type result struct{ title, message string }

type page struct {
	cx    *core.Scope
	shell platform.Shell

	busy     *core.Signal[bool]
	progress *core.Signal[string]
	notice   *core.Signal[string]
	problem  *core.Signal[string]
	// folder is the export folder's line and saved whether one is remembered.
	folder *core.Signal[string]
	saved  *core.Signal[bool]
	// directoryGen counts the folder choices and clearings, so a read of the remembered folder that started before one of them does not undo it.
	directoryGen int

	result     *core.Signal[*result]
	confirming *core.Signal[*Prepared]
	// decided marks the shown confirmation as answered with 恢复, so closing it does not discard the file.
	decided bool
}

// New builds the page.
func New(cx *core.Scope) core.Node {
	sh := platform.Use(cx)
	m := locales.For(cx)
	p := &page{cx: cx, shell: sh, busy: core.NewSignal(cx, false), progress: core.NewSignal(cx, ""), notice: core.NewSignal(cx, ""),
		problem: core.NewSignal(cx, ""), folder: core.NewSignal(cx, m.DirectoryNone()), saved: core.NewSignal(cx, false),
		result: core.NewSignalFunc[*result](cx, nil, nil), confirming: core.NewSignalFunc[*Prepared](cx, nil, nil)}
	colors := ui.ColorsOf(cx)
	line := func(id string, text func() string, color func() core.Color) core.Node {
		return core.Show{When: func() bool { return text() != "" }, Then: func(*core.Scope) core.Node {
			t := ui.Textf(text, 12.5, ui.Regular, color)
			t.TestID = id
			t.Style.Padding = core.Symmetric(0, 12)
			return t
		}}
	}
	// The file is not encrypted: a risk, so it stays at the top of the page rather than behind a "?".
	children := []core.Node{banner.Banner{Kind: banner.Warning, Text: m.Privacy, TestID: "privacy"}}
	if sh == nil || !sh.Can(platform.CanCallNative) {
		return core.View{TestID: "backup", Style: core.Style{Gap: 16}, Children: children}
	}
	p.refreshDirectory()
	busy := p.busy.Get
	children = append(children,
		line("backup-progress", p.progress.Get, colors.Muted),
		line("backup-problem", p.problem.Get, colors.Danger),
		line("backup-notice", p.notice.Get, colors.Muted),
		row.Group{Title: m.BackupGroup(), Help: []string{m.BackupHelp()}, TestID: "backup-group", Rows: []core.Node{
			row.Row{Title: m.Directory(), Help: []string{m.DirectoryHelp()}, Status: p.folder.Get, TestID: "directory", Disabled: busy,
				Control: core.View{Style: core.Style{Direction: core.Row, Gap: 8}, Children: []core.Node{
					core.Show{When: p.saved.Get, Then: func(*core.Scope) core.Node {
						return ui.Button{Text: m.EveryTime(), Variant: ui.ButtonSecondary, TestID: "directory-clear", OnPress: p.clearDirectory}
					}},
					ui.Button{Text: m.ChooseDirectory(), Variant: ui.ButtonSecondary, TestID: "directory-choose", OnPress: p.chooseDirectory},
				}}},
			row.Row{Title: m.Export(), Help: []string{m.ExportHelp()}, TestID: "export", Disabled: busy,
				Control: ui.Button{Text: m.ExportButton(), TestID: "export-button", OnPress: p.export}},
		}},
		row.Group{Title: m.RestoreGroup(), Help: []string{m.RestoreHelp()}, TestID: "restore-group", Rows: []core.Node{
			row.Row{Title: m.Restore(), Help: []string{m.RestoreRowHelp()}, TestID: "restore", Disabled: busy,
				Control: ui.Button{Text: m.RestoreButton(), Variant: ui.ButtonSecondary, TestID: "restore-button", OnPress: p.prepare}},
		}},
		p.confirmDialog(cx),
		p.resultDialog(cx),
	)
	return core.View{TestID: "backup", Style: core.Style{Gap: 16}, Children: children}
}

// begin marks the page busy and clears the last outcome, false while another action runs.
func (p *page) begin() bool {
	if p.busy.GetUntracked() {
		return false
	}
	p.busy.Set(true)
	p.notice.Set("")
	p.problem.Set("")
	return true
}

func (p *page) finish() {
	p.busy.Set(false)
	p.progress.Set("")
}

// directoryState is native.backup_export's "directory" answer.
type directoryState struct {
	Saved     bool   `json:"saved"`
	Name      string `json:"name"`
	Available bool   `json:"available"`
}

// refreshDirectory reads the remembered export folder; one the device can no longer reach asks to be chosen again.
func (p *page) refreshDirectory() {
	m := locales.For(p.cx)
	gen := p.directoryGen
	var d directoryState
	rust.Do(p.cx, func(ctx context.Context) error {
		return native(ctx, p.shell, platform.NativeBackupExport, "directory", nil, &d)
	}, func(err error) {
		if err != nil || gen != p.directoryGen {
			return
		}
		p.saved.Set(d.Saved)
		switch {
		case !d.Saved:
			p.folder.Set(m.DirectoryNone())
		case d.Available:
			p.folder.Set(m.DirectoryChosen(d.Name))
		default:
			p.folder.Set(m.DirectoryUnavailable())
		}
	})
}

func (p *page) chooseDirectory() {
	if !p.begin() {
		return
	}
	p.directoryGen++
	m := locales.For(p.cx)
	var r struct {
		Chosen            bool   `json:"chosen"`
		Name              string `json:"name"`
		PickerUnavailable bool   `json:"picker_unavailable"`
	}
	rust.Do(p.cx, func(ctx context.Context) error {
		return native(ctx, p.shell, platform.NativeBackupExport, "choose_directory", nil, &r)
	}, func(err error) {
		p.finish()
		switch {
		case err != nil:
			p.problem.Set(m.DirectorySaveFailed())
		case r.PickerUnavailable:
			p.problem.Set(m.PickerUnavailable())
		case r.Chosen:
			p.saved.Set(true)
			p.folder.Set(m.DirectoryChosen(r.Name))
			p.notice.Set(m.DirectorySet())
		}
	})
}

func (p *page) clearDirectory() {
	if !p.begin() {
		return
	}
	p.directoryGen++
	m := locales.For(p.cx)
	rust.Do(p.cx, func(ctx context.Context) error {
		return native(ctx, p.shell, platform.NativeBackupExport, "clear_directory", nil, nil)
	}, func(err error) {
		p.finish()
		if err != nil {
			p.problem.Set(m.ClearFailed())
			return
		}
		p.saved.Set(false)
		p.folder.Set(m.DirectoryNone())
	})
}

// authentication is native.authenticate's answer.
type authentication struct {
	Authenticated bool `json:"authenticated"`
	Unavailable   bool `json:"unavailable"`
}

// export asks for the device authentication, then has the host write the backup into the remembered folder or a file the user picks.
func (p *page) export() {
	if !p.begin() {
		return
	}
	m := locales.For(p.cx)
	var auth authentication
	var authErr error
	var r struct {
		Cancelled   bool    `json:"cancelled"`
		ToDirectory bool    `json:"to_directory"`
		Message     *string `json:"message"`
	}
	rust.Do(p.cx, func(ctx context.Context) error {
		res, err := p.shell.CallNative(ctx, platform.NativeAuthenticate, map[string]any{"title": m.AuthTitle(), "reason": m.AuthReason()})
		if err == nil {
			err = decode(res, &auth)
		}
		if err != nil || !auth.Authenticated {
			authErr = err
			return nil
		}
		p.cx.Post(func() { p.progress.Set(m.Exporting()) })
		return native(ctx, p.shell, platform.NativeBackupExport, "export", nil, &r)
	}, func(err error) {
		p.finish()
		switch {
		case authErr != nil || auth.Unavailable:
			p.problem.Set(m.AuthUnavailable())
		case !auth.Authenticated:
			p.problem.Set(m.AuthFailed())
		case err == nil && r.Cancelled:
		case err == nil && r.Message != nil:
			p.result.Set(&result{m.Export(), *r.Message})
		case r.ToDirectory:
			p.result.Set(&result{m.Export(), m.ExportDirectoryFailed()})
		default:
			p.result.Set(&result{m.Export(), m.ExportFailed()})
		}
	})
}

// prepare has the host pick a file, copy it in and check it whole; only a complete backup this version can read reaches the confirmation.
func (p *page) prepare() {
	if !p.begin() {
		return
	}
	m := locales.For(p.cx)
	var r Prepared
	rust.Do(p.cx, func(ctx context.Context) error {
		return native(ctx, p.shell, platform.NativeBackupImport, "prepare", nil, &r)
	}, func(err error) {
		p.finish()
		switch {
		case err == nil && r.Cancelled:
		case err != nil || !r.Prepared:
			p.result.Set(&result{m.Restore(), m.Unreadable()})
		case r.Compatibility == NotABackup:
			p.result.Set(&result{m.Restore(), m.NotABackup()})
		case r.Compatibility == NewerFormat:
			p.result.Set(&result{m.Restore(), m.NewerFormat()})
		case r.Compatibility == CompatibleOK && r.Token != "":
			p.decided = false
			p.confirming.Set(&r)
		default:
			p.result.Set(&result{m.Restore(), m.Damaged()})
		}
	})
}

// restore merges the prepared file in.
func (p *page) restore(r Prepared) {
	if !p.begin() {
		p.discard(r)
		return
	}
	m := locales.For(p.cx)
	p.progress.Set(m.Restoring())
	var out struct {
		Message *string `json:"message"`
	}
	rust.Do(p.cx, func(ctx context.Context) error {
		return native(ctx, p.shell, platform.NativeBackupImport, "restore", map[string]any{"token": r.Token}, &out)
	}, func(err error) {
		p.finish()
		if err != nil || out.Message == nil {
			p.result.Set(&result{m.Restore(), m.RestoreFailed()})
			return
		}
		p.result.Set(&result{m.Restore(), *out.Message})
	})
}

// discard deletes the copy of a file the user did not restore; a failure leaves it to the system's cache cleaning, as on Android.
func (p *page) discard(r Prepared) {
	rust.Do(p.cx, func(ctx context.Context) error {
		return native(ctx, p.shell, platform.NativeBackupImport, "discard", map[string]any{"token": r.Token}, nil)
	}, nil)
}

func (p *page) confirmDialog(cx *core.Scope) core.Node {
	m := locales.For(cx)
	return core.Dynamic(func(cx *core.Scope) core.Node {
		r := p.confirming.Get()
		if r == nil {
			return core.View{}
		}
		prepared := *r
		return ui.AlertDialog{Open: func() bool { return p.confirming.Get() != nil }, OnOpenChange: func(o bool, _ base.Reason) {
			if o {
				return
			}
			p.confirming.Set(nil)
			if !p.decided {
				p.discard(prepared)
			}
		}, Title: m.Restore(), Description: Summary(m, prepared, time.Local), TestID: "restore-confirm", Actions: []ui.AlertAction{
			{Text: m.Cancel(), Variant: ui.ButtonSecondary, TestID: "restore-confirm-cancel"},
			{Text: m.RestoreConfirm(), TestID: "restore-confirm-ok", OnPress: func() {
				p.decided = true
				p.restore(prepared)
			}},
		}}
	})
}

func (p *page) resultDialog(cx *core.Scope) core.Node {
	m := locales.For(cx)
	return core.Dynamic(func(cx *core.Scope) core.Node {
		r := p.result.Get()
		if r == nil {
			return core.View{}
		}
		return ui.AlertDialog{Open: func() bool { return p.result.Get() != nil }, OnOpenChange: func(o bool, _ base.Reason) {
			if !o {
				p.result.Set(nil)
			}
		}, Title: r.title, Description: r.message, TestID: "backup-result", Actions: []ui.AlertAction{{Text: m.Ok(), TestID: "backup-result-ok"}}}
	})
}
