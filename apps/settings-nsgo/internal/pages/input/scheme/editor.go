package scheme

import (
	"context"
	"errors"
	"io"
	"os"
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"

	"msime/settings-nsgo/internal/pages/input/scheme/locales"
	"msime/settings-nsgo/internal/rust"
	"msime/settings-nsgo/internal/widgets/banner"
	"msime/settings-nsgo/internal/widgets/row"
)

// The methods the editors check and fill tables with.
const (
	methodValidateTable = "settings.validate_shuangpin_custom_profile"
	methodBuiltinTable  = "settings.builtin_shuangpin_table"
	methodNineLayout    = "nine_key_shuangpin_layout"
)

// validateDelay is how long the editor waits after a key before asking the host: several keys typed in a row check only the last table.
const validateDelay = 150 * time.Millisecond

// definition is one editor: the 26-key custom shuangpin or the nine-key one.
type definition struct {
	nine      bool
	title     string
	intro     string
	export    string
	templates []ui.Option[string]
	template  string
	units     map[string][]string
	notes     map[string]string
	maxLength map[string]int
	// profileKey and tableKey are the preferences members the editor saves to.
	profileKey, tableKey string
}

func letterDefinition(cx *core.Scope) definition {
	return definition{title: locales.LetterEditorTitle(cx), intro: locales.LetterEditorIntro(cx), export: "msime-shuangpin-custom.json",
		templates: shuangpinProfiles(cx), template: "xiaohe", units: letterUnits,
		notes:      map[string]string{partInitials: locales.LetterInitialsNote(cx), partFinals: locales.LetterFinalsNote(cx), partZero: locales.LetterZeroNote(cx)},
		maxLength:  map[string]int{partInitials: 1, partFinals: 1, partZero: 2},
		profileKey: "shuangpin_profile", tableKey: "shuangpin_custom_profile"}
}

func nineDefinition(cx *core.Scope) definition {
	return definition{nine: true, title: locales.NineKeyCustom(cx), intro: locales.NineEditorIntro(cx), export: "msime-nine-key-shuangpin-custom.json",
		templates: nineKeyProfiles(cx), template: "migala3", units: nineUnits,
		notes:      map[string]string{partInitials: locales.NineInitialsNote(cx), partFinals: locales.NineFinalsNote(cx), partZero: locales.NineZeroNote(cx)},
		maxLength:  map[string]int{partInitials: 1, partFinals: 1, partZero: 2},
		profileKey: "nine_key_shuangpin_profile", tableKey: "nine_key_shuangpin_custom_profile"}
}

func partTitle(cx *core.Scope, part string) string {
	switch part {
	case partInitials:
		return locales.PartInitials(cx)
	case partZero:
		return locales.PartZeroInitials(cx)
	}
	return locales.PartFinals(cx)
}

// problemMessage says a problem the host found, in a sentence.
func problemMessage(cx *core.Scope, p *problem, nine bool) string {
	part := partTitle(cx, p.Part)
	if p.Part == "" {
		part = ""
	}
	switch p.Kind {
	case "unknown_unit":
		return locales.ProblemUnknownUnit(cx, part, p.Unit)
	case "duplicate_unit":
		return locales.ProblemDuplicateUnit(cx, part, p.Unit)
	case "missing_unit":
		return locales.ProblemMissingUnit(cx, part, p.Unit)
	case "invalid_key":
		if nine {
			rule := locales.NineRuleOne(cx)
			if p.Part == partZero {
				rule = locales.NineRuleTwo(cx)
			}
			return locales.ProblemNineKey(cx, part, p.Unit, p.Key, rule)
		}
		switch p.Part {
		case partZero:
			return locales.ProblemZeroKey(cx, p.Unit, p.Key)
		case partInitials:
			return locales.ProblemInitialKey(cx, p.Unit, p.Key)
		}
		return locales.ProblemFinalKey(cx, p.Unit, p.Key)
	case "initial_key_taken":
		return locales.ProblemInitialTaken(cx, p.Unit, p.Key)
	case "ambiguous_code":
		return locales.ProblemAmbiguous(cx, p.Code, p.First, p.Second)
	}
	return locales.EditorFailed(cx)
}

func parseMessage(cx *core.Scope, err error) string {
	var pe *parseError
	if !errors.As(err, &pe) {
		return locales.EditorUnreadable(cx)
	}
	switch pe.kind {
	case "notJSON":
		return locales.ParseNotJSON(cx)
	case "notObject":
		return locales.ParseNotObject(cx)
	case "unknownPart":
		return locales.ParseUnknownPart(cx, pe.part)
	case "partNotObject":
		return locales.ParsePartNotObject(cx, pe.part)
	case "keyNotString":
		return locales.ParseKeyNotString(cx, pe.part, pe.unit)
	}
	return locales.EditorUnreadable(cx)
}

// validate asks the host what is wrong with tbl: nil when it is usable.
func (t *tab) validate(ctx context.Context, d definition, tbl table) (*problem, error) {
	if d.nine {
		var layout struct {
			Problem *problem `json:"problem"`
		}
		err := t.client.Call(ctx, methodNineLayout, map[string]any{"profile": "custom", "table": tableValue(tbl)}, &layout)
		return layout.Problem, err
	}
	var p *problem
	err := t.client.Call(ctx, methodValidateTable, map[string]any{"profile": tableValue(tbl)}, &p)
	return p, err
}

// builtin is a built-in scheme as a table, nil when it has none.
func (t *tab) builtin(ctx context.Context, d definition, name string) (table, error) {
	var raw map[string]any
	if d.nine {
		var layout struct {
			Table map[string]any `json:"table"`
		}
		err := t.client.Call(ctx, methodNineLayout, map[string]any{"profile": name, "table": map[string]any{}}, &layout)
		raw = layout.Table
		if err != nil {
			return nil, err
		}
	} else if err := t.client.Call(ctx, methodBuiltinTable, map[string]any{"name": name}, &raw); err != nil {
		return nil, err
	}
	if raw == nil {
		return nil, nil
	}
	return tableFromValue(raw), nil
}

// editor is the custom table editor: start from a built-in scheme, change keys cell by cell, import or export JSON. Whether a table is usable only the host says (host-api's check, the one the input method and MCP use); an unusable table cannot be saved, and the cell at fault is marked. The Engine stops at the first problem, so one shows at a time. Saving writes the table and switches to the custom scheme; import and export only read and write local files.
func (t *tab) editor(cx *core.Scope, d definition) core.Node {
	colors := ui.ColorsOf(cx)
	saved := func() table { return tableFromValue(t.st.Get(d.tableKey)) }
	active := core.NewMemo(cx, func() bool { return t.str(d.profileKey, "") == "custom" }).Get
	draft := core.NewSignalFunc(cx, normalizedTable(core.Untracked(cx, saved)), func(a, b table) bool { return sameTable(a, b) && len(a) == len(b) })
	// checked is false while the host has not answered for the current draft; prob is its answer.
	checked := core.NewSignal(cx, false)
	prob := anySignal[*problem](cx, nil)
	checkFailed := core.NewSignal(cx, false)
	template := core.NewSignal(cx, d.template)
	notice := core.NewSignal(cx, "")
	failure := core.NewSignal(cx, "")
	busy := core.NewSignal(cx, false)
	gen := 0
	var stop func() bool
	check := func() {
		gen++
		mine := gen
		checked.Set(false)
		checkFailed.Set(false)
		if stop != nil {
			stop()
		}
		tbl := draft.GetUntracked()
		stop = cx.AfterFunc(validateDelay, func() {
			var p *problem
			rust.Do(cx, func(ctx context.Context) (err error) {
				p, err = t.validate(ctx, d, tbl)
				return err
			}, func(err error) {
				if mine != gen {
					return
				}
				if err != nil {
					checkFailed.Set(true)
					return
				}
				prob.Set(p)
				checked.Set(true)
			})
		})
	}
	check()
	setDraft := func(tbl table) {
		draft.Set(normalizedTable(tbl))
		check()
	}
	dirty := func() bool { return !sameTable(draft.Get(), saved()) }
	valid := func() bool { return checked.Get() && prob.Get() == nil }
	canSave := func() bool { return valid() && !busy.Get() && !t.notReady() && (dirty() || !active()) }
	run := func(fn func(ctx context.Context) error, done func(error)) {
		busy.Set(true)
		failure.Set("")
		notice.Set("")
		rust.Do(cx, fn, func(err error) {
			busy.Set(false)
			done(err)
		})
	}
	fill := func() {
		name := template.GetUntracked()
		title := ""
		for _, o := range d.templates {
			if o.Value == name {
				title = o.Label
			}
		}
		load := func() {
			var tbl table
			run(func(ctx context.Context) (err error) {
				tbl, err = t.builtin(ctx, d, name)
				return err
			}, func(err error) {
				switch {
				case err != nil:
					failure.Set(locales.EditorBuiltinFailed(cx))
				case tbl == nil:
					failure.Set(locales.EditorNoTable(cx))
				default:
					setDraft(tbl)
					notice.Set(locales.EditorFilled(cx, title))
				}
			})
		}
		if emptyTable(draft.GetUntracked()) {
			load()
			return
		}
		cx.ShowAlert(core.AlertConfig{Title: locales.EditorReplaceTitle(cx), Message: locales.EditorReplaceMessage(cx),
			Actions: []core.AlertAction{{Label: locales.Cancel(cx), Role: core.AlertCancel}, {Label: locales.EditorReplace(cx)}}},
			func(i int) {
				if i == 1 {
					load()
				}
			})
	}
	importFile := func() {
		cx.PickFiles(core.PickFilesOptions{Types: []string{".json", "application/json"}}, func(files []core.File, err error) {
			if err != nil {
				failure.Set(locales.EditorNotImported(cx, locales.EditorUnreadable(cx)))
				return
			}
			if len(files) == 0 {
				return
			}
			f := files[0]
			var tbl table
			// why words the refusal; it runs in the done callback because the locale is reactive state that only the graph goroutine may read. Nil when the host check itself failed.
			var why func() string
			run(func(ctx context.Context) error {
				data, err := readImport(f)
				if err != nil {
					if errors.Is(err, errTooLarge) {
						why = func() string { return locales.EditorTooLarge(cx) }
					} else {
						why = func() string { return locales.EditorUnreadable(cx) }
					}
					return err
				}
				parsed, err := parseTable(data)
				if err != nil {
					why = func() string { return parseMessage(cx, err) }
					return err
				}
				tbl = normalizedTable(parsed)
				p, err := t.validate(ctx, d, tbl)
				if err != nil {
					why = nil
					return err
				}
				// An unusable table never replaces the draft being edited.
				if p != nil {
					why = func() string { return problemMessage(cx, p, d.nine) }
					return errors.New(p.Kind)
				}
				return nil
			}, func(err error) {
				switch {
				case err != nil && why == nil:
					failure.Set(locales.EditorImportCheckFailed(cx))
				case err != nil:
					failure.Set(locales.EditorNotImported(cx, why()))
				default:
					setDraft(tbl)
					notice.Set(locales.EditorImported(cx, f.Name))
				}
			})
		})
	}
	exportFile := func() {
		failure.Set("")
		notice.Set("")
		cx.SaveFile(core.SaveOptions{Name: d.export, MIME: "application/json", Data: exportTable(draft.GetUntracked())},
			func(ok bool, path string, err error) {
				switch {
				case err != nil:
					failure.Set(locales.EditorExportFailed(cx))
				case !ok:
					notice.Set(locales.EditorExportCancelled(cx))
				case path != "":
					notice.Set(locales.EditorExported(cx, path))
				default:
					notice.Set(locales.EditorExportedHere(cx))
				}
			})
	}
	save := func() {
		if !canSave() {
			return
		}
		wasActive := active()
		t.st.SetMany(map[string]any{d.profileKey: "custom", d.tableKey: tableValue(draft.GetUntracked())})
		if wasActive {
			notice.Set(locales.EditorSaved(cx))
		} else {
			notice.Set(locales.EditorSavedAndUsed(cx, d.title))
		}
	}
	leave := func() {
		if !dirty() {
			t.view.Set(viewGroups)
			return
		}
		cx.ShowAlert(core.AlertConfig{Title: locales.EditorDiscardTitle(cx), Message: locales.EditorDiscardMessage(cx),
			Actions: []core.AlertAction{{Label: locales.Cancel(cx), Role: core.AlertCancel}, {Label: locales.EditorDiscard(cx), Role: core.AlertDestructive}}},
			func(i int) {
				if i == 1 {
					t.view.Set(viewGroups)
				}
			})
	}

	header := core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 8}, Children: []core.Node{
		ui.Button{Text: locales.EditorBack(cx), Icon: lucide.ChevronLeft, Variant: ui.ButtonGhost, Label: locales.EditorBackLabel(cx),
			TestID: "editor-back", OnPress: leave},
		core.Text{Content: d.title, Style: ui.TypeTitle, Role: core.RoleHeader, StyleFunc: func() core.Style { return core.Style{Color: colors.Text()} }},
		row.Help{Title: d.title, Paragraphs: []string{d.intro}, TestID: "editor-help"},
	}}
	start := row.Group{Title: locales.EditorStartGroup(cx), TestID: "editor-start", Rows: []core.Node{
		row.Row{Title: locales.EditorTemplate(cx), Help: []string{locales.EditorTemplateHelp(cx)}, TestID: "editor-template",
			Control: core.View{Style: core.Style{Direction: core.Row, Gap: 6, AlignItems: core.AlignCenter}, Children: []core.Node{
				ui.Select[string]{Options: d.templates, Value: template.Get, OnChange: template.Set, Disabled: busy.Get, Label: locales.EditorTemplateSelect(cx),
					TestID: "editor-template-select", Style: core.Style{MinWidth: core.Pt(140)}},
				ui.Button{Text: locales.EditorFill(cx), Variant: ui.ButtonSecondary, Disabled: busy.Get, TestID: "editor-fill", OnPress: fill},
			}}},
		row.Row{Title: locales.EditorFiles(cx), Help: []string{locales.EditorFilesHelp(cx)}, TestID: "editor-files",
			Control: core.View{Style: core.Style{Direction: core.Row, Gap: 6}, Children: []core.Node{
				ui.Button{Text: locales.EditorImport(cx), Variant: ui.ButtonSecondary, Disabled: busy.Get, TestID: "editor-import", OnPress: importFile},
				ui.Button{Text: locales.EditorExport(cx), Variant: ui.ButtonSecondary, TestID: "editor-export", OnPress: exportFile,
					Disabled: func() bool { return busy.Get() || !valid() }},
			}}},
	}}
	nodes := []core.Node{header, start}
	keyboard := core.KeyboardDefault
	if d.nine {
		keyboard = core.KeyboardNumber
	}
	for _, part := range tableParts {
		part := part
		title := partTitle(cx, part)
		var cells []core.Node
		for _, unit := range d.units[part] {
			unit := unit
			id := part + "/" + unit
			invalid := func() bool { return prob.Get().cell() == id }
			cells = append(cells, core.View{TestID: "cell-" + part + "-" + unit,
				Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, JustifyContent: core.JustifySpaceBetween, Gap: 8, Width: core.Pt(104)},
				Children: []core.Node{
					core.Text{Content: unit, Style: ui.TypeBody, StyleFunc: func() core.Style { return core.Style{Color: colors.Text()} }},
					core.View{StyleFunc: func() core.Style {
						s := core.Style{CornerRadius: ui.RadiusControl + 2, BorderWidth: 2, BorderColor: core.Color(0)}
						if invalid() {
							s.BorderColor = colors.Danger()
						}
						return s
					}, Children: []core.Node{ui.Input{
						Value:          func() string { return draft.Get()[part][unit] },
						MaxLength:      d.maxLength[part],
						KeyboardType:   keyboard,
						NoAutoCorrect:  true,
						AutoCapitalize: core.AutoCapitalizeNone,
						Label:          locales.EditorCell(cx, title, unit),
						Invalid:        invalid,
						TestID:         "key-" + part + "-" + unit,
						Style:          core.Style{Width: core.Pt(48), TextAlign: core.TextAlignCenter},
						OnChange: func(s string) {
							notice.Set("")
							next := normalizedTable(draft.GetUntracked())
							v := strings.ToLower(strings.TrimSpace(s))
							if v == "" {
								delete(next[part], unit)
							} else {
								next[part][unit] = v
							}
							setDraft(next)
						},
					}}},
				}})
		}
		nodes = append(nodes, row.Group{Title: title, Help: []string{d.notes[part]}, TestID: "part-" + part, Rows: []core.Node{
			core.View{Style: core.Style{Direction: core.Row, Wrap: core.Wrap, Gap: 8, Padding: core.Symmetric(10, 12)}, Children: cells},
		}})
	}
	saveStatus := func() string {
		switch {
		case !checked.Get():
			return locales.EditorChecking(cx)
		case prob.Get() != nil:
			return locales.EditorFixFirst(cx)
		case dirty() || !active():
			return locales.EditorUsable(cx)
		}
		return locales.EditorUnchanged(cx)
	}
	saveTitle := func() string {
		if active() {
			return locales.EditorSaveKeys(cx)
		}
		return locales.EditorSaveAndUse(cx, d.title)
	}
	nodes = append(nodes, row.Group{Title: locales.EditorSaveGroup(cx), TestID: "editor-save-group", Rows: []core.Node{
		core.Dynamic(func(cx *core.Scope) core.Node {
			text := locales.EditorSaveUse(cx)
			if active() {
				text = locales.EditorSave(cx)
			}
			return row.Row{Title: saveTitle(), Status: saveStatus, TestID: "editor-save",
				Control: ui.Button{Text: text, Variant: ui.ButtonPrimary, TestID: "editor-save-button", OnPress: save,
					Disabled: func() bool { return !canSave() }}}
		}),
	}})
	message := func(id string, kind banner.Kind, text func() string) core.Node {
		return core.Show{When: func() bool { return text() != "" }, Then: func(*core.Scope) core.Node {
			return banner.Banner{Kind: kind, Text: text, TestID: id}
		}}
	}
	nodes = append(nodes,
		message("editor-problem", banner.Error, func() string {
			if p := prob.Get(); p != nil && checked.Get() {
				return problemMessage(cx, p, d.nine)
			}
			return ""
		}),
		message("editor-check-failed", banner.Error, func() string {
			if checkFailed.Get() {
				return locales.EditorCheckFailed(cx)
			}
			return ""
		}),
		message("editor-failure", banner.Error, failure.Get),
		message("editor-notice", banner.Info, notice.Get),
	)
	return core.View{TestID: "shuangpin-editor", Style: core.Style{Gap: 20}, Children: nodes}
}

var errTooLarge = errors.New("scheme: import too large")

// readImport reads a picked file up to maxTableImportBytes, deleting the copy a phone's picker made once read.
func readImport(f core.File) ([]byte, error) {
	if f.Temporary && f.Path != "" {
		defer os.Remove(f.Path)
	}
	if f.Size > maxTableImportBytes {
		return nil, errTooLarge
	}
	r, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer r.Close()
	data, err := io.ReadAll(io.LimitReader(r, maxTableImportBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxTableImportBytes {
		return nil, errTooLarge
	}
	return data, nil
}
