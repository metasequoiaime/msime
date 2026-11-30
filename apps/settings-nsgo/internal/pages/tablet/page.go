// Package tablet is the 平板 settings page (route settings:tablet), a sub-page of 屏幕键盘 on iOS: the iPad group of the iOS keyboard page (KeyboardLayoutSettingsView's tabletGroup) as far as the shared preferences hold it. 组字时 Tab 打开全部候选 is the shared navigation.tab and 大屏单手时侧边显示数字键盘 the shared touch_one_handed_side_panel; 数字行与 Tab 键 and 横屏分离式键盘 live only in the device's App Group, which Rust cannot reach, so the page leads to the host's own keyboard page for them.
package tablet

import (
	"strings"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"

	"msime/settings-nsgo/internal/caps"
	"msime/settings-nsgo/internal/legacy"
	"msime/settings-nsgo/internal/pages/screenkeyboard"
	"msime/settings-nsgo/internal/pages/tablet/locales"
	"msime/settings-nsgo/internal/platform"
	"msime/settings-nsgo/internal/prefs"
	"msime/settings-nsgo/internal/shell"
	"msime/settings-nsgo/internal/widgets/row"
	"msime/settings-nsgo/internal/widgets/switchrow"
)

// ID is the page's route id.
const ID = "tablet"

// KeyTab is the shared preference saying whether Tab opens the whole candidate panel while composing on the full-size iPad keyboard (Windows' paging_tab), on by default.
const KeyTab = "navigation.tab"

func init() {
	shell.Register(shell.Page{ID: ID, Title: locales.Title, Icon: lucide.Tablet, New: New,
		Keywords: func(cx *core.Scope) []string { return strings.Fields(locales.Keywords(cx)) }})
}

// New builds the page.
func New(cx *core.Scope) core.Node {
	st := prefs.Use(cx)
	c := caps.Use(cx)
	var rows []core.Node
	if st != nil {
		notReady := func() bool { return st.State() != prefs.Ready }
		rows = append(rows,
			switchrow.Row{Title: locales.TabCandidates(cx), Help: []string{locales.TabCandidatesHelp(cx)}, TestID: "tab-candidates",
				Checked: prefs.Bool(st, KeyTab, true), Disabled: notReady, OnChange: func(v bool) { st.Set(KeyTab, v) }},
			screenkeyboard.OneHandedRow(cx, st))
	}
	if c.Can(platform.CanOpenLegacy) {
		problem := core.NewSignal(cx, "")
		rows = append(rows, row.Row{Title: locales.DeviceSettings(cx), Help: []string{locales.DeviceSettingsHelp(cx)}, Problem: problem.Get, TestID: "device-settings",
			Control: ui.Button{Text: locales.OpenPage(cx), Variant: ui.ButtonSecondary, TestID: "device-settings-open",
				OnPress: func() {
					problem.Set("")
					legacy.Open(cx, legacy.Route(screenkeyboard.ID), func(err error) {
						if err != nil {
							problem.Set(locales.DeviceSettingsFailed(cx, err.Error()))
						}
					})
				}}})
	}
	return core.View{TestID: "tablet", Style: core.Style{Gap: 20}, Children: []core.Node{
		row.Group{Title: locales.GroupTablet(cx), TestID: "tablet-group", Rows: rows,
			Help: []string{locales.TabletHelpFullKeys(cx), locales.TabletHelpSplit(cx), locales.TabletHelpOneHanded(cx), locales.TabletHelpHardware(cx)}},
	}}
}
