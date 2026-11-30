// Package colorrow is a settings row with a color well, for colors the preferences keep as #RRGGBB strings.
package colorrow

import (
	"fmt"
	"strings"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"

	"msime/settings-nsgo/internal/widgets/row"
)

// Row edits an opaque color.
type Row struct {
	Title string
	Help  []string
	// Value is the color as #RRGGBB, "" when unset; Default is what an unset color shows as.
	Value    func() string
	Default  string
	OnChange func(hex string)
	Disabled func() bool
	TestID   string
}

// ParseHex reads #RRGGBB (or RRGGBB), reporting false for anything else.
func ParseHex(s string) (core.Color, bool) {
	s = strings.TrimPrefix(strings.TrimSpace(s), "#")
	if len(s) != 6 {
		return 0, false
	}
	var v uint32
	if _, err := fmt.Sscanf(s, "%06x", &v); err != nil {
		return 0, false
	}
	return core.RGB(v), true
}

// FormatHex writes c as #RRGGBB, dropping alpha.
func FormatHex(c core.Color) string {
	r, g, b, _ := c.Components()
	return fmt.Sprintf("#%02X%02X%02X", int(r*255+0.5), int(g*255+0.5), int(b*255+0.5))
}

// Render implements core.Node. The current hex stays visible as the row's status.
func (r Row) Render(*core.Scope) core.Node {
	current := func() string {
		if v := r.Value(); v != "" {
			return strings.ToUpper(v)
		}
		return strings.ToUpper(r.Default)
	}
	color := func() core.Color {
		c, _ := ParseHex(current())
		return c
	}
	well := ui.ColorWell{Value: color, Picker: ui.ColorPicker{NoAlpha: true}, Label: r.Title,
		OnChange: func(c core.Color) {
			if r.OnChange != nil {
				r.OnChange(FormatHex(c))
			}
		}}
	if r.TestID != "" {
		well.TestID = r.TestID + "-well"
	}
	return row.Row{Title: r.Title, Help: r.Help, Status: current, Disabled: r.Disabled, TestID: r.TestID, Control: well}
}
