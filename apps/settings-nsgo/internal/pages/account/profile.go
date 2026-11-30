package account

import (
	"context"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"

	"msime/settings-nsgo/internal/pages/account/locales"
	"msime/settings-nsgo/internal/pages/community/skins/kit"
	"msime/settings-nsgo/internal/rust"
	"msime/settings-nsgo/internal/widgets/row"
)

// avatars holds the signed-in user's avatar image, read from the core whenever the avatar URL changes (AccountAvatar): the page loads no remote image itself.
type avatars struct {
	p      *page
	url    string
	image  *core.Signal[[]byte]
	loaded map[string][]byte
}

func newAvatars(p *page) *avatars {
	return &avatars{p: p, image: core.NewSignalFunc[[]byte](p.cx, nil, func(a, b []byte) bool { return len(a) == len(b) && string(a) == string(b) }),
		loaded: map[string][]byte{}}
}

// follow reads user's avatar when its URL is new; a URL already read shows at once, and a failed read is tried again next time.
func (a *avatars) follow(user *User) {
	if user == nil || user.AvatarURL == a.url {
		return
	}
	url := user.AvatarURL
	a.url = url
	if url == "" {
		a.image.Set(nil)
		return
	}
	if img, ok := a.loaded[url]; ok {
		a.image.Set(img)
		return
	}
	a.image.Set(nil)
	api := a.p.api
	var img []byte
	rust.Do(a.p.cx, func(ctx context.Context) error {
		var err error
		img, err = api.avatar(ctx)
		return err
	}, func(err error) {
		if err != nil || img == nil || a.url != url {
			return
		}
		a.loaded[url] = img
		a.image.Set(img)
	})
}

// view draws the avatar: the image, or name's first character without one.
func (a *avatars) view(name func() string, size core.Points, testID string) core.Node {
	return core.Dynamic(func(cx *core.Scope) core.Node {
		av := ui.Avatar{Name: firstRune(name()), Size: size, TestID: testID}
		if img := a.image.Get(); len(img) > 0 {
			av.Image = core.ImageSource{Data: img}
		}
		return av
	})
}

// nickname is a nickname draft checked against the shared rule as it is typed (useAccountRename): the answer for the current draft, the length limits of the last good answer, and whether the check is running or unavailable.
type nickname struct {
	p         *page
	userID    string
	value     *core.Signal[string]
	answer    *core.Signal[*NamePresentation]
	limits    *core.Signal[*NamePresentation]
	checking  *core.Signal[bool]
	failed    *core.Signal[bool]
	sequence  int
	onRenamed func(Profile)
}

func newNickname(cx *core.Scope, p *page, user User, onRenamed func(Profile)) *nickname {
	n := &nickname{p: p, userID: user.ID, value: core.NewSignal(cx, user.DisplayName), answer: core.NewSignal[*NamePresentation](cx, nil),
		limits: core.NewSignal[*NamePresentation](cx, nil), checking: core.NewSignal(cx, true), failed: core.NewSignal(cx, false), onRenamed: onRenamed}
	n.check(user.DisplayName)
	return n
}

// check asks the shared rule about draft; only the answer for the latest draft counts.
func (n *nickname) check(draft string) {
	n.sequence++
	seq := n.sequence
	n.checking.Set(true)
	a := n.p.api
	var answer NamePresentation
	rust.Do(n.p.cx, func(ctx context.Context) error {
		var err error
		answer, err = a.presentName(ctx, draft, "")
		return err
	}, func(err error) {
		if seq != n.sequence {
			return
		}
		n.checking.Set(false)
		if err != nil {
			n.answer.Set(nil)
			n.failed.Set(true)
			return
		}
		n.failed.Set(false)
		n.answer.Set(&answer)
		n.limits.Set(&answer)
	})
}

func (n *nickname) set(v string) {
	n.value.Set(v)
	n.check(v)
}

// normalized is the draft as the rule trims it, the raw draft until it answered.
func (n *nickname) normalized() string {
	if a := n.answer.Get(); a != nil && !n.checking.Get() {
		return a.Normalized
	}
	return n.value.Get()
}

func (n *nickname) valid() bool {
	a := n.answer.Get()
	return a != nil && !n.checking.Get() && a.Valid
}

// guidance is the line under the field: why it cannot be saved, or what the nickname is for.
func (n *nickname) guidance(cx *core.Scope) string {
	switch {
	case n.failed.Get() && !n.checking.Get():
		return locales.NameUnavailable(cx)
	case n.checking.Get():
		return locales.NameChecking(cx)
	case n.normalized() == "":
		return locales.NameEmpty(cx)
	case n.valid():
		return locales.NameHelp(cx)
	}
	if l := n.limits.Get(); l != nil {
		return locales.NameInvalidMax(cx, strconv.Itoa(l.MaximumChars))
	}
	return locales.NameInvalid(cx)
}

func (n *nickname) hasError() bool {
	return (n.failed.Get() && !n.checking.Get()) || (!n.checking.Get() && !n.valid() && n.normalized() != "")
}

// counter is the draft's length against the limit.
func (n *nickname) counter() string {
	count := strconv.Itoa(utf8.RuneCountInString(n.normalized()))
	if l := n.limits.Get(); l != nil {
		return count + "/" + strconv.Itoa(l.MaximumChars)
	}
	return count
}

// field is the nickname input with its guidance, and on phones the counter.
func (n *nickname) field(cx *core.Scope, counter bool) core.Node {
	// The field is built again only when the limit changes, which it does once, as the first answer arrives.
	limit := core.NewMemo(cx, func() int {
		if l := n.limits.Get(); l != nil {
			return l.MaximumUTF16Units
		}
		return 0
	})
	nodes := []core.Node{
		core.Dynamic(func(cx *core.Scope) core.Node {
			return ui.Input{Label: locales.NameAria(cx), TestID: "nickname", Value: n.value.Get, OnChange: n.set, Disabled: n.p.busy.Get, MaxLength: limit.Get()}
		}),
		core.Dynamic(func(cx *core.Scope) core.Node {
			return line(cx, func() string { return n.guidance(cx) }, n.hasError(), "nickname-guidance")
		}),
	}
	if counter {
		nodes = append(nodes, line(cx, n.counter, false, "nickname-counter"))
	}
	return core.View{Style: core.Style{Gap: 4}, Children: nodes}
}

// rename checks the draft once more and saves its normalized form.
func (n *nickname) rename() {
	draft := n.value.GetUntracked()
	a := n.p.api
	var updated Profile
	n.p.run(func(ctx context.Context) error {
		answer, err := a.presentName(ctx, draft, "")
		if err != nil {
			return err
		}
		if !answer.Valid {
			return errInvalid
		}
		updated, err = a.rename(ctx, answer.Normalized)
		return err
	}, func() {
		n.p.applyProfile(updated)
		n.value.Set(updated.User.DisplayName)
		n.check(updated.User.DisplayName)
		n.p.notice.Set(locales.Renamed(n.p.cx))
		if n.onRenamed != nil {
			n.onRenamed(updated)
		}
	}, false)
}

// ShortID is the account id's label: # and its first six characters in capitals.
func ShortID(id string) string {
	head := id
	if utf8.RuneCountInString(head) > 6 {
		head = string([]rune(head)[:6])
	}
	return "#" + strings.ToUpper(head)
}

// Day writes an RFC 3339 time as the local date, as zh-CN's toLocaleDateString does; "" for a time it cannot read.
func Day(value string) string {
	t, err := time.Parse(time.RFC3339Nano, value)
	if err != nil {
		if t, err = time.Parse("2006-01-02", value); err != nil {
			return ""
		}
	}
	return t.Local().Format("2006/1/2")
}

// identity is the account's details (AccountIdentityDetails): the id to copy, the email, the sign-in methods and the day it joined.
func (p *page) identity(cx *core.Scope, user User) core.Node {
	colors := ui.ColorsOf(cx)
	item := func(label string, value core.Node, id string) core.Node {
		return core.View{TestID: id, Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 12, MinHeight: core.Pt(32)}, Children: []core.Node{
			core.View{Style: core.Style{Width: core.Pt(80)}, Children: []core.Node{ui.Text(label, 12.5, ui.Regular, colors.Muted)}},
			core.View{Style: core.Style{FlexGrow: 1, FlexShrink: 1}, Children: []core.Node{value}},
		}}
	}
	text := func(s string) core.Node { return ui.Text(s, 13, ui.Regular, colors.Text) }
	rows := []core.Node{
		item(locales.AccountID(cx), core.Dynamic(func(cx *core.Scope) core.Node {
			label := ShortID(user.ID)
			if p.copied.Get() {
				label = locales.Copied(cx)
			}
			return ui.Button{Text: label, Label: locales.CopyID(cx), Variant: ui.ButtonGhost, TestID: "copy-id", OnPress: func() { p.copyID(user.ID) }}
		}), "identity-id"),
	}
	if user.Email != "" {
		rows = append(rows, item(locales.Email(cx), text(user.Email), "identity-email"))
	}
	rows = append(rows,
		item(locales.Methods(cx), core.Dynamic(func(cx *core.Scope) core.Node {
			s := p.profile.Get().ProviderList()
			if s == "" {
				s = locales.MethodsLoading(cx)
			}
			return text(s)
		}), "identity-methods"),
		item(locales.Joined(cx), text(Day(user.CreatedAt)), "identity-joined"),
	)
	return core.View{TestID: "identity", Style: core.Style{Gap: 2}, Children: rows}
}

// card is the signed-in user's card, which opens the profile: a dialog on desktops, a sub-view on phones.
func (p *page) card(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	current := func() User {
		if u := p.user.Get(); u != nil {
			return *u
		}
		return User{}
	}
	return core.View{Role: core.RoleButton, Accessible: true, Label: locales.EditProfile(cx), TestID: "profile-card", Disabled: p.busy.Get,
		OnPress: func(core.PressEvent) {
			if p.mobile {
				p.sub.Set(subProfile)
				return
			}
			p.editing.Set(true)
		},
		Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 12, Padding: core.All(16), CornerRadius: 12, BorderWidth: 1, BorderColor: colors.Border()},
		Children: []core.Node{
			p.avatar.view(func() string { return current().PreferredName }, 52, "profile-avatar"),
			core.View{Style: core.Style{FlexGrow: 1, FlexShrink: 1, Gap: 2}, Children: []core.Node{
				ui.Textf(func() string { return current().PreferredName }, 17, ui.Medium, colors.Text),
				ui.Textf(func() string {
					if e := current().Email; e != "" {
						return e
					}
					return locales.SignedInNote(cx)
				}, 12.5, ui.Regular, colors.Muted),
			}},
			ui.Text("›", 18, ui.Regular, colors.Muted),
		}}
}

// chooseAvatar picks a PNG or JPEG and uploads it; a file the core refuses is said to be the wrong kind of image.
func (p *page) chooseAvatar() {
	if p.busy.GetUntracked() {
		return
	}
	p.cx.PickFiles(core.PickFilesOptions{Types: []string{".png", ".jpg", ".jpeg"}}, func(files []core.File, err error) {
		if err != nil {
			p.failure.Set(Message(p.cx, err))
			return
		}
		if len(files) == 0 || files[0].Path == "" {
			return
		}
		path := files[0].Path
		var updated Profile
		p.run(func(ctx context.Context) error {
			var err error
			updated, err = p.api.uploadAvatar(ctx, path)
			if kit.Code(err) == "account_invalid" {
				// The core refuses a file that is not a small PNG or JPEG as an invalid request; say what was wrong with the file rather than with the input.
				return &rust.Error{Code: "account_avatar_invalid"}
			}
			return err
		}, func() {
			p.applyProfile(updated)
			p.notice.Set(locales.AvatarUpdated(p.cx))
		}, false)
	})
}

func (p *page) removeAvatar() {
	var updated Profile
	p.run(func(ctx context.Context) error {
		var err error
		updated, err = p.api.removeAvatar(ctx)
		return err
	}, func() {
		p.applyProfile(updated)
		p.notice.Set(locales.AvatarRemoved(p.cx))
	}, false)
}

// profileDialog is the desktop 编辑资料 dialog: the avatar, the nickname and the account's details.
func (p *page) profileDialog(cx *core.Scope, user User) core.Node {
	colors := ui.ColorsOf(cx)
	n := newNickname(cx, p, user, nil)
	closeDialog := func() {
		if !p.busy.GetUntracked() {
			p.editing.Set(false)
		}
	}
	avatar := p.avatar.view(func() string { return n.normalized() }, 40, "dialog-avatar")
	preview := []core.Node{
		ui.Press{Label: locales.ChangeAvatar(cx), TestID: "change-avatar", Disabled: p.busy.Get, OnPress: p.chooseAvatar, Children: []core.Node{avatar}},
		row.Help{Title: locales.ChangeAvatar(cx), Paragraphs: []string{locales.AvatarHelp(cx)}, TestID: "avatar-help"},
		core.Dynamic(func(cx *core.Scope) core.Node {
			name := n.normalized()
			if name == "" {
				name = locales.NamePlaceholder(cx)
			}
			return ui.Text(name, 15, ui.Medium, colors.Text)
		}),
	}
	preview = append(preview, core.Show{When: func() bool { u := p.user.Get(); return u != nil && u.AvatarUploaded }, Then: func(cx *core.Scope) core.Node {
		return ui.Button{Text: locales.RemoveAvatar(cx), Variant: ui.ButtonGhost, TestID: "remove-avatar", Disabled: p.busy.Get, OnPress: p.removeAvatar}
	}})
	return ui.Dialog{Open: p.editing.Get, Title: locales.EditTitle(cx), Label: locales.EditProfile(cx), TestID: "profile-dialog",
		OnOpenChange: func(open bool, _ base.Reason) {
			if !open {
				closeDialog()
			}
		},
		Children: []core.Node{
			core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 10}, Children: preview},
			n.field(cx, false),
			p.identity(cx, user),
		},
		Footer: []core.Node{
			ui.Button{Text: locales.Cancel(cx), Variant: ui.ButtonSecondary, TestID: "profile-cancel", Disabled: p.busy.Get, OnPress: closeDialog},
			ui.Button{Text: locales.SaveProfile(cx), Variant: ui.ButtonPrimary, TestID: "profile-save",
				Disabled: func() bool { return p.busy.Get() || !n.valid() || n.normalized() == user.DisplayName },
				OnPress: func() {
					n.rename()
					p.editing.Set(false)
				}},
		}}
}

// mobileProfile is the phone's 编辑资料 sub-view (MobileAccountProfilePage): the avatar and name, the nickname, the account's details and the session actions.
func (p *page) mobileProfile(cx *core.Scope, user User) core.Node {
	colors := ui.ColorsOf(cx)
	n := newNickname(cx, p, user, nil)
	heading := func(s string) core.Node {
		t := ui.Text(s, 15, ui.Medium, colors.Text)
		t.Role = core.RoleHeader
		return t
	}
	name := func() string {
		if n.checking.Get() || n.failed.Get() {
			return user.PreferredName
		}
		if s := n.normalized(); s != "" {
			return s
		}
		return locales.DefaultName(cx)
	}
	section := func(children ...core.Node) core.Node {
		return core.View{Style: core.Style{Gap: 8, Padding: core.All(14), CornerRadius: 12, BorderWidth: 1, BorderColor: colors.Border()}, Children: children}
	}
	actions := []core.Node{
		ui.Button{Text: locales.SignOut(cx), Variant: ui.ButtonSecondary, TestID: "action-logout", Disabled: p.busy.Get, OnPress: func() { p.confirmation.Set(confirmLogout) }},
		ui.Button{Text: locales.SignOutAll(cx), Variant: ui.ButtonSecondary, TestID: "action-logout-all", Disabled: p.busy.Get, OnPress: func() { p.confirmation.Set(confirmLogoutAll) }},
		ui.Button{Text: locales.Relogin(cx), Variant: ui.ButtonSecondary, TestID: "action-relogin", Disabled: p.busy.Get, OnPress: func() { p.confirmation.Set(confirmRelogin) }},
		ui.Button{Text: locales.DeleteAccount(cx), Variant: ui.ButtonGhost, Color: colors.Danger, TestID: "action-delete", Disabled: p.busy.Get, OnPress: func() { p.confirmation.Set(confirmDelete) }},
	}
	return core.View{TestID: "account-profile", Style: core.Style{Gap: 16}, Children: []core.Node{
		core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 8}, Children: []core.Node{
			ui.Button{Text: locales.Back(cx), Variant: ui.ButtonGhost, TestID: "profile-back", Disabled: p.busy.Get, OnPress: func() { p.sub.Set("") }},
			heading(locales.EditTitle(cx)),
		}},
		p.statusLines(cx, p.failure.Get, p.notice.Get, "profile"),
		section(
			core.View{Style: core.Style{AlignItems: core.AlignCenter, Gap: 6}, Children: []core.Node{
				p.avatar.view(name, 72, "profile-large-avatar"),
				core.Dynamic(func(cx *core.Scope) core.Node {
					s := n.normalized()
					if s == "" {
						s = locales.NamePlaceholder(cx)
					}
					return ui.Text(s, 17, ui.Medium, colors.Text)
				}),
				ui.Text(locales.NameTagline(cx), 12.5, ui.Regular, colors.Muted),
			}},
		),
		section(heading(locales.Nickname(cx)), n.field(cx, true),
			ui.Button{Text: locales.SaveNickname(cx), Variant: ui.ButtonPrimary, TestID: "nickname-save",
				Disabled: func() bool { return p.busy.Get() || !n.valid() || n.normalized() == user.DisplayName }, OnPress: n.rename}),
		section(heading(locales.AccountInfo(cx)), p.identity(cx, user)),
		section(heading(locales.AccountActions(cx)), core.View{Style: core.Style{Direction: core.Row, Wrap: core.Wrap, Gap: 8}, Children: actions}),
		p.confirmDialog(cx, true),
	}}
}

// confirmDialog asks before a session action (AccountConfirmation); phones label the button 确认.
func (p *page) confirmDialog(cx *core.Scope, plainLabel bool) core.Node {
	return core.Dynamic(func(cx *core.Scope) core.Node {
		action := p.confirmation.Get()
		if action == "" {
			return core.View{}
		}
		var label, message string
		switch action {
		case confirmLogout:
			label, message = locales.ConfirmLogout(cx), locales.ConfirmLogoutMessage(cx)
		case confirmLogoutAll:
			label, message = locales.ConfirmLogoutAll(cx), locales.ConfirmLogoutAllMessage(cx)
		case confirmRelogin:
			label, message = locales.ConfirmRelogin(cx), locales.ConfirmReloginMessage(cx)
		default:
			label, message = locales.ConfirmDelete(cx), locales.ConfirmDeleteMessage(cx)
		}
		button := label
		if plainLabel {
			button = locales.Confirm(cx)
		}
		ok := ui.AlertAction{Text: button, Variant: ui.ButtonPrimary, TestID: "confirm-ok", OnPress: func() { p.confirmed(action) }}
		if action == confirmDelete {
			ok.Color = ui.ColorsOf(cx).Danger
		}
		return ui.AlertDialog{Open: func() bool { return p.confirmation.Get() != "" }, Title: label, Description: message, TestID: "confirm",
			OnOpenChange: func(open bool, _ base.Reason) {
				if !open && p.confirmation.GetUntracked() == action {
					p.confirmation.Set("")
				}
			},
			Actions: []ui.AlertAction{{Text: locales.Cancel(cx), Variant: ui.ButtonSecondary, TestID: "confirm-cancel", OnPress: func() { p.confirmation.Set("") }}, ok}}
	})
}
