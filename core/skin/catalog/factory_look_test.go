package catalog

import "testing"

func TestLoadInheritsFactoryBaseLook(t *testing.T) {
	for _, tc := range []struct {
		base, darkSurface, lightText, toolbarHandle string
		corner, toolbarCorner                       float64
		selectedBar                                 bool
	}{
		{"wechat", "#151515", "#333333", "#07C160", 5, 8, false},
		{"wechat_scroll", "#1A1A1A", "#1F1F1F", "#07C160", 10, 8, false},
		{"graphite", "#1C1F23", "#586476", "#5F6B7A", 3, 4, false},
		{"willow_green", "#2D2F2E", "#343936", "#58B980", 9, 9, false},
		{"autumn_osmanthus", "#7D929F", "#1F3138", "#E6A817", 10, 10, false},
		{"microsoft", "#2C2C2C", "#1A1A1A", "#E183D9", 8, 8, true},
		{"canvas", "#202020", "#1A1A1A", "#6B69D6", 0, 8, true},
	} {
		t.Run(tc.base, func(t *testing.T) {
			got, err := loadWindowManifest(t, 2, tc.base, "")
			if err != nil {
				t.Fatalf("err=%v", err)
			}
			if got.Candidate.Dark.Surface == nil || *got.Candidate.Dark.Surface != tc.darkSurface ||
				got.Candidate.Light.Text == nil || *got.Candidate.Light.Text != tc.lightText ||
				got.Candidate.Light.ShowSelectedBar == nil || *got.Candidate.Light.ShowSelectedBar != tc.selectedBar ||
				got.Toolbar.Light.Handle == nil || *got.Toolbar.Light.Handle != tc.toolbarHandle ||
				got.Toolbar.CornerRadiusDip == nil || *got.Toolbar.CornerRadiusDip != tc.toolbarCorner {
				t.Fatalf("factory palettes = %#v / %#v", got.Candidate, got.Toolbar)
			}
			if tc.base == "canvas" {
				if got.CornerRadiusDip != nil {
					t.Fatalf("canvas set a candidate radius: %v", *got.CornerRadiusDip)
				}
			} else if got.CornerRadiusDip == nil || *got.CornerRadiusDip != tc.corner {
				t.Fatalf("candidate radius = %v, want %v", got.CornerRadiusDip, tc.corner)
			}
		})
	}
}

func TestLoadPreservesFactoryLookOverrides(t *testing.T) {
	got, err := loadWindowManifest(t, 2, "wechat_scroll", `
corner_radius_dip = 0
[candidate.dark]
surface = "unknown"
accent = "#ABCDEF"
show_selected_bar = true
[candidate.dark.menu]
text = "#123456"
[toolbar]
corner_radius_dip = 0
[toolbar.light]
handle = "#987654"
`)
	if err != nil {
		t.Fatalf("err=%v", err)
	}
	dark := got.Candidate.Dark
	if dark.Surface == nil || *dark.Surface != "#1A1A1A" || *dark.Accent != "#ABCDEF" || !*dark.ShowSelectedBar ||
		dark.Menu == nil || *dark.Menu.Text != "#123456" || *dark.Menu.Background != "#1F1F1F" ||
		*dark.PreeditCaret != "#07C160" || *got.Candidate.Light.Translation != "#0B6E99" ||
		*got.Toolbar.Light.Handle != "#987654" || *got.CornerRadiusDip != 0 || *got.Toolbar.CornerRadiusDip != 0 ||
		got.ResolvedLayout == nil || got.ResolvedLayout.CornerRadiusDip != 0 {
		t.Fatalf("factory overrides = %#v", got)
	}

	got, err = loadWindowManifest(t, 2, "fluent", "")
	if err != nil || got.Candidate.Dark.Surface != nil || got.CornerRadiusDip != nil {
		t.Fatalf("fluent package=%#v err=%v", got, err)
	}
}
