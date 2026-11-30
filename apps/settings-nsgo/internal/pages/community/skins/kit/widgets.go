package kit

import (
	"context"
	"strconv"
	"strings"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"

	"msime/settings-nsgo/internal/pages/community/skins/kit/locales"
	"msime/settings-nsgo/internal/rust"
	"msime/settings-nsgo/internal/shell"
)

// accountRoute is the page that signs in.
const accountRoute = "settings:account"

// Login opens the account page, where one signs in.
func Login(cx *core.Scope) { shell.Navigate(cx, accountRoute) }

// Number writes n with thousands separators, as zh-CN's toLocaleString does.
func Number(n int) string {
	s := strconv.Itoa(n)
	neg := strings.HasPrefix(s, "-")
	s = strings.TrimPrefix(s, "-")
	var b strings.Builder
	for i, r := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(r)
	}
	if neg {
		return "-" + b.String()
	}
	return b.String()
}

// Rating says an entry's rating: 暂无评分 without ratings, else its average to a tenth.
func Rating(cx *core.Scope, count int, average float64) string {
	if count == 0 {
		return locales.NoRating(cx)
	}
	return locales.RatingScore(cx, strconv.FormatFloat(average, 'f', 1, 64))
}

// Text is a line of muted text with an id, shown while text is not "".
func Text(cx *core.Scope, text func() string, testID string, danger bool) core.Node {
	return core.Show{When: func() bool { return text() != "" }, Then: func(cx *core.Scope) core.Node {
		colors := ui.ColorsOf(cx)
		c := colors.Muted
		if danger {
			c = colors.Danger
		}
		t := ui.Textf(text, 12.5, ui.Regular, c)
		t.TestID = testID
		if danger {
			t.Role = core.RoleAlert
		} else {
			t.LiveRegion = core.LiveRegionPolite
		}
		return t
	}}
}

// Feedback is a failure and, when it is one of not being signed in, the way to sign in.
func Feedback(cx *core.Scope, message func() string, signIn func() bool, testID string) core.Node {
	return core.View{Style: core.Style{Gap: 6}, Children: []core.Node{
		Text(cx, message, testID, true),
		core.Show{When: signIn, Then: func(cx *core.Scope) core.Node {
			return ui.Button{Text: locales.SignIn(cx), Variant: ui.ButtonSecondary, TestID: testID + "-login", OnPress: func() { Login(cx) }}
		}},
	}}
}

// SearchField is the gallery's search box; submitting reads the first page for it.
func SearchField(cx *core.Scope, label string, search *core.Signal[string], submit func(string), testID string) core.Node {
	return ui.Input{Label: label, Placeholder: label, Value: search.Get, OnChange: search.Set, TestID: testID,
		ReturnKeyType: core.ReturnKeySearch, OnSubmit: submit, Style: core.Style{FlexGrow: 1}}
}

// Scope switches between every entry and one's own.
func Scope(cx *core.Scope, label, all, mine string, value func() bool, change func(bool), testID string) core.Node {
	return ui.Tabs[bool]{Variant: ui.TabsSegmented, Label: label, TestID: testID, Value: value, OnChange: change,
		Options: []ui.Option[bool]{{Value: false, Label: all, TestID: testID + "-all"}, {Value: true, Label: mine, TestID: testID + "-mine"}}}
}

// CategoryFilter is 全部 and the eight categories over a gallery.
func CategoryFilter(cx *core.Scope, label string, value func() string, change func(string), testID string) core.Node {
	button := func(id, text string) core.Node {
		return core.Dynamic(func(cx *core.Scope) core.Node {
			variant := ui.ButtonSecondary
			if value() == id {
				variant = ui.ButtonPrimary
			}
			tid := testID + "-all"
			if id != "" {
				tid = testID + "-" + id
			}
			return ui.Button{Text: text, Variant: variant, TestID: tid, OnPress: func() { change(id) }}
		})
	}
	buttons := []core.Node{button("", locales.All(cx))}
	for _, c := range Categories {
		buttons = append(buttons, button(c, CategoryLabel(cx, c)))
	}
	return core.View{Role: core.RoleGroup, Label: label, TestID: testID, Style: core.Style{Direction: core.Row, Wrap: core.Wrap, Gap: 6}, Children: buttons}
}

// CategorySelect chooses one category, for a publication and an owner's edit.
func CategorySelect(cx *core.Scope, label string, value func() string, disabled func() bool, change func(string), testID string) core.Node {
	var opts []ui.Option[string]
	for _, c := range Categories {
		opts = append(opts, ui.Option[string]{Value: c, Label: CategoryLabel(cx, c)})
	}
	return core.View{Style: core.Style{Gap: 4}, Children: []core.Node{
		ui.Text(locales.Category(cx), 12, ui.Medium, ui.ColorsOf(cx).Muted),
		ui.Select[string]{Options: opts, Value: value, OnChange: change, Disabled: disabled, Label: label, TestID: testID},
	}}
}

// LoadMore reads the next page while there is one.
func LoadMore(cx *core.Scope, hasMore, busy func() bool, loading string, more func(), testID string) core.Node {
	return core.Dynamic(func(cx *core.Scope) core.Node {
		if busy() {
			return core.View{Style: core.Style{Direction: core.Row, Gap: 8, AlignItems: core.AlignCenter}, Children: []core.Node{
				ui.Spinner{}, ui.Text(loading, 12.5, ui.Regular, ui.ColorsOf(cx).Muted)}}
		}
		if !hasMore() {
			return core.View{}
		}
		return ui.Button{Text: locales.LoadMore(cx), Variant: ui.ButtonSecondary, TestID: testID, OnPress: more}
	})
}

// Detail is the shared head of an entry's detail: back, its title and note, the owner's badges and its description.
type Detail struct {
	Title, Note, Description string
	// Owned shows OwnedLabel (我的作品 unless set); Removed the moderators' 已下架.
	Owned                            bool
	OwnedLabel                       string
	Removed                          bool
	Downloads, RatingCount, MyRating int
	RatingAverage                    float64
}

// Head lays out d's title, note, badges, description and counts.
func (d Detail) Head(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	title := ui.Text(d.Title, 18, ui.Medium, colors.Text)
	title.Role = core.RoleHeader
	title.TestID = "detail-title"
	head := []core.Node{core.View{Style: core.Style{FlexGrow: 1, FlexShrink: 1, Gap: 2}, Children: []core.Node{title, ui.Text(d.Note, 12, ui.Regular, colors.Muted)}}}
	if d.Owned {
		label := d.OwnedLabel
		if label == "" {
			label = locales.Mine(cx)
		}
		head = append(head, ui.Badge{Text: label})
	}
	if d.Owned && d.Removed {
		head = append(head, ui.Badge{Text: locales.Removed(cx)})
	}
	nodes := []core.Node{core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 6}, Children: head}}
	if d.Description != "" {
		nodes = append(nodes, ui.Text(d.Description, 13, ui.Regular, colors.Text))
	}
	nodes = append(nodes, ui.Text(locales.Metrics(cx, Number(d.Downloads), Rating(cx, d.RatingCount, d.RatingAverage), Number(d.RatingCount)), 12, ui.Regular, colors.Muted))
	if d.MyRating > 0 {
		nodes = append(nodes, ui.Text(locales.MyRating(cx, strconv.Itoa(d.MyRating)), 12, ui.Regular, colors.Muted))
	}
	return core.View{Style: core.Style{Gap: 6}, Children: nodes}
}

// Back is the detail's way back to the list.
func Back(cx *core.Scope, disabled func() bool, back func()) core.Node {
	return ui.Button{Text: locales.Back(cx), Variant: ui.ButtonGhost, TestID: "detail-back", Disabled: disabled, OnPress: back}
}

// RatingButtons rate another's entry 1-5 stars; help says when one may.
func RatingButtons(cx *core.Scope, help string, disabled func() bool, rate func(int)) core.Node {
	var buttons []core.Node
	for stars := 1; stars <= 5; stars++ {
		n := stars
		buttons = append(buttons, ui.Button{Text: locales.Stars(cx, strconv.Itoa(n)), Label: locales.RateLabel(cx, strconv.Itoa(n)), Variant: ui.ButtonSecondary,
			TestID: "rate-" + strconv.Itoa(n), Disabled: disabled, OnPress: func() { rate(n) }})
	}
	return core.View{Role: core.RoleGroup, Label: locales.MyRatingTitle(cx), Style: core.Style{Gap: 6}, Children: []core.Node{
		ui.Text(help, 12, ui.Regular, ui.ColorsOf(cx).Muted),
		core.View{Style: core.Style{Direction: core.Row, Gap: 6}, Children: buttons},
	}}
}

// Unpublish is an owner's take-down button and the question it asks first.
func Unpublish(cx *core.Scope, label, message string, disabled func() bool, confirm *core.Signal[bool], busy func() bool, ok func()) core.Node {
	return core.View{Style: core.Style{Gap: 6}, Children: []core.Node{
		ui.Button{Text: label, Variant: ui.ButtonGhost, Color: ui.ColorsOf(cx).Danger, TestID: "unpublish", Disabled: disabled, OnPress: func() { confirm.Set(true) }},
		core.Dynamic(func(cx *core.Scope) core.Node {
			if !confirm.Get() {
				return core.View{}
			}
			return ui.AlertDialog{Open: confirm.Get, Title: label, Description: message, TestID: "unpublish-confirm",
				OnOpenChange: func(open bool, _ base.Reason) {
					if !open && !busy() {
						confirm.Set(false)
					}
				},
				Actions: []ui.AlertAction{
					{Text: locales.Cancel(cx), Variant: ui.ButtonSecondary, TestID: "unpublish-cancel", OnPress: func() { confirm.Set(false) }},
					{Text: locales.ConfirmUnpublish(cx), Variant: ui.ButtonPrimary, Color: ui.ColorsOf(cx).Danger, TestID: "unpublish-ok", OnPress: ok},
				}}
		}),
	}}
}

// ReportSection is 举报 under another's entry: a fixed reason and an optional detail, closed once the server accepted the report.
func ReportSection(cx *core.Scope, busy func() bool, report func(reason, detail string, done func(bool))) core.Node {
	open := core.NewSignal(cx, false)
	reason := core.NewSignal(cx, "")
	detail := core.NewSignal(cx, "")
	closeForm := func() { open.Set(false); reason.Set(""); detail.Set("") }
	return core.Dynamic(func(cx *core.Scope) core.Node {
		if !open.Get() {
			return ui.Button{Text: locales.Report(cx), Variant: ui.ButtonGhost, Color: ui.ColorsOf(cx).Danger, TestID: "report", Disabled: busy, OnPress: func() { open.Set(true) }}
		}
		var radios []core.Node
		for i, r := range ReportReasons {
			value := r
			radios = append(radios, ui.Radio{Text: value, TestID: "report-reason-" + strconv.Itoa(i), Disabled: busy,
				Checked: func() bool { return reason.Get() == value }, OnChange: func(on bool) {
					if on {
						reason.Set(value)
					}
				}})
		}
		return core.View{Role: core.RoleAlertDialog, Label: locales.ReportTitle(cx), TestID: "report-form", Style: core.Style{Gap: 8, Padding: core.All(12), CornerRadius: 8, BorderWidth: 1, BorderColor: ui.ColorsOf(cx).Border()},
			Children: []core.Node{
				ui.RadioGroup{Label: locales.ReportReason(cx), Children: radios},
				ui.Input{Multiline: true, Label: locales.ReportDetail(cx), Placeholder: locales.ReportDetail(cx), MaxLength: ReportDetailLimit, TestID: "report-detail",
					Value: detail.Get, OnChange: detail.Set, Disabled: busy},
				core.View{Style: core.Style{Direction: core.Row, Gap: 8}, Children: []core.Node{
					ui.Button{Text: locales.SubmitReport(cx), Variant: ui.ButtonPrimary, Color: ui.ColorsOf(cx).Danger, TestID: "report-submit",
						Disabled: func() bool { return busy() || reason.Get() == "" },
						OnPress: func() {
							report(reason.GetUntracked(), strings.TrimSpace(detail.GetUntracked()), func(ok bool) {
								if ok {
									closeForm()
								}
							})
						}},
					ui.Button{Text: locales.Cancel(cx), Variant: ui.ButtonSecondary, TestID: "report-cancel", Disabled: busy, OnPress: closeForm},
				}},
			}}
	})
}

// Block is 屏蔽作者 under another's entry: only a signed-in account blocks, so it asks to sign in first, then confirms; a block publishes nothing, so it is offered even where contributions are not.
type Block struct {
	Client *rust.Client
	Where  Where
	Kind   string
	ID     string
	Author string
	// Mobile names where blocks are undone: 我的 › 隐私 on phones, 关于 › 许可与隐私 elsewhere.
	Mobile    bool
	Busy      func() bool
	OnBlocked func(notice string)
}

// Render implements core.Node.
func (b Block) Render(cx *core.Scope) core.Node {
	confirming := core.NewSignal(cx, false)
	busy := core.NewSignal(cx, false)
	failure := core.NewSignal(cx, "")
	signIn := core.NewSignal(cx, false)
	fail := func(err error) {
		if m := BlockMessage(cx, err, true); m != "" {
			failure.Set(m)
			signIn.Set(NeedsSignIn(err))
		}
	}
	start := func() {
		failure.Set("")
		signIn.Set(false)
		busy.Set(true)
		var in bool
		rust.Do(cx, func(ctx context.Context) error {
			var err error
			in, err = SignedIn(ctx, b.Client, b.Where)
			return err
		}, func(err error) {
			busy.Set(false)
			switch {
			case err != nil:
				fail(err)
			case in:
				confirming.Set(true)
			default:
				failure.Set(locales.BlockSignIn(cx))
				signIn.Set(true)
			}
		})
	}
	block := func() {
		busy.Set(true)
		var blocked struct {
			Name string `json:"name"`
		}
		rust.Do(cx, func(ctx context.Context) error {
			return Call(ctx, b.Client, b.Where, map[string]any{"operation": "block", "kind": b.Kind, "id": b.ID}, &blocked)
		}, func(err error) {
			busy.Set(false)
			confirming.Set(false)
			if err != nil {
				fail(err)
				return
			}
			name := blocked.Name
			if name == "" {
				name = b.Author
			}
			b.OnBlocked(locales.Blocked(cx, name))
		})
	}
	place := locales.BlockPlaceDesktop(cx)
	if b.Mobile {
		place = locales.BlockPlaceMobile(cx)
	}
	return core.View{Style: core.Style{Gap: 6}, Children: []core.Node{
		Feedback(cx, failure.Get, signIn.Get, "block-error"),
		ui.Button{Text: locales.BlockAuthor(cx), Variant: ui.ButtonGhost, Color: ui.ColorsOf(cx).Danger, TestID: "block",
			Disabled: func() bool { return busy.Get() || (b.Busy != nil && b.Busy()) }, OnPress: start},
		core.Dynamic(func(cx *core.Scope) core.Node {
			if !confirming.Get() {
				return core.View{}
			}
			return ui.AlertDialog{Open: confirming.Get, Title: locales.BlockTitle(cx, b.Author), Description: locales.BlockMessageText(cx, place), TestID: "block-confirm",
				OnOpenChange: func(open bool, _ base.Reason) {
					if !open && !busy.GetUntracked() {
						confirming.Set(false)
					}
				},
				Actions: []ui.AlertAction{
					{Text: locales.Cancel(cx), Variant: ui.ButtonSecondary, TestID: "block-cancel", OnPress: func() { confirming.Set(false) }},
					{Text: locales.BlockConfirm(cx), Variant: ui.ButtonPrimary, Color: ui.ColorsOf(cx).Danger, TestID: "block-ok", OnPress: block},
				}}
		}),
	}}
}

// Publication is a publish form's metadata and its retry identity: the id stays while a retry sends the same thing, and changes with any edit, since an edit makes it another publication.
type Publication struct {
	Name, Description *core.Signal[string]
	Agreed            *core.Signal[bool]
	ID                *core.Signal[string]
}

// NewPublication starts empty metadata with a fresh id.
func NewPublication(cx *core.Scope) Publication {
	return Publication{Name: core.NewSignal(cx, ""), Description: core.NewSignal(cx, ""), Agreed: core.NewSignal(cx, false), ID: core.NewSignal(cx, UUID())}
}

// Reset gives the publication a new id.
func (p Publication) Reset() { p.ID.Set(UUID()) }

// Fields lays out the name, the description and the rights agreement.
func (p Publication) Fields(cx *core.Scope, agreement string, busy func() bool) core.Node {
	colors := ui.ColorsOf(cx)
	label := func(s string) core.Node { return ui.Text(s, 12, ui.Medium, colors.Muted) }
	return core.View{Style: core.Style{Gap: 8}, Children: []core.Node{
		label(locales.SkinName(cx)),
		ui.Input{Label: locales.PublishName(cx), TestID: "publish-name", Value: p.Name.Get, Disabled: busy,
			OnChange: func(v string) { p.Reset(); p.Name.Set(BoundName(v)) }},
		label(locales.DesignNote(cx)),
		ui.Input{Multiline: true, Label: locales.PublishDescription(cx), TestID: "publish-description", Value: p.Description.Get, Disabled: busy,
			OnChange: func(v string) { p.Reset(); p.Description.Set(v) }},
		ui.Checkbox{Text: agreement, Label: locales.AgreeLabel(cx), TestID: "publish-agree", Checked: p.Agreed.Get, OnChange: p.Agreed.Set, Disabled: busy},
	}}
}
