package expression

import (
	"context"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"

	"msime/settings-nsgo/internal/pages/ai/providers"
	"msime/settings-nsgo/internal/pages/expression/locales"
	"msime/settings-nsgo/internal/platform"
	"msime/settings-nsgo/internal/rust"
	"msime/settings-nsgo/internal/widgets/packrow"
	"msime/settings-nsgo/internal/widgets/row"
	"msime/settings-nsgo/internal/widgets/selectrow"
	"msime/settings-nsgo/internal/widgets/switchrow"
)

// The embedded offline translation model's methods (ffi/local_translation.rs): its fixed catalog, the settings write that also turns the other services off (client-core local_translation::save_selection), and one translation, as a job cancelled through local_translation_cancel.
const (
	MethodLocalCatalog   = "local_translation_catalog"
	MethodLocalSettings  = "local_translation_settings"
	MethodLocalTranslate = "local_translation"
)

// localTrialLimit is the longest text one local translation takes, in characters.
const localTrialLimit = 256

// LocalCatalog is local_translation_catalog's value.
type LocalCatalog struct {
	Available bool   `json:"available"`
	Source    string `json:"source"`
	Pack      string `json:"pack"`
	Model     string `json:"model"`
	Size      int64  `json:"size"`
	Languages []struct {
		Code string `json:"code"`
		Name string `json:"name"`
	} `json:"languages"`
}

// ValidTrial reports whether text is one the model takes: some non-space text, at most 256 characters, no control characters and no model markup (the Rust request's validation).
func ValidTrial(text string) bool {
	if strings.TrimSpace(text) == "" || utf8.RuneCountInString(text) > localTrialLimit || strings.Contains(text, "<|plamo:") {
		return false
	}
	for _, r := range text {
		if unicode.IsControl(r) {
			return false
		}
	}
	return true
}

// localGroup is 本地模型翻译, the desktop translation windows' settings on this page: turning the PLaMo model on (which turns the online services off), its target language, the model's download, import and removal, its source, and a trial translation.
func (p *page) localGroup(cx *core.Scope) core.Node {
	if p.client == nil || !p.client.Has(MethodLocalCatalog) || !p.client.Has(MethodLocalSettings) {
		return nil
	}
	catalog := core.NewSignalFunc[*LocalCatalog](cx, nil, nil)
	var out LocalCatalog
	client := p.client
	rust.Do(cx, func(ctx context.Context) error { return client.Call(ctx, MethodLocalCatalog, nil, &out) }, func(err error) {
		if err == nil {
			catalog.Set(&out)
		}
	})
	return core.Dynamic(func(cx *core.Scope) core.Node {
		c := catalog.Get()
		if c == nil {
			return core.View{}
		}
		if !c.Available || p.packs == nil {
			return row.Group{Title: locales.LocalGroup(cx), Help: []string{locales.LocalGroupHelp(cx)}, TestID: "local-group",
				Note: func() string { return locales.LocalUnavailable(cx) }}
		}
		return p.localRows(cx, *c)
	})
}

func (p *page) localRows(cx *core.Scope, c LocalCatalog) core.Node {
	saving := core.NewSignal(cx, false)
	notice := core.NewSignal(cx, "")
	confirm := core.NewSignal(cx, false)
	k := p.packs
	installed := func() bool { return k.installed(c.Pack) }
	enabled := func() bool { return p.tr().LocalEnabled }
	target := func() string { return p.tr().LocalTarget }
	supported := func() bool {
		for _, l := range c.Languages {
			if l.Code == target() {
				return true
			}
		}
		return false
	}
	// save writes the selection through local_translation_settings at the revision the page shows; a page with edits still saving waits, so the revision is the file's.
	save := func(on bool, language string, done func()) {
		if saving.GetUntracked() || p.st.Dirty() {
			return
		}
		saving.Set(true)
		notice.Set("")
		request := map[string]any{"directory": p.st.Directory(), "update": map[string]any{
			"expected_revision": p.st.Revision(), "enabled": on, "target_language": language}}
		rust.Do(cx, func(ctx context.Context) error { return p.client.Call(ctx, MethodLocalSettings, request, nil) }, func(err error) {
			saving.Set(false)
			p.st.Reload()
			if err != nil {
				if strings.Contains(providers.Code(err), "conflict") || strings.Contains(providers.Code(err), "changed") {
					notice.Set(locales.LocalConflict(cx))
				} else {
					notice.Set(locales.LocalFailed(cx))
				}
				return
			}
			if done != nil {
				done()
			}
		})
	}
	busy := func() bool { return p.busy() || saving.Get() || k.busy(c.Pack) || p.st.Dirty() }
	languages := make([]ui.Option[string], 0, len(c.Languages))
	for _, l := range c.Languages {
		languages = append(languages, ui.Option[string]{Value: l.Code, Label: l.Name})
	}
	pickFile := func() {
		cx.PickFiles(core.PickFilesOptions{Types: []string{".gguf"}},
			func(files []core.File, err error) {
				if err != nil || len(files) == 0 || files[0].Path == "" {
					return
				}
				k.install(c.Pack, []string{files[0].Path})
			})
	}
	rows := []core.Node{
		switchrow.Row{Title: locales.LocalEnable(cx), TestID: "local-enable", Checked: enabled,
			OnChange: func(on bool) { save(on, core.Untracked(cx, target), nil) },
			// Turning it on needs the model; turning it off never does.
			Disabled: func() bool { return busy() || (!installed() && !enabled()) }},
		selectrow.Row[string]{Title: locales.LocalTarget(cx), TestID: "local-target", Options: languages, Value: target,
			Status: func() string {
				if !supported() {
					return locales.LocalUnsupported(cx)
				}
				return ""
			},
			OnChange: func(v string) { save(core.Untracked(cx, enabled), v, nil) }, Disabled: busy},
		packrow.Row{Title: locales.LocalModel(cx), Help: []string{locales.LocalModelHelp(cx)}, TestID: "local-model",
			Meta: func() string {
				if m := k.meta(cx, c.Pack); m != "" {
					return c.Model + " · " + m
				}
				return c.Model
			},
			State:     func() packrow.State { return k.state(c.Pack) },
			OnInstall: func() { k.install(c.Pack, nil) },
			OnCancel:  func() { k.cancel(c.Pack) },
			OnRemove:  func() { confirm.Set(true) },
			Disabled:  func() bool { return p.busy() || saving.Get() }},
		row.Row{Title: locales.LocalImport(cx), TestID: "local-import",
			Control: ui.Button{Text: locales.LocalImport(cx), Variant: ui.ButtonSecondary, Size: ui.SizeSmall, TestID: "local-import-button",
				Disabled: busy, OnPress: pickFile}},
	}
	if p.shell != nil && p.shell.Can(platform.CanOpenURL) && c.Source != "" {
		failed := core.NewSignal(cx, "")
		rows = append(rows, row.Row{Title: locales.LocalSource(cx), Problem: failed.Get, TestID: "local-source",
			Control: ui.Button{Text: locales.LocalSourceOpen(cx), Variant: ui.ButtonGhost, Size: ui.SizeSmall, TestID: "local-source-open",
				OnPress: func() {
					shell := p.shell
					rust.Do(cx, func(ctx context.Context) error { return shell.OpenURL(ctx, c.Source) }, func(err error) {
						if err != nil {
							failed.Set(err.Error())
						}
					})
				}}})
	}
	if p.client.Has(MethodLocalTranslate) {
		rows = append(rows, p.localTrial(cx, installed, target))
	}
	rows = append(rows, line(cx, notice.Get, true, "local-notice"),
		core.Show{When: confirm.Get, Then: func(cx *core.Scope) core.Node {
			return ui.AlertDialog{Open: confirm.Get, TestID: "local-remove-confirm",
				OnOpenChange: func(open bool, _ base.Reason) { confirm.Set(open) },
				Title:        locales.LocalRemoveTitle(cx), Description: locales.LocalRemoveMessage(cx),
				Actions: []ui.AlertAction{
					{Text: locales.LocalCancel(cx), Variant: ui.ButtonSecondary, TestID: "local-remove-cancel"},
					{Text: locales.LocalRemove(cx), Variant: ui.ButtonPrimary, Color: ui.ColorsOf(cx).Danger, TestID: "local-remove-yes",
						OnPress: func() {
							// The model goes only after the selection is off, so the input method never points at a missing model.
							remove := func() { k.remove(c.Pack, nil) }
							if core.Untracked(cx, enabled) {
								save(false, core.Untracked(cx, target), remove)
								return
							}
							remove()
						}},
				}}
		}})
	return row.Group{Title: locales.LocalGroup(cx), Help: []string{locales.LocalGroupHelp(cx)}, Rows: rows, TestID: "local-group"}
}

// localTrial translates one sentence with the model as a job the user can stop.
func (p *page) localTrial(cx *core.Scope, installed func() bool, target func() string) core.Node {
	text := core.NewSignal(cx, "")
	output := core.NewSignal(cx, "")
	status := core.NewSignal(cx, "")
	running := core.NewSignalFunc[*rust.Job](cx, nil, nil)
	pending := core.NewSignal(cx, false)
	stop := false
	// The owner cancels a translation still running when the row goes, also one whose job.start was still in flight.
	owner := rust.NewOwner(cx)
	translate := func() {
		input := text.GetUntracked()
		if !ValidTrial(input) {
			status.Set(locales.LocalTrialInvalid(cx))
			return
		}
		if !core.Untracked(cx, installed) {
			status.Set(locales.LocalTrialNeedsModel(cx))
			return
		}
		stop = false
		pending.Set(true)
		status.Set("")
		output.Set("")
		request := map[string]any{"state_root": p.st.Directory(), "text": input, "target_language": core.Untracked(cx, target)}
		var out struct {
			Translation string `json:"translation"`
		}
		rust.Do(cx, func(ctx context.Context) error {
			job, err := owner.Start(p.client, MethodLocalTranslate, request)
			if err != nil {
				return err
			}
			cx.Post(func() {
				running.Set(job)
				if stop {
					go cancelJob(job)
				}
			})
			return job.Wait(ctx, &out)
		}, func(err error) {
			pending.Set(false)
			running.Set(nil)
			switch {
			case err == nil:
				output.Set(out.Translation)
			case stop || providers.Cancelled(err) || strings.Contains(providers.Code(err), "cancel"):
				status.Set(locales.LocalTrialCancelled(cx))
			case strings.Contains(providers.Code(err), "checksum"):
				status.Set(locales.LocalChecksum(cx))
			default:
				status.Set(locales.LocalFailed(cx))
			}
		})
	}
	field := ui.Input{Value: text.Get, OnChange: text.Set, Placeholder: locales.LocalTrialPlaceholder(cx), Label: locales.LocalTrial(cx),
		MaxLength: localTrialLimit, OnSubmit: func(string) { translate() }, TestID: "local-trial-input", Style: core.Style{FlexGrow: 1}}
	button := core.Dynamic(func(cx *core.Scope) core.Node {
		if pending.Get() {
			return ui.Button{Text: locales.LocalTrialStop(cx), Variant: ui.ButtonSecondary, Size: ui.SizeSmall, TestID: "local-trial-stop",
				OnPress: func() {
					stop = true
					if job := running.GetUntracked(); job != nil {
						go cancelJob(job)
					}
				}}
		}
		return ui.Button{Text: locales.LocalTrialRun(cx), Variant: ui.ButtonPrimary, Size: ui.SizeSmall, TestID: "local-trial-run",
			Disabled: func() bool { return strings.TrimSpace(text.Get()) == "" || p.busy() }, OnPress: translate}
	})
	colors := ui.ColorsOf(cx)
	return core.View{Children: []core.Node{
		row.Row{Title: locales.LocalTrial(cx), Help: []string{locales.LocalTrialHelp(cx)}, Status: status.Get, Stacked: true, TestID: "local-trial",
			Control: core.View{Style: core.Style{Direction: core.Row, Gap: 6, AlignItems: core.AlignCenter}, Children: []core.Node{field, button}}},
		core.Show{When: func() bool { return output.Get() != "" }, Then: func(cx *core.Scope) core.Node {
			return core.View{Style: core.Style{Padding: core.Edges{Left: 12, Right: 12, Bottom: 8}}, Children: []core.Node{
				core.Text{ContentFunc: output.Get, Style: ui.TypeBody, Selectable: core.SelectableOn, TestID: "local-trial-output",
					StyleFunc: func() core.Style { return core.Style{Color: colors.Text()} }}}}
		}},
	}}
}

func cancelJob(job *rust.Job) {
	ctx, stop := context.WithTimeout(context.Background(), 5*time.Second)
	defer stop()
	_, _ = job.Cancel(ctx)
}
