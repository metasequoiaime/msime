// Package theme gives the settings app msime's look on top of NSGo's ui theme: the brand green as the accent in both appearances.
package theme

import (
	"github.com/nsgo-dev/nsgo/core"
)

// The brand accent, as packages/ui/src/theme/platform-tokens.ts's brand pair: #2C7A4B in light, #5FBF84 in dark.
var (
	accentLight = core.RGB(0x2C7A4B)
	accentDark  = core.RGB(0x5FBF84)
)

// New returns the app's theme: NSGo's default with msime's accent.
func New() *core.Theme {
	t := core.DefaultTheme().Clone()
	t.Light.Accent = accentLight
	t.Light.AccentHover = core.RGB(0x266B42)
	t.Light.AccentPressed = core.RGB(0x205C38)
	t.Light.AccentText = core.RGB(0xFFFFFF)
	t.Light.Focus = core.RGBA(0x2C7A4B, 0.5)
	t.Dark.Accent = accentDark
	t.Dark.AccentHover = core.RGB(0x72C994)
	t.Dark.AccentPressed = core.RGB(0x4FA872)
	t.Dark.AccentText = core.RGB(0x0B1F13)
	t.Dark.Focus = core.RGBA(0x5FBF84, 0.5)
	return t
}

// Apply sets the app's theme on cx, the root scope.
func Apply(cx *core.Scope) { cx.SetTheme(New()) }
