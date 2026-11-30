package about

import (
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"

	"msime/settings-nsgo/internal/caps"
	"msime/settings-nsgo/internal/pages/about/appinfo"
	"msime/settings-nsgo/internal/pages/about/locales"
	"msime/settings-nsgo/internal/pages/feedback"
	"msime/settings-nsgo/internal/prefs"
	"msime/settings-nsgo/internal/widgets/row"
)

// Entry is one line of 系统信息.
type Entry struct{ Label, Value string }

// SystemEntries are what 系统信息 lists and copies (system-info-section.tsx systemInfoEntries): the app version with the edition and release date, the system, kernel, desktop session, input method framework, device model, architecture and scheme. What the host cannot report is left out rather than written as unknown; nothing about the account, the input or any path.
func SystemEntries(cx *core.Scope, c caps.Caps, app appinfo.App, scheme string) []Entry {
	var notes []string
	if name := appinfo.EditionOf(c).DisplayName; name != "" {
		notes = append(notes, name)
	}
	if app.ReleaseDate != "" {
		notes = append(notes, locales.Released(cx, app.ReleaseDate))
	}
	version := ""
	if app.Version != "" {
		version = "v" + app.Version
		if len(notes) > 0 {
			version += "（" + strings.Join(notes, "，") + "）"
		}
	}
	system := appinfo.OSName(c.Platform)
	if v := c.String("os_version"); v != "" {
		system += " " + v
	}
	fields := []Entry{
		{locales.FieldVersion(cx), version},
		{locales.FieldSystem(cx), system},
		{locales.FieldKernel(cx), c.String("kernel_version")},
		{locales.FieldDesktop(cx), c.String("desktop_session")},
		{locales.FieldFramework(cx), c.String("input_method_framework")},
		{locales.FieldDevice(cx), c.String("device_model")},
		{locales.FieldArch(cx), c.String("arch")},
		{locales.FieldScheme(cx), scheme},
	}
	var out []Entry
	for _, f := range fields {
		if f.Value != "" {
			out = append(out, f)
		}
	}
	return out
}

// SystemText is what 复制 puts on the clipboard: a title line, then one 名称：值 line each, readable as pasted into a report.
func SystemText(cx *core.Scope, entries []Entry) string {
	lines := []string{locales.SystemTitle(cx)}
	for _, e := range entries {
		lines = append(lines, e.Label+"："+e.Value)
	}
	return strings.Join(lines, "\n")
}

// systemPanel is 系统信息: each entry, and a row that copies them all.
func systemPanel(cx *core.Scope, c caps.Caps) []core.Node {
	app := appinfo.UseApp(cx)
	store := prefs.Use(cx)
	scheme := func() string {
		if store == nil {
			return ""
		}
		return appinfo.SchemeTitle(prefs.String(store, "scheme", "")())
	}
	entries := func() []Entry { return SystemEntries(cx, c, app(), scheme()) }
	copied := core.NewSignal(cx, false)
	list := core.Dynamic(func(cx *core.Scope) core.Node {
		colors := ui.ColorsOf(cx)
		var rows []core.Node
		for i, e := range entries() {
			value := ui.Text(e.Value, 13, ui.Regular, colors.Muted)
			value.TestID = "system-value-" + string(rune('a'+i))
			rows = append(rows, row.Row{Title: e.Label, Control: value, TestID: "system-" + string(rune('a'+i))})
		}
		return core.View{Children: rows}
	})
	return []core.Node{row.Group{Title: locales.SystemGroup(cx), TestID: "system", Rows: []core.Node{
		list,
		row.Row{Title: locales.CopySystem(cx), Help: []string{locales.CopySystemHelp(cx)}, TestID: "copy-system",
			Control: appinfo.Button{Text: func() string {
				if copied.Get() {
					return locales.Copied(cx)
				}
				return locales.Copy(cx)
			}, Variant: ui.ButtonSecondary, TestID: "copy-system-button", OnPress: func() {
				cx.SetClipboard(SystemText(cx, core.Untracked(cx, entries)))
				feedback.Flash(cx, copied, 1600*time.Millisecond)
			}}},
	}}}
}
