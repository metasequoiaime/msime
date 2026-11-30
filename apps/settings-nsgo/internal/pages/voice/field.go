package voice

import (
	"context"
	"unicode/utf8"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"

	"msime/settings-nsgo/internal/pages/voice/locales"
	"msime/settings-nsgo/internal/rust"
	"msime/settings-nsgo/internal/widgets/row"
	applocales "msime/settings-nsgo/locales"
)

// field is a text setting whose draft is checked before it is saved, by a rule of the page (a length) and then, off the graph goroutine, by the Rust core that validates the preferences (the endpoint, credential and model path checks), so a value the preferences would refuse never reaches the file and the user sees why at the field. The draft is kept while it is checked and while it fails.
type field struct {
	Title       string
	Help        []string
	Placeholder string
	// Value is the saved value.
	Value func() string
	// MaxBytes refuses a longer draft at once, 0 for no limit.
	MaxBytes int
	// Check says what is wrong with a draft, "" when it may be saved; it runs on a goroutine of its own and may call Rust. Nil saves every draft within MaxBytes.
	Check    func(ctx context.Context, text string) (string, error)
	OnCommit func(string)
	// Masked hides the text until the user shows it, for a secret.
	Masked    bool
	Multiline bool
	Readonly  bool
	Status    func() string
	Disabled  func() bool
	// Trailing follows the input, such as a 选择… button.
	Trailing core.Node
	TestID   string
}

// Render implements core.Node.
func (f field) Render(cx *core.Scope) core.Node {
	editing := core.NewSignal(cx, false)
	draft := core.NewSignal(cx, "")
	problem := core.NewSignal(cx, "")
	checking := core.NewSignal(cx, false)
	revealed := core.NewSignal(cx, false)
	value := func() string {
		if editing.Get() {
			return draft.Get()
		}
		return f.Value()
	}
	finish := func(text string) {
		problem.Set("")
		editing.Set(false)
		if text != core.Untracked(cx, f.Value) && f.OnCommit != nil {
			f.OnCommit(text)
		}
	}
	commit := func() {
		if !editing.GetUntracked() || f.Readonly {
			return
		}
		text := draft.GetUntracked()
		if f.MaxBytes > 0 && len(text) > f.MaxBytes {
			problem.Set(locales.TooLong(cx))
			return
		}
		if !utf8.ValidString(text) {
			problem.Set(locales.Unreadable(cx))
			return
		}
		if f.Check == nil || text == core.Untracked(cx, f.Value) {
			finish(text)
			return
		}
		checking.Set(true)
		check := f.Check
		rust.Do(cx, func(ctx context.Context) error {
			issue, err := check(ctx, text)
			cx.Post(func() {
				if draft.GetUntracked() != text || !editing.GetUntracked() {
					return
				}
				checking.Set(false)
				switch {
				case err != nil:
					problem.Set(locales.CheckFailed(cx, err.Error()))
				case issue != "":
					problem.Set(issue)
				default:
					finish(text)
				}
			})
			return nil
		}, nil)
	}
	id := func(part string) string {
		if f.TestID == "" {
			return ""
		}
		return f.TestID + "-" + part
	}
	input := func(masked bool) ui.Input {
		return ui.Input{Value: value, Placeholder: f.Placeholder, Masked: masked, Multiline: f.Multiline, Readonly: f.Readonly,
			Disabled: f.Disabled, Label: f.Title, NoAutoCorrect: true, AutoCapitalize: core.AutoCapitalizeNone,
			Invalid: func() bool { return problem.Get() != "" },
			OnChange: func(text string) {
				if !editing.GetUntracked() {
					editing.Set(true)
				}
				draft.Set(text)
				if problem.GetUntracked() != "" {
					problem.Set("")
				}
			},
			OnSubmit: func(string) {
				if !f.Multiline {
					commit()
				}
			},
			OnBlur: commit,
			Style:  core.Style{FlexGrow: 1, FlexShrink: 1, MinWidth: core.Pt(0)},
			TestID: id("input")}
	}
	var control core.Node
	if f.Masked {
		// A field's masking is fixed when it mounts, so it is rebuilt when the mask toggles; the draft carries over.
		control = core.Dynamic(func(*core.Scope) core.Node {
			return input(!revealed.Get())
		})
	} else {
		control = input(false)
	}
	var trailing []core.Node
	if f.Masked {
		trailing = append(trailing, ui.IconButton{
			IconFunc: func() *core.SVG {
				if revealed.Get() {
					return lucide.EyeOff()
				}
				return lucide.Eye()
			},
			LabelFunc: func() string {
				if revealed.Get() {
					return applocales.Hide(cx)
				}
				return applocales.Show(cx)
			},
			OnPress: func() { revealed.Set(!revealed.GetUntracked()) },
			TestID:  id("reveal"),
		})
	}
	if f.Trailing != nil {
		trailing = append(trailing, f.Trailing)
	}
	if len(trailing) > 0 {
		control = core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 6},
			Children: append([]core.Node{control}, trailing...)}
	}
	status := func() string {
		if checking.Get() {
			return locales.Checking(cx)
		}
		if f.Status != nil {
			return f.Status()
		}
		return ""
	}
	return row.Row{Title: f.Title, Help: f.Help, Status: status, Problem: problem.Get, Disabled: f.Disabled, Stacked: true,
		TestID: f.TestID, Control: control}
}
