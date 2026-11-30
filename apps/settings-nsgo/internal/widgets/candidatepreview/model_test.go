package candidatepreview

import (
	"testing"

	"github.com/nsgo-dev/nsgo/core"
)

func themes() Themes {
	return Themes{Default: ThemeSystem, Themes: []ThemeEntry{
		{ID: "system"}, {ID: "native", Platforms: []string{"ios"}}, {ID: "shuishan", Appearance: "dark"}, {ID: "light", Appearance: "light"},
		{ID: "paper", Appearance: "light"}, {ID: "night", Appearance: "dark"}, {ID: "ink", Appearance: "dark"}, {ID: "custom"},
	}}
}

func slots(known map[string]string) SlotOf {
	return func(id string) (string, bool) {
		s, ok := known[id]
		return s, ok
	}
}

func TestOfferedListsHostOnlyThemesOnTheirHosts(t *testing.T) {
	th := themes()
	if n := len(th.Offered("macos")); n != 7 {
		t.Errorf("macOS offers %d themes", n)
	}
	if n := len(th.Offered("ios")); n != 8 {
		t.Errorf("iOS offers %d themes", n)
	}
	if th.Entry("nonsense").ID != "system" {
		t.Error("an unknown theme does not read as system")
	}
}

func TestApplySkinUsesTheSlotOfTheBase(t *testing.T) {
	th := themes()
	none := slots(nil)
	dark := th.ApplySkin(map[string]any{"keyboard": "kept"}, "dusk", "night", none)
	if dark[CustomCandidateSkinDk] != "dusk" || dark[CustomBase] != "night" || dark[CustomCandidateSkin] != nil || dark["keyboard"] != "kept" {
		t.Errorf("dark skin: %v", dark)
	}
	both := th.ApplySkin(nil, "sample", "system", none)
	if both[CustomCandidateSkin] != "sample" || both[CustomCandidateSkinDk] != "sample" {
		t.Errorf("system skin: %v", both)
	}
	// An older document kept its only dark skin in candidate_skin: a light skin moves it to the dark slot rather than losing it.
	moved := th.ApplySkin(map[string]any{CustomCandidateSkin: "dusk"}, "paperlike", "light", slots(map[string]string{"dusk": "dark"}))
	if moved[CustomCandidateSkin] != "paperlike" || moved[CustomCandidateSkinDk] != "dusk" {
		t.Errorf("light over an old dark skin: %v", moved)
	}
	// A package this device does not have is overwritten, never moved into the dark slot.
	unknown := th.ApplySkin(map[string]any{CustomCandidateSkin: "elsewhere"}, "paperlike", "light", none)
	if unknown[CustomCandidateSkinDk] != nil {
		t.Errorf("an unknown skin moved: %v", unknown)
	}
	// A new dark skin replaces a dark one an old document kept in the light slot.
	replaced := th.ApplySkin(map[string]any{CustomCandidateSkin: "old-dark"}, "dusk", "night", slots(map[string]string{"old-dark": "dark"}))
	if replaced[CustomCandidateSkin] != nil || replaced[CustomCandidateSkinDk] != "dusk" {
		t.Errorf("replacing an old dark skin: %v", replaced)
	}
}

func TestRemoveSkinClearsItsSlotsAndTheBaseWithTheLast(t *testing.T) {
	custom := map[string]any{CustomBase: "night", CustomCandidateSkin: "paperlike", CustomCandidateSkinDk: "dusk"}
	one := RemoveSkin(custom, "dusk")
	if one[CustomCandidateSkinDk] != nil || one[CustomCandidateSkin] != "paperlike" || one[CustomBase] != "night" {
		t.Errorf("removing one of two: %v", one)
	}
	last := RemoveSkin(one, "paperlike")
	if last[CustomBase] != ThemeSystem {
		t.Errorf("removing the last kept base %v", last[CustomBase])
	}
	if custom[CustomCandidateSkinDk] != "dusk" {
		t.Error("RemoveSkin changed its argument")
	}
	if same := RemoveSkin(custom, "absent"); same[CustomCandidateSkin] != "paperlike" {
		t.Errorf("removing an absent skin: %v", same)
	}
}

func TestUpdateColorSelectsTheCustomThemeOverTheThemeOnScreen(t *testing.T) {
	u := UpdateColor("night", map[string]any{CustomCandidateSkin: "sample", CustomBase: "paper"}, "text", "#AABBCC")
	colors, _ := u.Custom[CustomCandidateColors].(map[string]any)
	if u.GlobalTheme != ThemeCustom || u.Custom[CustomBase] != "night" || u.Custom[CustomCandidateSkin] != nil || colors["text"] != "#aabbcc" {
		t.Errorf("from night: %+v", u)
	}
	native := UpdateColor("native", nil, "text", "#AABBCC")
	if native.Custom[CustomBase] != ThemeSystem {
		t.Errorf("native base %v", native.Custom[CustomBase])
	}
	kept := UpdateColor(ThemeCustom, map[string]any{CustomCandidateSkin: "sample", CustomBase: "paper"}, "accent", "#010203")
	if kept.Custom[CustomCandidateSkin] != "sample" || kept.Custom[CustomBase] != "paper" {
		t.Errorf("a custom theme lost its skin or base: %+v", kept)
	}
	cleared := UpdateColor("light", map[string]any{CustomCandidateColors: map[string]any{"text": "#000000"}}, "text", "")
	if cleared.GlobalTheme != "light" {
		t.Errorf("clearing selected %q", cleared.GlobalTheme)
	}
	if c, _ := cleared.Custom[CustomCandidateColors].(map[string]any); c["text"] != nil {
		t.Errorf("cleared colours %v", c)
	}
}

func TestSelectSaysWhatEachModeDraws(t *testing.T) {
	th := themes()
	pk := []Package{{ID: "dusk", Name: "暮色", Base: "night"}, {ID: "sample", Name: "样例", Base: "system"}}
	s := th.Select(ThemeCustom, map[string]any{CustomCandidateSkin: "dusk"}, pk, false)
	// A dark skin in the light slot is drawn in neither mode's light, but the dark mode falls back to it.
	if !s.Configured || s.Light != "" || s.Dark != "暮色" || s.Shown != "dusk" {
		t.Errorf("selection %+v", s)
	}
	gone := th.Select(ThemeCustom, map[string]any{CustomCandidateSkin: "missing"}, pk, false)
	if gone.Light != "missing" || gone.Shown != "" {
		t.Errorf("a missing skin %+v", gone)
	}
	if off := th.Select("light", map[string]any{CustomCandidateSkin: "dusk"}, pk, false); off.Configured || len(off.InUse) != 0 {
		t.Errorf("a non-custom theme uses skins: %+v", off)
	}
}

func TestFillCompletesAPaletteWithTheHostsColours(t *testing.T) {
	surface, bar := "#10203040", false
	c := Fill(&Palette{Surface: &surface, ShowSelectedBar: &bar}, true)
	if c.Surface != core.RGBA(0x102030, float32(0x40)/255) || c.Text != hostDark.text || c.SelectedBar {
		t.Errorf("filled %+v", c)
	}
	if Fill(nil, false).Surface != hostLight.surface {
		t.Error("the host's light surface is not the default")
	}
	if _, ok := ParseColor("rgb(1,2,3)"); ok {
		t.Error("a CSS function parsed as a colour")
	}
}

func TestPackageGeometry(t *testing.T) {
	deco := "images/deco.png"
	p := Package{DecorationTopDip: 20, DecorationWidthDip: 60, DecorationImage: &deco, Layouts: []string{"vertical"}, Themes: []string{"dark"}}
	if p.DecorationPath() != deco || !p.Supports("vertical", "dark") || p.Supports("horizontal", "dark") {
		t.Errorf("package %+v", p)
	}
	p.DecorationTopDip = 600
	if p.DecorationPath() != "" {
		t.Error("an out-of-range band is drawn")
	}
	if e := edges([]float64{1, 2}, 500); e == nil || *e != (Edges{1, 2, 1, 2}) {
		t.Errorf("two-value edges %v", e)
	}
	if edges([]float64{1, 2, 3}, 500) != nil || edges([]float64{600}, 500) != nil {
		t.Error("invalid edges read")
	}
}

func TestNineSliceDrawsEachPieceOnce(t *testing.T) {
	p := Panel{Image: core.ImageSource{Data: []byte{1}}, Pixels: core.Size{Width: 30, Height: 30}, Slice: Edges{10, 10, 10, 10}, Width: Edges{8, 8, 8, 8}, Fill: true}
	d := &core.Drawing{}
	drawNineSlice(d, p, core.Size{Width: 100, Height: 50})
	if len(d.Ops) != 9 {
		t.Fatalf("%d pieces drawn with the centre filled", len(d.Ops))
	}
	p.Fill = false
	d = &core.Drawing{}
	drawNineSlice(d, p, core.Size{Width: 100, Height: 50})
	if len(d.Ops) != 8 {
		t.Fatalf("%d pieces drawn without the centre", len(d.Ops))
	}
	// Edges wider than the box shrink together to fit it, leaving no room between them: only the corners are drawn.
	d = &core.Drawing{}
	p.Width = Edges{40, 40, 40, 40}
	drawNineSlice(d, p, core.Size{Width: 60, Height: 60})
	if len(d.Ops) != 4 {
		t.Errorf("%d pieces with oversize edges", len(d.Ops))
	}
}
