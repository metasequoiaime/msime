// Package fontpicker is a settings row for a font family: a field the user types a family into, committed when they leave it, with the system's installed families (list_font_families) offered under it as they type, a refresh button and the font list's state kept visible.
//
// The font list is read when a field is first used, not when the page opens, since enumerating the system's fonts takes a while; a host without a font list (list_font_families answering unsupported, as phones do) says so and leaves the field to free typing.
package fontpicker

import (
	"context"
	"errors"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"

	"msime/settings-nsgo/internal/rust"
	"msime/settings-nsgo/internal/widgets/fontpicker/locales"
	"msime/settings-nsgo/internal/widgets/row"
)

// Method is the Rust method that lists the installed font families.
const Method = "list_font_families"

// MaxFamilies is the longest list accepted, as list_font_families bounds it.
const MaxFamilies = 16384

// MaxShown is how many matching families the field offers at once.
const MaxShown = 100

// Status is where the font list stands.
type Status uint8

const (
	// Idle: no field asked for the list yet.
	Idle Status = iota
	// Loading: the list is being read.
	Loading
	// Ready: the list was read; it may be empty.
	Ready
	// Failed: reading the list failed; a refresh tries again.
	Failed
	// Unsupported: this host has no font list.
	Unsupported
)

// ValidFamily reports whether s can be stored as a font family (validFontFamily): non-empty, at most 128 UTF-8 bytes, no control characters.
func ValidFamily(s string) bool {
	if s == "" || len(s) > 128 || !utf8.ValidString(s) {
		return false
	}
	for _, r := range s {
		if r <= 0x1f || (r >= 0x7f && r <= 0x9f) {
			return false
		}
	}
	return true
}

// normalize checks the list the host gave and sorts it without repeats (normalizeFontCatalog).
func normalize(fonts []string) ([]string, error) {
	if len(fonts) > MaxFamilies {
		return nil, errors.New("fontpicker: too many font families")
	}
	seen := make(map[string]bool, len(fonts))
	out := make([]string, 0, len(fonts))
	for _, f := range fonts {
		if !ValidFamily(f) {
			return nil, errors.New("fontpicker: invalid font family")
		}
		if !seen[f] {
			seen[f] = true
			out = append(out, f)
		}
	}
	sort.Strings(out)
	return out, nil
}

// Catalog is the system's font list, shared by the font rows of a page so it is read once.
type Catalog struct {
	requested *core.Signal[bool]
	revision  *core.Signal[int]
	res       *core.Resource[[]string]
	supported bool
}

type load struct {
	requested bool
	revision  int
}

// NewCatalog makes the font list of c, read on the first Request.
func NewCatalog(cx *core.Scope, c *rust.Client) *Catalog {
	cat := &Catalog{
		requested: core.NewSignal(cx, false),
		revision:  core.NewSignal(cx, 0),
		supported: c != nil && c.Has(Method),
	}
	cat.res = core.NewResource(cx, func() (load, bool) {
		l := load{cat.requested.Get(), cat.revision.Get()}
		return l, l.requested && cat.supported
	}, func(ctx context.Context, _ load, _ core.ResourceInfo) ([]string, error) {
		var fonts []string
		if err := c.Call(ctx, Method, nil, &fonts); err != nil {
			return nil, err
		}
		return normalize(fonts)
	})
	return cat
}

// Request reads the list unless it was read already.
func (c *Catalog) Request() {
	if !c.requested.GetUntracked() {
		c.requested.Set(true)
	}
}

// Refresh reads the list again, as after the user installed a font.
func (c *Catalog) Refresh() {
	c.requested.Set(true)
	c.revision.Set(c.revision.GetUntracked() + 1)
}

// Status is where the list stands, tracked.
func (c *Catalog) Status() Status {
	if !c.supported {
		return Unsupported
	}
	if !c.requested.Get() {
		return Idle
	}
	if c.res.Loading() {
		return Loading
	}
	if err := c.res.Err(); err != nil {
		var e *rust.Error
		if errors.As(err, &e) && e.Code == "unsupported" {
			return Unsupported
		}
		return Failed
	}
	if _, ok := c.res.Get(); !ok {
		return Loading
	}
	return Ready
}

// Fonts is the list read last, tracked; nil before it is read.
func (c *Catalog) Fonts() []string {
	if c.Status() != Ready {
		return nil
	}
	fonts, _ := c.res.Get()
	return fonts
}

// StatusText says the list's state for the row it shows under, "" when there is nothing to say.
func (c *Catalog) StatusText(cx *core.Scope) string {
	switch c.Status() {
	case Unsupported:
		return locales.Unsupported(cx)
	case Loading:
		return locales.Loading(cx)
	case Failed:
		return locales.Failed(cx)
	case Ready:
		if len(c.Fonts()) == 0 {
			return locales.Empty(cx)
		}
	}
	return ""
}

// Row edits one font family.
type Row struct {
	Title string
	Help  []string
	// Value is the stored family.
	Value func() string
	// OnCommit receives a valid family the user settled on.
	OnCommit func(string)
	Catalog  *Catalog
	// ShowStatus puts the font list's state under the title and a refresh button beside the field: the first font row of a group does, so the list's state shows once.
	ShowStatus bool
	Disabled   func() bool
	TestID     string
}

func sub(id, part string) string {
	if id == "" {
		return ""
	}
	return id + "-" + part
}

// Render implements core.Node.
func (r Row) Render(cx *core.Scope) core.Node {
	editing := core.NewSignal(cx, false)
	draft := core.NewSignal(cx, "")
	searching := core.NewSignal(cx, false)
	open := core.NewSignal(cx, false)
	problem := core.NewSignal(cx, "")
	value := func() string {
		if editing.Get() {
			return draft.Get()
		}
		return r.Value()
	}
	commit := func(text string) {
		if !ValidFamily(text) {
			problem.Set(locales.Invalid(cx))
			return
		}
		problem.Set("")
		editing.Set(false)
		if text != core.Untracked(cx, r.Value) && r.OnCommit != nil {
			r.OnCommit(text)
		}
	}
	show := func() {
		if r.Catalog != nil && r.Catalog.Status() != Unsupported {
			open.Set(true)
			r.Catalog.Request()
		}
	}
	choose := func(font string) {
		draft.Set(font)
		editing.Set(true)
		searching.Set(false)
		open.Set(false)
		commit(font)
	}
	input := ui.Input{Value: value, Label: r.Title, Disabled: r.Disabled, NoAutoCorrect: true, AutoCapitalize: core.AutoCapitalizeNone,
		TestID: sub(r.TestID, "input"), Style: core.Style{FlexGrow: 1, MinWidth: core.Pt(160)},
		OnFocus: show,
		OnChange: func(text string) {
			if !editing.GetUntracked() {
				editing.Set(true)
			}
			draft.Set(text)
			searching.Set(true)
			if ValidFamily(text) {
				problem.Set("")
			}
			show()
		},
		OnSubmit: func(text string) {
			if editing.GetUntracked() {
				commit(draft.GetUntracked())
			}
			open.Set(false)
		},
		OnBlur: func() {
			if editing.GetUntracked() {
				commit(draft.GetUntracked())
			}
		},
		OnKeyPress: func(key string) {
			if key == "Escape" {
				open.Set(false)
			}
		},
	}
	field := []core.Node{input}
	if r.Catalog != nil {
		field = append(field, ui.IconButton{Icon: lucide.ChevronDown, Label: locales.Browse(cx, r.Title), TestID: sub(r.TestID, "browse"),
			Disabled: func() bool { return r.Catalog.Status() == Unsupported },
			OnPress: func() {
				if open.GetUntracked() {
					open.Set(false)
					return
				}
				searching.Set(false)
				show()
			}})
		if r.ShowStatus {
			field = append(field, ui.Button{Text: locales.Refresh(cx), Label: locales.RefreshLabel(cx), Variant: ui.ButtonGhost, TestID: sub(r.TestID, "refresh"),
				Disabled: func() bool { s := r.Catalog.Status(); return s == Loading || s == Unsupported },
				OnPress:  r.Catalog.Refresh})
		}
	}
	controls := []core.Node{core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 6}, Children: field}}
	if r.Catalog != nil {
		controls = append(controls, core.Show{When: open.Get, Then: func(cx *core.Scope) core.Node {
			return r.menu(cx, value, searching.Get, choose)
		}})
	}
	var status func() string
	if r.ShowStatus && r.Catalog != nil {
		status = func() string { return r.Catalog.StatusText(cx) }
	}
	return row.Row{Title: r.Title, Help: r.Help, Status: status, Problem: problem.Get, Disabled: r.Disabled, Stacked: true, TestID: r.TestID,
		Control: core.View{Style: core.Style{Gap: 4}, Children: controls}}
}

// menu lists the installed families that match the field, the first MaxShown of them.
func (r Row) menu(cx *core.Scope, value func() string, searching func() bool, choose func(string)) core.Node {
	colors := ui.ColorsOf(cx)
	return core.Dynamic(func(cx *core.Scope) core.Node {
		fonts := r.Catalog.Fonts()
		query := strings.ToLower(value())
		var matches []string
		for _, f := range fonts {
			if !searching() || strings.Contains(strings.ToLower(f), query) {
				matches = append(matches, f)
			}
		}
		var items []core.Node
		for i, f := range matches {
			if i == MaxShown {
				break
			}
			font := f
			items = append(items, core.View{Role: core.RoleOption, Label: font, TestID: sub(r.TestID, "font-"+font),
				Selected: func() bool { return font == value() },
				OnPress:  func(core.PressEvent) { choose(font) },
				Style:    core.Style{Padding: core.Symmetric(5, 8), CornerRadius: 4},
				Children: []core.Node{ui.Text(font, 12.5, ui.Regular, colors.Text)}})
		}
		var notes []core.Node
		if r.Catalog.Status() == Ready && len(matches) == 0 {
			notes = append(notes, ui.Text(locales.NoMatch(cx), 11.5, ui.Regular, colors.Muted))
		}
		if len(matches) > MaxShown {
			notes = append(notes, ui.Text(locales.Truncated(cx, strconv.Itoa(MaxShown)), 11.5, ui.Regular, colors.Muted))
		}
		list := core.Node(core.View{})
		if len(items) > 0 {
			list = ui.ScrollView{Style: core.Style{MaxHeight: core.Pt(220)}, Children: []core.Node{
				core.View{Role: core.RoleListbox, Label: locales.Available(cx, r.Title), TestID: sub(r.TestID, "menu"), Children: items}}}
		}
		return core.View{Style: core.Style{Gap: 4}, Children: append([]core.Node{list}, notes...)}
	})
}
