// Package contacts is Android's 联系人 settings page (route settings:contacts), as ContactsPage draws it: how many names the shared mention list holds, importing the phone's contacts into it (the permission is asked for only when the user imports), reading them again and clearing the list. The list is the plugins store's mentions.json under the preferences directory, which the keyboard matches the letters after @ against; it never leaves the device.
//
// The host reads the contacts (native.pick_contacts); the page keeps the first number of each name, at most 1000 names, and saves them through Rust's plugins save_mentions, which replaces the list.
package contacts

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"strings"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"

	"msime/settings-nsgo/internal/hostenv"
	"msime/settings-nsgo/internal/pages/contacts/locales"
	"msime/settings-nsgo/internal/platform"
	"msime/settings-nsgo/internal/rust"
	"msime/settings-nsgo/internal/shell"
	"msime/settings-nsgo/internal/widgets/row"
)

// ID is the page's route id.
const ID = "contacts"

// Method is the Rust export that keeps the mention list: {state_root, sound_packs, action}.
const Method = "plugins"

// MaxContacts is how many names an import keeps, the list's limit (client-services' mentions MAX_ENTRIES).
const MaxContacts = 1000

func init() {
	shell.Register(shell.Page{ID: ID, Title: locales.Title, Icon: lucide.Contact, New: New,
		Keywords: func(cx *core.Scope) []string { return strings.Fields(locales.Keywords(cx)) }})
}

// Contact is one row the host read from the phone's contacts.
type Contact struct {
	Name  string `json:"name"`
	Phone string `json:"phone"`
}

// Entry is one entry of the mention list. Key is "" for imported contacts: the host derives the reading of a name itself.
type Entry struct {
	Text  string `json:"text"`
	Key   string `json:"key"`
	Phone string `json:"phone"`
}

// Entries turns the host's rows into the list ContactsPage saves: names trimmed and blank ones skipped, the first number of a name kept, at most MaxContacts names, in the host's order.
func Entries(rows []Contact) []Entry {
	out := []Entry{}
	seen := map[string]bool{}
	for _, r := range rows {
		if len(out) >= MaxContacts {
			break
		}
		name := strings.TrimSpace(r.Name)
		if name == "" || seen[name] {
			continue
		}
		seen[name] = true
		out = append(out, Entry{Text: name, Phone: strings.TrimSpace(r.Phone)})
	}
	return out
}

// Caller is the part of rust.Client the list needs.
type Caller interface {
	Call(ctx context.Context, method string, params, out any) error
}

// List is the mention list under one preferences directory.
type List struct {
	Client    Caller
	Directory string
}

// errNoDirectory is a list without a preferences directory: the first setup has not run.
var errNoDirectory = errors.New("contacts: no preferences directory")

func (l List) call(ctx context.Context, action map[string]any, out any) error {
	if !strings.HasPrefix(l.Directory, "/") {
		return errNoDirectory
	}
	return l.Client.Call(ctx, Method, map[string]any{"state_root": l.Directory, "sound_packs": nil, "action": action}, out)
}

// Load returns the saved list.
func (l List) Load(ctx context.Context) ([]Entry, error) {
	var entries []Entry
	err := l.call(ctx, map[string]any{"operation": "load_mentions"}, &entries)
	return entries, err
}

// Save replaces the list with entries.
func (l List) Save(ctx context.Context, entries []Entry) error {
	if entries == nil {
		entries = []Entry{}
	}
	return l.call(ctx, map[string]any{"operation": "save_mentions", "entries": entries}, nil)
}

// picked is native.pick_contacts' answer.
type picked struct {
	Granted  bool      `json:"granted"`
	Contacts []Contact `json:"contacts"`
}

// errDenied is the user refusing the contacts permission.
var errDenied = errors.New("contacts: permission denied")

// pick asks the host for the phone's contacts.
func pick(ctx context.Context, sh platform.Shell) ([]Contact, error) {
	res, err := sh.CallNative(ctx, platform.NativePickContacts, map[string]any{})
	if err != nil {
		return nil, err
	}
	raw, err := json.Marshal(res)
	if err != nil {
		return nil, err
	}
	var p picked
	if err := json.Unmarshal(raw, &p); err != nil {
		return nil, err
	}
	if !p.Granted {
		return nil, errDenied
	}
	return p.Contacts, nil
}

type page struct {
	cx    *core.Scope
	list  List
	shell platform.Shell

	count   *core.Signal[int] // -1 while loading
	failed  *core.Signal[bool]
	busy    *core.Signal[bool]
	notice  *core.Signal[string]
	problem *core.Signal[string]
	gen     int
}

// New builds the page.
func New(cx *core.Scope) core.Node {
	sh := platform.Use(cx)
	p := &page{cx: cx, list: List{Client: rust.Use(cx), Directory: hostenv.UsePaths(cx).PreferencesDirectory}, shell: sh,
		count: core.NewSignal(cx, -1), failed: core.NewSignal(cx, false), busy: core.NewSignal(cx, false),
		notice: core.NewSignal(cx, ""), problem: core.NewSignal(cx, "")}
	if p.list.Client == nil {
		return core.View{TestID: "contacts"}
	}
	p.reload()
	active := core.NewMemo(cx, func() bool { return cx.Env().Lifecycle() == core.LifecycleActive })
	was := true
	cx.Effect(func() {
		now := active.Get()
		if now && !was {
			core.Untracked(cx, func() struct{} { p.reload(); return struct{}{} })
		}
		was = now
	})

	m := locales.For(cx)
	colors := ui.ColorsOf(cx)
	line := func(id string, text func() string, color func() core.Color) core.Node {
		return core.Show{When: func() bool { return text() != "" }, Then: func(*core.Scope) core.Node {
			t := ui.Textf(text, 12.5, ui.Regular, color)
			t.TestID = id
			t.Style.Padding = core.Symmetric(0, 12)
			return t
		}}
	}
	status := func() string {
		switch n := p.count.Get(); {
		case p.failed.Get():
			return m.LoadFailed()
		case n < 0:
			return m.Loading()
		default:
			return m.Saved(strconv.Itoa(n))
		}
	}
	busy := func() bool { return p.busy.Get() }
	canImport := sh != nil && sh.Can(platform.CanCallNative)
	var rows []core.Node
	if canImport {
		rows = append(rows,
			row.Row{Title: m.Import(), Help: []string{m.ImportHelp()}, TestID: "import", Disabled: busy,
				Control: ui.Button{Text: m.ImportButton(), TestID: "import-button", OnPress: p.importContacts}},
			row.Row{Title: m.Refresh(), Help: []string{m.RefreshHelp()}, TestID: "refresh", Disabled: busy,
				Control: ui.Button{Text: m.RefreshButton(), Variant: ui.ButtonSecondary, TestID: "refresh-button", OnPress: p.importContacts}})
	}
	rows = append(rows, row.Row{Title: m.Clear(), Help: []string{m.ClearHelp()}, TestID: "clear", Disabled: busy,
		Control: ui.Button{Text: m.ClearButton(), Variant: ui.ButtonSecondary, Color: colors.Danger, TestID: "clear-button", OnPress: p.clear}})
	return core.View{TestID: "contacts", Style: core.Style{Gap: 16}, Children: []core.Node{
		line("contacts-problem", p.problem.Get, colors.Danger),
		line("contacts-notice", p.notice.Get, colors.Muted),
		row.Group{Title: m.Group(), Help: []string{m.GroupHelp()}, Note: status, TestID: "contacts-group", Rows: rows},
	}}
}

func (p *page) reload() {
	p.gen++
	gen := p.gen
	var entries []Entry
	rust.Do(p.cx, func(ctx context.Context) error {
		var err error
		entries, err = p.list.Load(ctx)
		return err
	}, func(err error) {
		if gen != p.gen {
			return
		}
		p.failed.Set(err != nil)
		if err == nil {
			p.count.Set(len(entries))
		}
	})
}

// start marks the page busy and clears the last outcome, false while another action runs.
func (p *page) start() bool {
	if p.busy.GetUntracked() {
		return false
	}
	p.busy.Set(true)
	p.notice.Set("")
	p.problem.Set("")
	return true
}

// importContacts reads the phone's contacts through the host and replaces the list with them; 导入 and 刷新 both do it, as on Android.
func (p *page) importContacts() {
	if !p.start() {
		return
	}
	m := locales.For(p.cx)
	var entries []Entry
	var readErr error
	rust.Do(p.cx, func(ctx context.Context) error {
		rows, err := pick(ctx, p.shell)
		if err != nil {
			readErr = err
			return err
		}
		entries = Entries(rows)
		return p.list.Save(ctx, entries)
	}, func(err error) {
		p.busy.Set(false)
		switch {
		case errors.Is(readErr, errDenied):
			p.problem.Set(m.Denied())
		case readErr != nil:
			p.problem.Set(m.ReadFailed())
		case err != nil:
			p.problem.Set(m.SaveFailed())
		default:
			p.notice.Set(m.Imported(strconv.Itoa(len(entries))))
			p.reload()
		}
	})
}

// clear empties the list; the phone's contacts stay as they are.
func (p *page) clear() {
	if !p.start() {
		return
	}
	m := locales.For(p.cx)
	rust.Do(p.cx, func(ctx context.Context) error { return p.list.Save(ctx, nil) }, func(err error) {
		p.busy.Set(false)
		if err != nil {
			p.problem.Set(m.ClearFailed())
			return
		}
		p.notice.Set(m.Cleared())
		p.reload()
	})
}
