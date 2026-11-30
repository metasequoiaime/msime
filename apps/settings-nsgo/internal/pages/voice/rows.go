package voice

import (
	"context"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"

	"msime/settings-nsgo/internal/pages/voice/locales"
	"msime/settings-nsgo/internal/rust"
	"msime/settings-nsgo/internal/widgets/row"
	"msime/settings-nsgo/internal/widgets/selectrow"
)

// picker chooses one of known values or types another (ModelPickerRows): a select of the known values ending in 自定义…, and while 自定义… is chosen or the value is none of them, a field to type it. Typing a known value keeps the field open, so it does not vanish halfway; the intent is the picker's, which is rebuilt when its list changes. Without known values it is the field alone.
type picker struct {
	Title       string
	Help        []string
	Options     []ui.Option[string]
	CustomTitle string
	Value       func() string
	OnChange    func(string)
	MaxBytes    int
	Disabled    func() bool
	TestID      string
}

// customValue is the 自定义… choice; known values are never empty.
const customValue = ""

func (k picker) known(v string) bool {
	for _, o := range k.Options {
		if o.Value == v {
			return true
		}
	}
	return false
}

// Render implements core.Node.
func (k picker) Render(cx *core.Scope) core.Node {
	var options []ui.Option[string]
	for _, o := range k.Options {
		if o.Value != "" {
			options = append(options, o)
		}
	}
	k.Options = options
	text := func(title string) field {
		return field{Title: title, Value: k.Value, MaxBytes: k.MaxBytes, Disabled: k.Disabled, TestID: sub(k.TestID, "custom"),
			OnCommit: k.OnChange}
	}
	if len(options) == 0 {
		f := text(k.Title)
		f.Help, f.TestID = k.Help, k.TestID
		return f
	}
	requested := core.NewSignal(cx, false)
	custom := func() bool { return requested.Get() || !k.known(k.Value()) }
	all := append(append([]ui.Option[string]{}, options...), ui.Option[string]{Value: customValue, Label: locales.Custom(cx), TestID: sub(k.TestID, "option-custom")})
	sel := selectrow.Row[string]{Title: k.Title, Help: k.Help, Options: all, Disabled: k.Disabled, TestID: k.TestID,
		Value: func() string {
			if custom() {
				return customValue
			}
			return k.Value()
		},
		OnChange: func(v string) {
			requested.Set(v == customValue)
			if v != customValue && k.OnChange != nil {
				k.OnChange(v)
			}
		}}
	typed := text(k.CustomTitle)
	onCommit := typed.OnCommit
	typed.OnCommit = func(v string) {
		requested.Set(true)
		if onCommit != nil {
			onCommit(v)
		}
	}
	return core.View{Children: []core.Node{sel, core.Show{When: custom, Then: func(*core.Scope) core.Node { return typed }}}}
}

// more folds rows behind 更多选项 (MoreOptions), open from the start when Open says a value in it differs from its default, so a changed value is never hidden. Whether it is open belongs to the page (State), so a rebuild of its group, such as when the provider catalog arrives, keeps it as the user left it.
type more struct {
	Open   bool
	State  *core.Signal[bool]
	Rows   []core.Node
	TestID string
}

// Render implements core.Node.
func (m more) Render(cx *core.Scope) core.Node {
	open := m.State
	if open == nil {
		open = core.NewSignal(cx, m.Open)
	}
	return ui.Collapsible{Text: locales.MoreOptions(cx), Open: open.Get, OnOpenChange: open.Set, TestID: m.TestID,
		Content: core.View{Children: m.Rows}}
}

// folded is the open state of the page's 更多选项 named id, made the first time with open.
func (p *page) folded(id string, open func() bool) *core.Signal[bool] {
	if s, ok := p.folds[id]; ok {
		return s
	}
	s := core.NewSignal(p.cx, core.Untracked(p.cx, open))
	p.folds[id] = s
	return s
}

// linkRow opens a sub view: its title, the state on the right under the title, and a chevron button.
func linkRow(cx *core.Scope, title string, status func() string, open func(), id string) core.Node {
	return row.Row{Title: title, Status: status, TestID: id,
		Control: ui.IconButton{Icon: lucide.ChevronRight, Label: locales.OpenSubview(cx, title), OnPress: open, TestID: sub(id, "open")}}
}

// buttonRow is a row whose control is one button.
func buttonRow(title string, help []string, label string, variant ui.ButtonVariant, onPress func(), disabled func() bool, status, problem func() string, id string) core.Node {
	return row.Row{Title: title, Help: help, Status: status, Problem: problem, Disabled: disabled, TestID: id,
		Control: ui.Button{Text: label, Variant: variant, Size: ui.SizeSmall, OnPress: onPress, TestID: sub(id, "button")}}
}

// openURL opens url in the browser through the platform shell, reporting a failure to fail.
func (p *page) openURL(url string, fail func(string)) {
	shell := p.shell
	rust.Do(p.cx, func(ctx context.Context) error { return shell.OpenURL(ctx, url) }, func(err error) {
		if err != nil && fail != nil {
			fail(err.Error())
		}
	})
}

// options turns value and label pairs into select options with test ids under id.
func options(id string, pairs ...[2]string) []ui.Option[string] {
	out := make([]ui.Option[string], 0, len(pairs))
	for _, pr := range pairs {
		out = append(out, ui.Option[string]{Value: pr[0], Label: pr[1], TestID: sub(id, "option-"+pr[0])})
	}
	return out
}

func sub(id, part string) string {
	if id == "" {
		return ""
	}
	return id + "-" + part
}

// nonNil drops the nil entries of rows, which conditions leave behind.
func nonNil(rows ...core.Node) []core.Node {
	out := make([]core.Node, 0, len(rows))
	for _, r := range rows {
		if r != nil {
			out = append(out, r)
		}
	}
	return out
}

// rowWith is a row around control.
func rowWith(title string, help []string, status, problem func() string, disabled func() bool, id string, control core.Node) core.Node {
	return row.Row{Title: title, Help: help, Status: status, Problem: problem, Disabled: disabled, TestID: id, Control: control}
}

// choiceRow is selectrow's row with a problem line, for a choice whose change can fail (a service switch).
func choiceRow(title string, help []string, opts []ui.Option[string], value func() string, onChange func(string), disabled func() bool, problem func() string, id string) core.Node {
	sel := ui.Select[string]{Options: opts, Value: value, OnChange: onChange, Disabled: disabled, Label: title,
		Style: core.Style{MinWidth: core.Pt(140)}, TestID: sub(id, "select")}
	return row.Row{Title: title, Help: help, Problem: problem, Disabled: disabled, TestID: id, Control: sel}
}
