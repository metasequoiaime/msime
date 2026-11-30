// Package usagereporting is the 发送哪些内容 settings page (route settings:usage-reporting), opened from the 匿名使用统计 switch on the about page: what anonymous usage reporting sends, what each record holds and what it never holds, as packages/ui/src/settings/telemetry-section.tsx's UsageReportingDetails says it and PRIVACY.md's 匿名使用统计 section describes it. The reporting itself is client-services' telemetry.
package usagereporting

import (
	"strings"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"

	"msime/settings-nsgo/internal/pages/usagereporting/locales"
	"msime/settings-nsgo/internal/shell"
	"msime/settings-nsgo/internal/widgets/row"
)

// ID is the page's route id.
const ID = "usage-reporting"

// Endpoint is where anonymous usage records go, client-services telemetry's EVENTS_PATH.
const Endpoint = "https://api.msime.app/v1/telemetry/events"

func init() {
	shell.Register(shell.Page{ID: ID, Title: locales.Title, Icon: lucide.Send, New: New,
		Keywords: func(cx *core.Scope) []string { return strings.Fields(locales.Keywords(cx)) }})
}

// New builds the page.
func New(cx *core.Scope) core.Node {
	item := func(title string, help ...string) core.Node {
		return row.Row{Title: title, Help: help}
	}
	endpoint := row.Row{Title: locales.OtherEndpoint(cx), Status: func() string { return Endpoint }, TestID: "endpoint"}
	return core.View{TestID: "usage-reporting", Style: core.Style{Gap: 20}, Children: []core.Node{
		row.Group{Title: locales.SendGroup(cx), TestID: "send", Rows: []core.Node{
			item(locales.SendActive(cx)),
			item(locales.SendSession(cx)),
			item(locales.SendCrash(cx), locales.SendCrashHelp(cx)),
		}},
		row.Group{Title: locales.ContainsGroup(cx), TestID: "contains", Rows: []core.Node{
			item(locales.ContainsEvent(cx)),
			item(locales.ContainsInstall(cx)),
		}},
		row.Group{Title: locales.ExcludesGroup(cx), TestID: "excludes", Rows: []core.Node{
			item(locales.ExcludesInput(cx)),
			item(locales.ExcludesAccount(cx)),
		}},
		row.Group{Title: locales.OtherGroup(cx), TestID: "other", Rows: []core.Node{
			item(locales.OtherDefault(cx), locales.OtherDefaultHelp(cx)),
			item(locales.OtherRetry(cx), locales.OtherRetryHelp(cx)),
			item(locales.OtherOff(cx), locales.OtherOffHelp(cx)),
			endpoint,
		}},
	}}
}
