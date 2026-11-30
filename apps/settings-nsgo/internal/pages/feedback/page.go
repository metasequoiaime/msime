// Package feedback is the 帮助与反馈 settings page (route settings:feedback), as packages/ui/src/settings/pages/feedback-page.tsx draws it. On desktops the page is a tab of 关于 (the shell routes settings:feedback there), whose content is Sections: the 帮助 row, a reproducible problem report copied or opened as a prefilled GitHub issue, and the channels. Phones keep a page of their own with the in-app report Android's feedback page sends through the account service (Form), the 帮助 row and the channels.
package feedback

import (
	"strings"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"

	"msime/settings-nsgo/internal/caps"
	"msime/settings-nsgo/internal/pages/feedback/locales"
	"msime/settings-nsgo/internal/shell"
)

// ID is the page's route id.
const ID = "feedback"

func init() {
	shell.Register(shell.Page{ID: ID, Title: locales.Title, Icon: lucide.LifeBuoy, New: New,
		Keywords: func(cx *core.Scope) []string { return strings.Fields(locales.Keywords(cx)) }})
}

// New builds the page for the host it runs in.
func New(cx *core.Scope) core.Node {
	var children []core.Node
	if caps.Use(cx).Mobile {
		children = append(Form(cx), HelpEntry(cx), ChannelsGroup(cx, true))
	} else {
		children = Sections(cx)
	}
	return core.View{TestID: "feedback", Style: core.Style{Gap: 20}, Children: children}
}
