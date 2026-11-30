package candidatepreview

import (
	"strconv"
	"strings"

	"github.com/nsgo-dev/nsgo/core"
)

// ParseColor reads #RRGGBB or #RRGGBBAA, the forms resolve_theme answers with, reporting false for anything else.
func ParseColor(s string) (core.Color, bool) {
	hex := strings.TrimPrefix(strings.TrimSpace(s), "#")
	if len(hex) != 6 && len(hex) != 8 {
		return 0, false
	}
	v, err := strconv.ParseUint(hex, 16, 32)
	if err != nil {
		return 0, false
	}
	if len(hex) == 6 {
		return core.RGB(uint32(v)), true
	}
	return core.RGBA(uint32(v>>8), float32(v&0xff)/255), true
}

// hostColors are the colours a host draws for the slots a palette leaves to it: the defaults the colour pickers of the 主题 page show for an unset slot, which match the platform candidate windows' own.
type hostColors struct {
	surface, border, text, number, accent, selected, hover core.Color
}

var (
	hostLight = hostColors{
		surface: core.RGB(0xFFFFFF), border: core.RGB(0xDEDEDE), text: core.RGB(0x1A1A1A), number: core.RGB(0x5F6368),
		accent: core.RGB(0x1A73E8), selected: core.RGB(0xE8E8E8), hover: core.RGB(0xECECEC),
	}
	hostDark = hostColors{
		surface: core.RGB(0x202020), border: core.RGB(0x303030), text: core.RGB(0xE9E8E8), number: core.RGB(0xBDC1C6),
		accent: core.RGB(0x8AB4F8), selected: core.RGB(0x3E3E3E), hover: core.RGB(0x414141),
	}
)

// Colors are a palette with the host's colours in its unset slots: what a preview paints.
type Colors struct {
	Surface, Border, Text, Number, Secondary, Accent, Selected, SelectedText, SelectedNumber, Hover core.Color
	// SelectedBar draws the accent bar beside the selected candidate.
	SelectedBar bool
}

// Fill completes p with the host's colours for the dark or light mode.
func Fill(p *Palette, dark bool) Colors {
	h := hostLight
	if dark {
		h = hostDark
	}
	if p == nil {
		p = &Palette{}
	}
	pick := func(s *string, def core.Color) core.Color {
		if s != nil {
			if c, ok := ParseColor(*s); ok {
				return c
			}
		}
		return def
	}
	c := Colors{
		Surface: pick(p.Surface, h.surface),
		Border:  pick(p.Border, h.border),
		Text:    pick(p.Text, h.text),
		Number:  pick(p.Number, h.number),
		Accent:  pick(p.Accent, h.accent),
		Hover:   pick(p.Hover, h.hover),
	}
	c.Secondary = pick(p.Secondary, c.Number)
	c.Selected = pick(p.Selected, h.selected)
	c.SelectedText = pick(p.SelectedText, c.Text)
	c.SelectedNumber = pick(p.SelectedNumber, c.Number)
	c.SelectedBar = p.ShowSelectedBar == nil || *p.ShowSelectedBar
	return c
}
