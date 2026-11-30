package svc

import (
	"errors"
	"slices"

	"msime/core/base/sjson"
	"msime/core/prefs"
	"msime/core/skin/catalog"
	"msime/core/theme"
)

type themePackageEntry struct {
	_                   sjson.DenyUnknownFields
	ID                  *string                     `json:"id"`
	Title               *string                     `json:"title"`
	Base                *string                     `json:"base"`
	Layouts             *[]prefs.CandidateLayout    `json:"layouts"`
	Candidate           themePackageCandidates      `json:"candidate"`
	ResolvedLayout      *catalog.ResolvedSkinLayout `json:"resolvedLayout"`
	DecorationTopDip    any                         `json:"decoration_top_dip"`
	DecorationWidthDip  any                         `json:"decoration_width_dip"`
	DecorationImage     any                         `json:"decoration_image"`
	DecorationAlign     any                         `json:"decoration_align"`
	CornerRadiusDip     any                         `json:"corner_radius_dip"`
	ItemCornerRadiusDip any                         `json:"item_corner_radius_dip"`
	BackgroundImage     any                         `json:"background_image"`
	BackgroundFit       any                         `json:"background_fit"`
	BackgroundOpacity   any                         `json:"background_opacity"`
	Toolbar             any                         `json:"toolbar"`
}

type themePackageCandidates struct {
	_     sjson.DenyUnknownFields
	Light *themePackagePalette `json:"light"`
	Dark  *themePackagePalette `json:"dark"`
}

type themePackagePalette struct {
	_               sjson.DenyUnknownFields
	Surface         *string `json:"surface"`
	Border          *string `json:"border"`
	Text            *string `json:"text"`
	Number          *string `json:"number"`
	Accent          *string `json:"accent"`
	Selected        *string `json:"selected"`
	SelectedText    *string `json:"selected_text"`
	SelectedNumber  *string `json:"selected_number"`
	Hover           *string `json:"hover"`
	Translation     *string `json:"translation"`
	ShowSelectedBar *bool   `json:"show_selected_bar"`
}

type resolvedThemePackage struct {
	ID             string
	Base           theme.GlobalTheme
	Layouts        []prefs.CandidateLayout
	Light          *themePackagePalette
	Dark           *themePackagePalette
	ResolvedLayout *catalog.ResolvedSkinLayout
}

func parseThemePackage(raw []byte) (*resolvedThemePackage, error) {
	var entry themePackageEntry
	if err := sjson.Unmarshal(raw, &entry); err != nil || entry.ID == nil || entry.Title == nil || entry.Base == nil || entry.Layouts == nil {
		return nil, errors.New("invalid candidate skin catalog entry")
	}
	if !themeExternalSkinID(*entry.ID) || *entry.Title == "" {
		return nil, errors.New("invalid candidate skin catalog entry")
	}
	base, ok := theme.FromID(*entry.Base)
	if !ok || !base.IsBase() {
		return nil, errors.New("invalid candidate skin catalog entry")
	}
	for _, layout := range *entry.Layouts {
		if layout != prefs.CandidateLayoutHorizontal && layout != prefs.CandidateLayoutVertical {
			return nil, errors.New("invalid candidate skin catalog entry")
		}
	}
	return &resolvedThemePackage{ID: *entry.ID, Base: base, Layouts: slices.Clone(*entry.Layouts), Light: entry.Candidate.Light, Dark: entry.Candidate.Dark, ResolvedLayout: entry.ResolvedLayout}, nil
}

func themePackageFromSummary(summary *catalog.SkinSummary, canvasPanelDrawn bool) *resolvedThemePackage {
	if summary == nil {
		return nil
	}
	colors := summary.Candidate
	if canvasPanelDrawn && summary.PanelCandidate != nil {
		colors = *summary.PanelCandidate
	}
	toPalette := func(value catalog.CandidatePalette) *themePackagePalette {
		return &themePackagePalette{
			Surface: value.Surface, Border: value.Border, Text: value.Text, Number: value.Number,
			Accent: value.Accent, Selected: value.Selected, SelectedText: value.SelectedText,
			SelectedNumber: value.SelectedNumber, Hover: value.Hover, Translation: value.Translation,
			ShowSelectedBar: value.ShowSelectedBar,
		}
	}
	layouts := make([]prefs.CandidateLayout, 0, len(summary.Layouts))
	for _, layout := range summary.Layouts {
		switch layout {
		case "horizontal":
			layouts = append(layouts, prefs.CandidateLayoutHorizontal)
		case "vertical":
			layouts = append(layouts, prefs.CandidateLayoutVertical)
		}
	}
	var light, dark *themePackagePalette
	if slices.Contains(summary.Themes, "light") {
		light = toPalette(colors.Light)
	}
	if slices.Contains(summary.Themes, "dark") {
		dark = toPalette(colors.Dark)
	}
	return &resolvedThemePackage{ID: summary.ID, Base: summary.Base, Layouts: layouts, Light: light, Dark: dark, ResolvedLayout: summary.ResolvedLayout}
}

func themeExternalSkinID(id string) bool {
	if !theme.IsSelectableID(id) || id == "native" || id == "default" {
		return false
	}
	for _, reserved := range []string{"fluent", "wechat", "wechat_scroll", "graphite", "willow_green", "autumn_osmanthus", "microsoft", "canvas"} {
		if id == reserved {
			return false
		}
	}
	return true
}

func packagePaletteFor(pkg *resolvedThemePackage, dark bool) *themePackagePalette {
	if dark {
		return pkg.Dark
	}
	return pkg.Light
}
