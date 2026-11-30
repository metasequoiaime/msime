package catalog

import "testing"

func TestLoadReadsCandidateOverlayWithPNGPreview(t *testing.T) {
	root := writeImageManifest(t, `
[candidate_window.decoration]
top_inset_dip = 24
width_dip = 60
candidate_overlay = true
candidate_overlay_index = 0
candidate_overlay_font_size_dip = 20.5
candidate_overlay_max_width_dip = 120
candidate_overlay_color = "rgba(10.5 20 30 .5)"
candidate_overlay_align_h = "right"
candidate_overlay_align_v = "bottom"
candidate_overlay_offset_x_dip = -2000
candidate_overlay_offset_y_dip = 2000
candidate_overlay_strip_badge = false
`, map[string][]byte{"preview.png": testSkinPNG(t, 32, 32)})
	summary, err := Load(root, "images")
	if err != nil {
		t.Fatalf("err=%v", err)
	}
	want := SkinDecorationCandidate{
		Index:          0,
		FontSizeDip:    20.5,
		MinFontSizeDip: 8,
		MaxWidthDip:    120,
		Color:          "rgba(10.5 20 30 .5)",
		ResolvedColor:  "#0B141E80",
		AlignH:         DecorationAlignRight,
		AlignV:         DecorationVerticalAlignBottom,
		OffsetXDip:     -2000,
		OffsetYDip:     2000,
		StripBadge:     false,
	}
	if summary.DecorationCandidate == nil || *summary.DecorationCandidate != want ||
		summary.DecorationImage == nil || *summary.DecorationImage != "preview.png" || summary.DecorationFrames != 1 {
		t.Fatalf("overlay = %#v, summary=%#v", summary.DecorationCandidate, summary)
	}
	hostCatalog, err := HostCandidateCatalog(&SkinCatalog{Packages: []SkinSummary{*summary}}, root, nil)
	if err != nil || hostCatalog["directory"] != root {
		t.Fatalf("host catalog=%#v err=%v", hostCatalog, err)
	}
}

func TestLoadValidatesCandidateOverlay(t *testing.T) {
	for _, tc := range []struct {
		field string
		want  string
	}{
		{"", "candidate overlay requires a decoration image and dimensions"},
		{"candidate_overlay_index = 101", "invalid candidate_overlay_index"},
		{"candidate_overlay_font_size_dip = 0", "invalid candidate overlay font size"},
		{"candidate_overlay_min_font_size_dip = 201", "invalid candidate_overlay_min_font_size_dip"},
		{"candidate_overlay_max_width_dip = 2001", "invalid candidate_overlay_max_width_dip"},
		{"candidate_overlay_color = 'bad;'", "invalid candidate_overlay_color"},
		{"candidate_overlay_align_h = 'top'", "invalid candidate_overlay_align_h"},
		{"candidate_overlay_align_v = false", "candidate_overlay_align_v must be a string"},
		{"candidate_overlay_offset_y_dip = -2001", "invalid candidate_overlay_offset_y_dip"},
		{"candidate_overlay_strip_badge = 0", "invalid candidate_overlay_strip_badge"},
	} {
		t.Run(tc.want, func(t *testing.T) {
			_, err := loadWindowManifest(t, 2, "system", `
[candidate_window.decoration]
top_inset_dip = 24
width_dip = 60
candidate_overlay = true
`+tc.field)
			if err == nil || err.Error() != tc.want {
				t.Fatalf("err=%v, want %q", err, tc.want)
			}
		})
	}
}

func TestResolveDecorationColorMatchesManifestSyntax(t *testing.T) {
	for input, want := range map[string]string{
		"":                     "#FFFFFFFF",
		"unknown-safe-color":   "#FFFFFFFF",
		"transparent":          "#00000000",
		"abc":                  "#AABBCCFF",
		"#1234":                "#11223344",
		"11223344":             "#11223344",
		"rgb(10,20,30)":        "#0A141EFF",
		"rgba(10.5 20 30 0.5)": "#0B141E80",
		"rgba(0 0 0 0)":        "#00000000",
		"rgb(300 -1 0)":        "#FF0000FF",
		"rgb(10 20)":           "#FFFFFFFF",
	} {
		if got := resolveDecorationColor(input); got != want {
			t.Errorf("resolveDecorationColor(%q)=%q, want %q", input, got, want)
		}
	}
}
