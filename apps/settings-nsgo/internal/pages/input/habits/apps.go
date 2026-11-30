package habits

import (
	"context"
	"path/filepath"
	"strconv"
	"strings"
	"unicode"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"

	"msime/settings-nsgo/internal/hostenv"
	"msime/settings-nsgo/internal/pages/input/habits/locales"
	"msime/settings-nsgo/internal/rust"
	"msime/settings-nsgo/internal/widgets/row"
)

// The limits of client-core's preferences: MAX_APP_INPUT_MODE_RULES and MAX_APP_INPUT_MODE_RULE_ID_BYTES, shared by the app exceptions, the Vim mode apps and the cross-commit spacing exclusions.
const (
	MaxAppRules       = 32
	MaxAppRuleIDBytes = 64
)

// The modes an app exception starts an application in (client-core's AppInputModeRule).
const (
	ModeChinese = "chinese"
	ModeEnglish = "english"
)

// Methods of msime-settings-host on macOS (settings-host/src/macos_apps.rs): the application at a picked path, and the names of installed applications by bundle identifier.
const (
	MethodApplicationInfo  = "macos.application_info"
	MethodApplicationNames = "macos.application_names"
)

// The problems an application identifier can have, as app-input-mode-rules.ts names them.
const (
	problemEmpty            = "empty"
	problemNotExe           = "not_exe"
	problemInvalidCharacter = "invalid_character"
	problemTooLong          = "too_long"
	problemDuplicate        = "duplicate"
	problemTooMany          = "too_many"
)

// trimSpace trims what JavaScript's String.prototype.trim does: Unicode white space, the no-break and ideographic spaces among it, and the byte order mark.
func trimSpace(s string) string {
	return strings.TrimFunc(s, func(r rune) bool { return unicode.IsSpace(r) || r == '\uFEFF' })
}

// asciiLower lowercases ASCII letters only, as the IME compares identifiers.
func asciiLower(s string) string {
	b := []byte(s)
	for i, c := range b {
		if 'A' <= c && c <= 'Z' {
			b[i] = c + 'a' - 'A'
		}
	}
	return string(b)
}

// NormalizeAppID is the identifier a user typed or a picker gave, as the rules store it: on Windows the executable's file name (a pasted path loses its folders and the quotes Explorer's "Copy as path" adds) in ASCII lowercase, as the Server compares base names; on Linux the program name the input method framework reports, a pasted path reduced to its last part; on macOS the bundle identifier as it is. White space around it goes everywhere.
func NormalizeAppID(raw, platform string) string {
	trimmed := trimSpace(raw)
	switch platform {
	case hostenv.PlatformLinux:
		return trimSpace(trimmed[strings.LastIndex(trimmed, "/")+1:])
	case hostenv.PlatformWindows:
		if len(trimmed) >= 2 && strings.HasPrefix(trimmed, `"`) && strings.HasSuffix(trimmed, `"`) {
			trimmed = trimSpace(trimmed[1 : len(trimmed)-1])
		}
		base := trimmed[max(strings.LastIndex(trimmed, `\`), strings.LastIndex(trimmed, "/"))+1:]
		return asciiLower(trimSpace(base))
	}
	return trimmed
}

// AppIDProblem says why id cannot join a list holding existing, "" when it can: the preferences' own checks, plus the .exe ending on Windows, where the Server matches process base names.
func AppIDProblem(id string, existing []string, platform string) string {
	if id == "" {
		return problemEmpty
	}
	if len(id) > MaxAppRuleIDBytes {
		return problemTooLong
	}
	for _, r := range id {
		// Rust's char::is_control (U+0000–U+001F, U+007F–U+009F) and the two path separators.
		if r < 0x20 || (r >= 0x7f && r <= 0x9f) || r == '\\' || r == '/' {
			return problemInvalidCharacter
		}
	}
	if platform == hostenv.PlatformWindows && !strings.HasSuffix(strings.ToLower(id), ".exe") {
		return problemNotExe
	}
	folded := asciiLower(id)
	for _, e := range existing {
		if asciiLower(e) == folded {
			return problemDuplicate
		}
	}
	if len(existing) >= MaxAppRules {
		return problemTooMany
	}
	return ""
}

// problemText is what the user reads for problem.
func problemText(cx *core.Scope, problem, platform string) string {
	switch problem {
	case problemEmpty:
		switch platform {
		case hostenv.PlatformWindows:
			return locales.AppEmptyWindows(cx)
		case hostenv.PlatformLinux:
			return locales.AppEmptyLinux(cx)
		}
		return locales.AppEmptyMacos(cx)
	case problemNotExe:
		return locales.AppNotExe(cx)
	case problemInvalidCharacter:
		return locales.AppInvalidCharacter(cx)
	case problemTooLong:
		return locales.AppTooLong(cx, strconv.Itoa(MaxAppRuleIDBytes))
	case problemDuplicate:
		return locales.AppDuplicate(cx)
	case problemTooMany:
		return locales.AppTooMany(cx, strconv.Itoa(MaxAppRules))
	}
	return ""
}

// pickedApp is an application the user picked: the identifier the rules use and the name people read.
type pickedApp struct {
	ID   string
	Name string
}

// errNotApplication is what a pick that found no application fails with, as the Tauri pick_application did.
const errNotApplication = "not_application"

// appList edits one list of applications by identifier: the app exceptions (with a mode per application), the Vim mode apps and the cross-commit spacing exclusions. It ports use-app-input-mode-rules.ts and use-vim-mode-apps.ts: macOS and Windows pick the application with the system's file picker, Linux types the program name; macOS shows installed applications by name.
type appList struct {
	p  *page
	id string
	// ids follows the identifiers in the list, sorted; add and remove change it.
	ids    func() []string
	add    func(id string)
	remove func(id string)
	// mode and setMode, when set, give each application its starting mode.
	mode    func(id string) string
	setMode func(id, mode string)
	// listName names the list in the not-an-application warning.
	listName     func() string
	pickLabel    string
	addTitle     string
	addHelp      []string
	removeLabel  func(name string) string
	empty        func() string
	modeLabel    func(name string) string
	typedLabel   string
	typedExample string

	names   *core.Signal[map[string]string]
	draft   *core.Signal[string]
	warning *core.Signal[string]
	picking *core.Signal[bool]
}

// canPick reports whether this platform picks applications with a dialog: macOS by bundle, Windows by executable. Linux has no such dialog for the program names its framework reports.
func (l *appList) canPick() bool {
	return l.p.macos() || l.p.windows()
}

func (l *appList) testID(part string) string { return l.id + "-" + part }

// nodes are the list's rows: one per application, then the add row and its warning.
func (l *appList) nodes(cx *core.Scope) []core.Node {
	l.names = core.NewSignalFunc(cx, map[string]string{}, nil)
	l.draft = core.NewSignal(cx, "")
	l.warning = core.NewSignal(cx, "")
	l.picking = core.NewSignal(cx, false)
	if l.p.macos() && l.p.client != nil && l.p.client.Has(MethodApplicationNames) {
		l.lookUpNames(cx)
	}
	full := func() bool { return len(l.ids()) >= MaxAppRules }
	entries := core.Each(l.ids, func(id string) string { return id }, func(cx *core.Scope, item func() string, _ func() int) core.Node {
		id := core.Untracked(cx, item)
		name := func() string {
			if n := l.names.Get()[id]; n != "" {
				return n
			}
			return id
		}
		controls := []core.Node{}
		if l.mode != nil {
			controls = append(controls, ui.Select[string]{
				Options: options(ModeChinese, locales.ModeChinese(cx), ModeEnglish, locales.ModeEnglish(cx)),
				Value:   func() string { return l.mode(id) }, OnChange: func(m string) { l.setMode(id, m) },
				Label: l.modeLabel(core.Untracked(cx, name)), Disabled: l.p.busy, TestID: l.testID("mode-" + id),
				Style: core.Style{MinWidth: core.Pt(96)}})
		}
		controls = append(controls, ui.Button{Text: locales.Remove(cx), Variant: ui.ButtonSecondary, Size: ui.SizeSmall,
			Label: l.removeLabel(core.Untracked(cx, name)), Disabled: l.p.busy, TestID: l.testID("remove-" + id),
			OnPress: func() { l.remove(id) }})
		return core.Dynamic(func(cx *core.Scope) core.Node {
			n := name()
			status := func() string { return "" }
			if n != id {
				status = func() string { return id }
			}
			return row.Row{Title: n, Status: status, TestID: l.testID("app-" + id),
				Control: core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 6}, Children: controls}}
		})
	})
	nodes := []core.Node{core.View{TestID: l.testID("entries"), Children: []core.Node{entries}}}
	if l.canPick() {
		nodes = append(nodes, row.Row{Title: l.addTitle, Help: l.addHelp, TestID: l.testID("add"),
			Status: func() string {
				if full() {
					return locales.AppListFull(cx, strconv.Itoa(MaxAppRules))
				}
				return ""
			},
			Problem: l.warning.Get,
			Control: ui.Button{Text: l.pickLabel, Variant: ui.ButtonSecondary, TestID: l.testID("pick"),
				Disabled: func() bool { return l.p.busy() || full() || l.picking.Get() },
				OnPress:  func() { l.pick(cx) }}})
	} else {
		field := ui.Input{Value: l.draft.Get, Placeholder: l.typedExample, Label: l.typedLabel, Disabled: l.p.busy,
			NoAutoCorrect: true, AutoCapitalize: core.AutoCapitalizeNone, MaxLength: 256, TestID: l.testID("typed"),
			Style:    core.Style{FlexGrow: 1, MinWidth: core.Pt(160)},
			OnChange: func(s string) { l.draft.Set(s); l.warning.Set("") },
			OnSubmit: func(string) { l.addTyped(cx) }}
		nodes = append(nodes, row.Row{Title: l.addTitle, TestID: l.testID("add"), Problem: l.warning.Get,
			Control: core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 6}, Children: []core.Node{
				field,
				ui.Button{Text: locales.Add(cx), Variant: ui.ButtonSecondary, TestID: l.testID("add-button"),
					Disabled: func() bool { return l.p.busy() || full() }, OnPress: func() { l.addTyped(cx) }},
			}}})
	}
	return nodes
}

// lookUpNames asks the core for the names of the listed applications it has no name for yet, again whenever the list gains one. An identifier the core finds no application for is remembered as itself, so a change of mode does not look it up again.
func (l *appList) lookUpNames(cx *core.Scope) {
	cx.Effect(func() {
		ids := l.ids()
		known := l.names.GetUntracked()
		var unnamed []string
		for _, id := range ids {
			if _, ok := known[id]; !ok {
				unnamed = append(unnamed, id)
			}
		}
		if len(unnamed) == 0 {
			return
		}
		client := l.p.client
		rust.Do(cx, func(ctx context.Context) error {
			var out struct {
				Names map[string]string `json:"names"`
			}
			err := client.Call(ctx, MethodApplicationNames, map[string]any{"bundle_identifiers": unnamed}, &out)
			cx.Post(func() {
				next := make(map[string]string, len(l.names.GetUntracked())+len(unnamed))
				for k, v := range l.names.GetUntracked() {
					next[k] = v
				}
				for _, id := range unnamed {
					if _, ok := next[id]; ok {
						continue
					}
					if n := out.Names[id]; err == nil && n != "" {
						next[id] = n
					} else {
						next[id] = id
					}
				}
				l.names.Set(next)
			})
			return nil
		}, nil)
	})
}

// addID adds the identifier raw normalizes to and reports whether it was added; a problem shows as the warning.
func (l *appList) addID(cx *core.Scope, raw string) (string, bool) {
	id := NormalizeAppID(raw, l.p.platform)
	if problem := AppIDProblem(id, core.Untracked(cx, l.ids), l.p.platform); problem != "" {
		l.warning.Set(problemText(cx, problem, l.p.platform))
		return id, false
	}
	l.warning.Set("")
	l.add(id)
	return id, true
}

func (l *appList) addTyped(cx *core.Scope) {
	if _, ok := l.addID(cx, l.draft.GetUntracked()); ok {
		l.draft.Set("")
	}
}

// pick shows the system's file picker for an application and adds the one picked. macOS asks the core for the bundle's identifier and name (macos.application_info), since the settings process may not call AppKit's own application picker off the main thread; Windows reads the executable's name itself.
func (l *appList) pick(cx *core.Scope) {
	if l.picking.GetUntracked() || len(core.Untracked(cx, l.ids)) >= MaxAppRules {
		return
	}
	l.warning.Set("")
	l.picking.Set(true)
	types := []string{".app"}
	if l.p.windows() {
		types = []string{".exe"}
	}
	fail := func(code string) {
		l.picking.Set(false)
		if code == errNotApplication {
			l.warning.Set(locales.AppNotApplication(cx, l.listName()))
		} else {
			l.warning.Set(locales.AppPickFailed(cx))
		}
	}
	added := func(app pickedApp) {
		l.picking.Set(false)
		if id, ok := l.addID(cx, app.ID); ok {
			name := app.Name
			if name == "" {
				name = id
			}
			next := map[string]string{id: name}
			for k, v := range l.names.GetUntracked() {
				if k != id {
					next[k] = v
				}
			}
			l.names.Set(next)
		}
	}
	cx.PickFiles(core.PickFilesOptions{Types: types}, func(files []core.File, err error) {
		switch {
		case err != nil:
			fail("")
			return
		case len(files) == 0 || files[0].Path == "":
			l.picking.Set(false)
			return
		}
		path := files[0].Path
		if l.p.windows() {
			app, ok := windowsApplication(path)
			if !ok {
				fail(errNotApplication)
				return
			}
			added(app)
			return
		}
		client := l.p.client
		if client == nil || !client.Has(MethodApplicationInfo) {
			fail("")
			return
		}
		rust.Do(cx, func(ctx context.Context) error {
			var info struct {
				BundleIdentifier string `json:"bundle_identifier"`
				DisplayName      string `json:"display_name"`
			}
			err := client.Call(ctx, MethodApplicationInfo, map[string]string{"path": path}, &info)
			cx.Post(func() {
				switch {
				case rust.IsCode(err, errNotApplication):
					fail(errNotApplication)
				case err != nil:
					fail("")
				default:
					added(pickedApp{ID: info.BundleIdentifier, Name: info.DisplayName})
				}
			})
			return nil
		}, nil)
	})
}

// windowsApplication is the rule a picked executable makes: its file name as the identifier and its stem as the name, as the Tauri picked_windows_application read it.
func windowsApplication(path string) (pickedApp, bool) {
	name := path[max(strings.LastIndex(path, `\`), strings.LastIndex(path, "/"))+1:]
	if name == "" || !strings.HasSuffix(strings.ToLower(name), ".exe") {
		return pickedApp{}, false
	}
	return pickedApp{ID: name, Name: strings.TrimSuffix(name, filepath.Ext(name))}, true
}
