package appinfo

import (
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

// Button is a ui.Button whose text follows a getter (正在检查…, 已复制): ui.Button's text is fixed, so the button is rebuilt when the text changes. Handlers that outlive the press must bind their work to the page's scope, not to the button's.
type Button struct {
	Text     func() string
	Variant  ui.ButtonVariant
	Disabled func() bool
	OnPress  func()
	TestID   string
}

// Render implements core.Node.
func (b Button) Render(*core.Scope) core.Node {
	return core.Dynamic(func(*core.Scope) core.Node {
		return ui.Button{Text: b.Text(), Variant: b.Variant, Disabled: b.Disabled, OnPress: b.OnPress, TestID: b.TestID}
	})
}
