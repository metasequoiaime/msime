// Package ai is the AI 皮肤 tab of the 主题 page: one draw makes three original touch keyboard skins with illustrated backgrounds through the account's ai_skin_generate job, each to wear, keep in 我的皮肤 or publish, and a draw in progress can be cancelled (keyboard/ai-skin-generation.tsx and use-ai-skin-generation.ts).
package ai

import (
	"context"
	"encoding/json"
	"math/rand/v2"
	"strconv"
	"strings"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"

	"msime/settings-nsgo/internal/caps"
	"msime/settings-nsgo/internal/hostenv"
	"msime/settings-nsgo/internal/pages/community/skins/kit"
	"msime/settings-nsgo/internal/pages/skin"
	"msime/settings-nsgo/internal/pages/skin/ai/locales"
	"msime/settings-nsgo/internal/pages/skin/editor/keyboard"
	"msime/settings-nsgo/internal/prefs"
	"msime/settings-nsgo/internal/rust"
	"msime/settings-nsgo/internal/shell"
	"msime/settings-nsgo/internal/widgets/row"
)

// ID is the tab's id on the 主题 page.
const ID = "ai"

// Order places it after the keyboard designer it feeds.
const Order = 37

// keyboardTab is the designer (skin/editor) a proposal can be edited further in.
const keyboardTab = "keyboard"

func init() { skin.RegisterTab(ID, Order, locales.Tab, New, Offered) }

// Offered reports whether the host offers AI skins: the phones, unless the host leaves out AI generation (HarmonyOS), with the generation job and the library in their core.
func Offered(cx *core.Scope) bool {
	c := caps.Use(cx)
	client := rust.Use(cx)
	return c.Mobile && c.Bool("ai_generation", true) && client != nil && client.Has("ai_skin_generate") && client.Has("custom_skin_library")
}

// Artwork is a proposal's illustration as the service returned it.
type Artwork struct {
	B64JSON  string `json:"b64_json"`
	MimeType string `json:"mime_type"`
	Width    int    `json:"width"`
	Height   int    `json:"height"`
}

// Proposal is one of a draw's three skins (AiSkinProposal).
type Proposal struct {
	Name          string          `json:"name"`
	Description   string          `json:"description"`
	Design        keyboard.Design `json:"design"`
	ArtworkPrompt string          `json:"artworkPrompt"`
	Artwork       Artwork         `json:"artwork"`
}

// scenes are the inspirations a draw picks three of (createAiSkinPrompt).
var scenes = []string{"月光森林里的狐狸茶屋", "云朵之间的鲸鱼邮局", "雨夜街角的猫咪书店", "星际列车上的花园", "蘑菇村的秋日集市", "珊瑚海里的水母舞会",
	"雪山小屋与极光", "竹林里的熊猫茶会", "沙漠星空下的旅店", "复古街机里的糖果世界", "樱花河畔的兔子野餐", "漂浮岛屿上的灯塔"}

// Prompt is one draw's prompt: three distinct scenes at random, each the inspiration of one skin.
func Prompt(shuffle func(n int, swap func(i, j int))) string {
	picked := append([]string(nil), scenes...)
	shuffle(len(picked), func(i, j int) { picked[i], picked[j] = picked[j], picked[i] })
	return "这是一次随机皮肤抽卡。分别围绕以下三个灵感创作三套主题，每套对应一个场景：" + strings.Join(picked[:3], "；") +
		"。自由设计原创角色、插画风格和配色，三套键帽造型与材质都要不同，文字清晰。不要使用已有品牌或角色。"
}

// prepare turns a proposal's artwork into its design's photo, bounded as a picked photo is, under a light shade and slightly see-through keys.
func prepare(p Proposal) (Proposal, error) {
	photo, err := keyboard.BoundArtwork(p.Artwork.B64JSON)
	if err != nil {
		return p, &rust.Error{Code: "ai_skin_invalid"}
	}
	p.Design.Photo = photo
	p.Design.PhotoShade = keyboard.Float(0.08)
	p.Design.PhotoPosition = keyboard.Float(0.5)
	p.Design.KeyOpacity = keyboard.Float(0.92)
	p.Design.Pattern = 0
	p.Design = keyboard.Normalize(p.Design)
	return p, nil
}

// Message words a draw's failure (aiSkinMessage).
func Message(cx *core.Scope, err error) string {
	switch kit.Code(err) {
	case "ai_skin_invalid":
		return locales.Invalid(cx)
	case "ai_skin_cancelled":
		return locales.Cancelled(cx)
	case "ai_skin_busy":
		return locales.Busy(cx)
	case "account_unauthorized":
		return locales.Unauthorized(cx)
	case "account_rate_limited":
		return locales.RateLimited(cx)
	}
	return locales.Unavailable(cx)
}

// draw is a generation in flight.
type draw struct {
	requestID string
	job       *rust.Job
	// cancelled is set when the user cancelled before the job started.
	cancelled bool
	progress  func() json.RawMessage
}

// tab is one showing of the tab.
type tab struct {
	cx        *core.Scope
	st        *prefs.Store
	client    *rust.Client
	owner     *rust.Owner
	where     kit.Where
	stateRoot string
	publishes bool

	proposals *core.Signal[[]Proposal]
	saved     *core.Signal[map[int]keyboard.Saved]
	current   *core.Signal[*draw]
	message   *core.Signal[string]
	saveBusy  *core.Signal[bool]

	publishing    *core.Signal[*keyboard.Saved]
	publication   kit.Publication
	category      *core.Signal[string]
	publishBusy   *core.Signal[bool]
	publishFailed *core.Signal[string]
}

func never[T any](T, T) bool { return false }

// New builds the tab.
func New(cx *core.Scope) core.Node {
	st := prefs.Use(cx)
	client := rust.Use(cx)
	if st == nil || client == nil {
		return core.View{}
	}
	c := caps.Use(cx)
	paths := hostenv.UsePaths(cx)
	// Leaving the tab ends the draw, as closing the React dialog cancels it: the owner cancels the job, also one whose job.start was still in flight.
	t := &tab{cx: cx, st: st, client: client, owner: rust.NewOwner(cx), where: kit.WhereOf(paths), stateRoot: keyboard.StateRoot(paths),
		publishes: c.Bool("community_contribution", true) && client.Has("community"),
		proposals: core.NewSignalFunc[[]Proposal](cx, nil, never), saved: core.NewSignalFunc(cx, map[int]keyboard.Saved{}, never),
		current: core.NewSignal[*draw](cx, nil), message: core.NewSignal(cx, ""), saveBusy: core.NewSignal(cx, false),
		publishing: core.NewSignal[*keyboard.Saved](cx, nil), publication: kit.NewPublication(cx), category: core.NewSignal(cx, "other"),
		publishBusy: core.NewSignal(cx, false), publishFailed: core.NewSignal(cx, "")}
	colors := ui.ColorsOf(cx)
	busy := func() bool { return t.current.Get() != nil }
	drawText := func() string {
		if len(t.proposals.Get()) > 0 {
			return locales.DrawAgain(cx)
		}
		return locales.Draw(cx)
	}
	title := ui.Text(locales.Title(cx), 15, ui.Medium, colors.Text)
	title.Role = core.RoleHeader
	children := []core.Node{
		core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 4}, Children: []core.Node{
			title, row.Help{Title: locales.Title(cx), Paragraphs: []string{locales.Lead(cx), locales.Note(cx)}, TestID: "ai-help"}}},
		core.Show{When: func() bool { return len(t.proposals.Get()) == 0 }, Then: mystery},
		core.Dynamic(func(cx *core.Scope) core.Node {
			return ui.Button{Text: drawText(), Label: locales.DrawLabel(cx), Variant: ui.ButtonPrimary, TestID: "ai-draw", Disabled: busy, OnPress: t.generate}
		}),
		core.Show{When: busy, Then: t.progressRow},
		kit.Text(cx, t.message.Get, "ai-message", false),
		core.Dynamic(t.cards),
		core.Dynamic(t.publishDialog),
	}
	return core.View{TestID: "ai-skins", Label: locales.Title(cx), Style: core.Style{Gap: 14}, Children: children}
}

// mystery are the three face-down cards before the first draw; they are decoration only.
func mystery(cx *core.Scope) core.Node {
	var cards []core.Node
	for _, mark := range []string{"♧", "☾", "✦"} {
		cards = append(cards, core.View{Style: core.Style{Width: core.Pt(96), Height: core.Pt(128), CornerRadius: 12, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter, Gap: 6,
			Gradients: []core.Gradient{core.LinearGradient(160, core.RGB(0x245A43), core.RGB(0x123227))}},
			Children: []core.Node{ui.Text("MSIME", 11, ui.Medium, func() core.Color { return core.RGBA(0xFFFFFF, 0.7) }),
				ui.Text(mark, 26, ui.Regular, func() core.Color { return core.RGB(0xFFFFFF) }),
				ui.Text(locales.FaceDown(cx), 11, ui.Regular, func() core.Color { return core.RGBA(0xFFFFFF, 0.7) })}})
	}
	return core.View{Style: core.Style{Direction: core.Row, Gap: 10}, Children: cards}
}

func (t *tab) progressRow(cx *core.Scope) core.Node {
	completed := func() string {
		d := t.current.Get()
		if d == nil || d.progress == nil {
			return "0"
		}
		var p struct {
			Completed int `json:"completed"`
		}
		_ = json.Unmarshal(d.progress(), &p)
		return strconv.Itoa(p.Completed)
	}
	text := ui.Textf(func() string { return locales.Progress(cx, completed()) }, 12.5, ui.Regular, ui.ColorsOf(cx).Muted)
	text.TestID = "ai-progress"
	text.LiveRegion = core.LiveRegionPolite
	return core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 8}, Children: []core.Node{
		ui.Spinner{}, text, ui.Button{Text: locales.Cancel(cx), Variant: ui.ButtonSecondary, TestID: "ai-cancel", OnPress: t.cancel},
	}}
}

// generate starts a draw: a fresh request id, so a cancelled one is never reused, and the account's session.
func (t *tab) generate() {
	if t.current.GetUntracked() != nil {
		return
	}
	d := &draw{requestID: "ai-skin-" + kit.UUID()}
	t.current.Set(d)
	t.message.Set("")
	params := map[string]any{"request_id": d.requestID, "prompt": Prompt(rand.Shuffle)}
	if t.where.Account != "" {
		params["directory"] = t.where.Account
	}
	var job *rust.Job
	rust.Do(t.cx, func(context.Context) error {
		var err error
		job, err = t.owner.Start(t.client, "ai_skin_generate", params)
		return err
	}, func(err error) {
		if t.current.GetUntracked() != d {
			// Cancelled while the job was starting: cancel it too, so the service drops the work.
			if job != nil {
				go job.Cancel(context.Background())
			}
			return
		}
		if err != nil {
			t.current.Set(nil)
			t.fail(err)
			return
		}
		next := *d
		next.job = job
		next.progress = job.Progress(t.cx)
		t.current.Set(&next)
		t.wait(&next)
	})
}

func (t *tab) fail(err error) {
	if kit.Code(err) == "ai_skin_cancelled" {
		return
	}
	t.message.Set(Message(t.cx, err))
}

func (t *tab) wait(d *draw) {
	var result []Proposal
	rust.Do(t.cx, func(ctx context.Context) error {
		if err := d.job.Wait(ctx, &result); err != nil {
			return err
		}
		for i, p := range result {
			prepared, err := prepare(p)
			if err != nil {
				return err
			}
			result[i] = prepared
		}
		return nil
	}, func(err error) {
		if t.current.GetUntracked() != d {
			return
		}
		t.current.Set(nil)
		if err != nil {
			t.fail(err)
			return
		}
		t.proposals.Set(result)
		t.saved.Set(map[int]keyboard.Saved{})
	})
}

// cancel ends the draw at once: the page unlocks before Rust confirms, so a late result, failure or completion cannot touch the next draw.
func (t *tab) cancel() {
	d := t.current.GetUntracked()
	if d == nil {
		return
	}
	t.current.Set(nil)
	t.message.Set(locales.CancelledNow(t.cx))
	if d.job != nil {
		job := d.job
		go func() { _, _ = job.Cancel(context.Background()) }()
	}
}

// cards are the drawn proposals, each with its preview and actions.
func (t *tab) cards(cx *core.Scope) core.Node {
	proposals := t.proposals.Get()
	if len(proposals) == 0 {
		return core.View{}
	}
	colors := ui.ColorsOf(cx)
	useText, useAndEdit := locales.Use(cx), shell.TabSwitch(cx, keyboardTab)
	if useAndEdit != nil {
		useText = locales.UseAndEdit(cx)
	}
	var cards []core.Node
	for i, p := range proposals {
		index, proposal := i, p
		saved := func() bool { _, ok := t.saved.Get()[index]; return ok }
		saveText := func() string {
			if saved() {
				return locales.Saved(cx)
			}
			return locales.Save(cx)
		}
		actions := []core.Node{
			ui.Button{Text: useText, Variant: ui.ButtonPrimary, TestID: "ai-use-" + strconv.Itoa(index), OnPress: func() {
				keyboard.Use(t.st, proposal.Design)
				t.recordSkin()
				if useAndEdit != nil {
					useAndEdit()
				}
			}},
			core.Dynamic(func(cx *core.Scope) core.Node {
				return ui.Button{Text: saveText(), Variant: ui.ButtonSecondary, TestID: "ai-save-" + strconv.Itoa(index),
					Disabled: func() bool { return saved() || t.saveBusy.Get() }, OnPress: func() { t.save(index, nil) }}
			}),
		}
		if t.publishes {
			actions = append(actions, ui.Button{Text: locales.Publish(cx), Variant: ui.ButtonSecondary, TestID: "ai-publish-" + strconv.Itoa(index),
				Disabled: t.publishBusy.Get, OnPress: func() { t.beginPublish(index) }})
		}
		title := ui.Text(proposal.Name, 15, ui.Medium, colors.Text)
		title.Role = core.RoleHeader
		cards = append(cards, core.View{TestID: "ai-proposal-" + strconv.Itoa(index), Label: proposal.Name,
			Style: core.Style{Gap: 8, Padding: core.All(12), CornerRadius: 12, BorderWidth: 1, BorderColor: colors.Border()},
			Children: []core.Node{title, ui.Text(proposal.Description, 12.5, ui.Regular, colors.Muted),
				keyboard.Preview{Design: func() keyboard.Design { return proposal.Design }, Label: locales.PreviewOf(cx, proposal.Name), TestID: "ai-preview-" + strconv.Itoa(index)},
				core.View{Style: core.Style{Direction: core.Row, Wrap: core.Wrap, Gap: 6}, Children: actions}}})
	}
	return core.View{Style: core.Style{Gap: 12}, Children: cards}
}

// recordSkin counts the custom design for the 换装达人 badge, as the Android keyboard skin panel records a design; a failure only loses the count.
func (t *tab) recordSkin() {
	dir := t.stateRoot
	rust.Do(t.cx, func(ctx context.Context) error {
		return t.client.Call(ctx, "typing_statistics", map[string]any{"directory": dir, "action": map[string]any{"operation": "record_skin", "id": "custom"}}, nil)
	}, nil)
}

// save keeps proposal index in 我的皮肤 under a name no saved design has, once; then runs with the saved design.
func (t *tab) save(index int, then func(keyboard.Saved)) {
	if s, ok := t.saved.GetUntracked()[index]; ok {
		if then != nil {
			then(s)
		}
		return
	}
	if t.saveBusy.GetUntracked() {
		return
	}
	proposals := t.proposals.GetUntracked()
	if index >= len(proposals) {
		return
	}
	proposal := proposals[index]
	t.saveBusy.Set(true)
	var item keyboard.Saved
	root := t.stateRoot
	rust.Do(t.cx, func(ctx context.Context) error {
		current, err := keyboard.LoadLibrary(ctx, t.client, root)
		if err != nil {
			return err
		}
		if len(current) >= keyboard.LibraryLimit {
			return &rust.Error{Code: "community_skin_library_full"}
		}
		name := keyboard.UniqueName(proposal.Name, current)
		d := proposal.Design
		next, err := keyboard.Mutate(ctx, t.client, root, keyboard.Action{Operation: keyboard.OpCreate, Name: name, Design: &d})
		if err != nil {
			return err
		}
		for _, s := range next {
			if s.Name == name {
				item = s
				return nil
			}
		}
		return &rust.Error{Code: "community_storage"}
	}, func(err error) {
		t.saveBusy.Set(false)
		if err != nil {
			t.message.Set(keyboard.LibraryMessage(t.cx, err))
			return
		}
		saved := map[int]keyboard.Saved{}
		for k, v := range t.saved.GetUntracked() {
			saved[k] = v
		}
		saved[index] = item
		t.saved.Set(saved)
		t.message.Set(locales.SavedNotice(t.cx))
		if then != nil {
			then(item)
		}
	})
}

// beginPublish saves the proposal first, then opens the publish form for the saved design.
func (t *tab) beginPublish(index int) {
	if t.publishBusy.GetUntracked() {
		return
	}
	proposals := t.proposals.GetUntracked()
	if index >= len(proposals) {
		return
	}
	description := proposals[index].Description
	t.save(index, func(item keyboard.Saved) {
		t.publication.Name.Set(item.Name)
		t.publication.Description.Set(description)
		t.publication.Agreed.Set(false)
		t.publication.Reset()
		t.category.Set("other")
		t.publishFailed.Set("")
		t.publishing.Set(&item)
	})
}

func (t *tab) publishDialog(cx *core.Scope) core.Node {
	item := t.publishing.Get()
	if item == nil {
		return core.View{}
	}
	closeDialog := func() {
		if !t.publishBusy.GetUntracked() {
			t.publishing.Set(nil)
		}
	}
	return ui.Dialog{Open: func() bool { return t.publishing.Get() != nil }, Title: locales.PublishTitle(cx), Label: locales.PublishLabel(cx), TestID: "ai-publish-dialog",
		OnOpenChange: func(open bool, _ base.Reason) {
			if !open {
				closeDialog()
			}
		},
		Children: []core.Node{
			t.publication.Fields(cx, locales.Agreement(cx), t.publishBusy.Get),
			kit.CategorySelect(cx, locales.CategoryLabel(cx), t.category.Get, t.publishBusy.Get, func(c string) { t.publication.Reset(); t.category.Set(c) }, "ai-publish-category"),
			ui.Text(locales.PublicWarning(cx), 12, ui.Regular, ui.ColorsOf(cx).Muted),
			kit.Feedback(cx, t.publishFailed.Get, func() bool { return false }, "ai-publish-error"),
		},
		Footer: []core.Node{
			ui.Button{Text: locales.Cancel(cx), Variant: ui.ButtonSecondary, TestID: "ai-publish-cancel", Disabled: t.publishBusy.Get, OnPress: closeDialog},
			ui.Button{Text: locales.PublishPublic(cx), Variant: ui.ButtonPrimary, TestID: "ai-publish-submit", OnPress: t.publish,
				Disabled: func() bool { return !t.publication.Agreed.Get() || t.publishBusy.Get() }},
		}}
}

// publish sends the saved design to the keyboard skin community under the form's name, description and category.
func (t *tab) publish() {
	item := t.publishing.GetUntracked()
	if item == nil || !t.publication.Agreed.GetUntracked() || t.publishBusy.GetUntracked() {
		return
	}
	f := kit.PublishFields(t.publication.Name.GetUntracked(), t.publication.Description.GetUntracked())
	if !f.NameValid || !f.DescriptionOK {
		t.publishFailed.Set(locales.InvalidFields(t.cx))
		return
	}
	t.publishBusy.Set(true)
	t.publishFailed.Set("")
	action := map[string]any{"operation": "keyboard_skin_publish", "id": item.ID, "name": f.Name, "description": f.Description,
		"design": item.Design, "category": t.category.GetUntracked()}
	rust.Do(t.cx, func(ctx context.Context) error { return kit.Call(ctx, t.client, t.where, action, nil) }, func(err error) {
		t.publishBusy.Set(false)
		if err != nil {
			if code := kit.Code(err); code != "" {
				t.publishFailed.Set(locales.PublishFailedCode(t.cx, code))
			} else {
				t.publishFailed.Set(locales.PublishFailed(t.cx))
			}
			return
		}
		t.publishing.Set(nil)
		t.message.Set(locales.Published(t.cx))
	})
}
