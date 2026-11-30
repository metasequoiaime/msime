package catalog

import (
	_ "embed"
	"encoding/json"
	"fmt"
)

// factoryLooksJSON 保存 Windows 内置外观和画布的缺省配色，移植自 catalog/windows_looks.rs。
//
//go:embed factory-looks.json
var factoryLooksJSON []byte

type factoryLook struct {
	CornerRadiusDip *float64        `json:"cornerRadiusDip"`
	Candidate       CandidateColors `json:"candidate"`
	Toolbar         SkinToolbar     `json:"toolbar"`
}

var factoryLooks = loadFactoryLooks()

func loadFactoryLooks() map[string]factoryLook {
	var looks map[string]factoryLook
	if err := json.Unmarshal(factoryLooksJSON, &looks); err != nil {
		panic(fmt.Sprintf("invalid embedded factory skin looks: %v", err))
	}
	return looks
}

func applyFactoryLook(base string, summary *SkinSummary) {
	look, ok := factoryLooks[base]
	if !ok {
		return
	}
	if summary.CornerRadiusDip == nil {
		summary.CornerRadiusDip = cloneFloat(look.CornerRadiusDip)
	}
	if summary.Toolbar.CornerRadiusDip == nil {
		summary.Toolbar.CornerRadiusDip = cloneFloat(look.Toolbar.CornerRadiusDip)
	}
	if summary.Canvas && summary.BorderImage != nil {
		panel := summary.Candidate
		panel.Dark.Menu = copyLookMenu(panel.Dark.Menu)
		panel.Light.Menu = copyLookMenu(panel.Light.Menu)
		inheritCandidateLook(&panel.Dark, look.Candidate.Dark)
		inheritCandidateLook(&panel.Light, look.Candidate.Light)
		summary.PanelCandidate = &panel
		summary.Candidate.Dark = CandidatePalette{Accent: summary.Candidate.Dark.Accent, Menu: summary.Candidate.Dark.Menu}
		summary.Candidate.Light = CandidatePalette{Accent: summary.Candidate.Light.Accent, Menu: summary.Candidate.Light.Menu}
	}
	inheritCandidateLook(&summary.Candidate.Dark, look.Candidate.Dark)
	inheritCandidateLook(&summary.Candidate.Light, look.Candidate.Light)
	inheritToolbarLook(&summary.Toolbar.Dark, look.Toolbar.Dark)
	inheritToolbarLook(&summary.Toolbar.Light, look.Toolbar.Light)
}

func copyLookMenu(menu *CandidateMenuPalette) *CandidateMenuPalette {
	if menu == nil {
		return nil
	}
	copy := *menu
	return &copy
}

func inheritCandidateLook(value *CandidatePalette, defaults CandidatePalette) {
	inheritLookColor(&value.Surface, defaults.Surface)
	inheritLookColor(&value.Border, defaults.Border)
	inheritLookColor(&value.Text, defaults.Text)
	inheritLookColor(&value.Number, defaults.Number)
	inheritLookColor(&value.Accent, defaults.Accent)
	inheritLookColor(&value.Selected, defaults.Selected)
	inheritLookColor(&value.Hover, defaults.Hover)
	inheritLookColor(&value.SelectedText, defaults.SelectedText)
	inheritLookColor(&value.CandidateText, defaults.CandidateText)
	inheritLookColor(&value.PreeditText, defaults.PreeditText)
	inheritLookColor(&value.PreeditCaret, defaults.PreeditCaret)
	inheritLookColor(&value.SelectedNumber, defaults.SelectedNumber)
	inheritLookColor(&value.Translation, defaults.Translation)
	inheritLookColor(&value.SelectedTranslation, defaults.SelectedTranslation)
	if value.ShowSelectedBar == nil {
		value.ShowSelectedBar = cloneBool(defaults.ShowSelectedBar)
	}
	if defaults.Menu != nil {
		if value.Menu == nil {
			value.Menu = &CandidateMenuPalette{}
		}
		inheritLookColor(&value.Menu.Background, defaults.Menu.Background)
		inheritLookColor(&value.Menu.Border, defaults.Menu.Border)
		inheritLookColor(&value.Menu.Text, defaults.Menu.Text)
		inheritLookColor(&value.Menu.Hover, defaults.Menu.Hover)
	}
}

func inheritToolbarLook(value *ToolbarPalette, defaults ToolbarPalette) {
	inheritLookColor(&value.Background, defaults.Background)
	inheritLookColor(&value.Border, defaults.Border)
	inheritLookColor(&value.Handle, defaults.Handle)
	inheritLookColor(&value.Divider, defaults.Divider)
	inheritLookColor(&value.Icon, defaults.Icon)
	inheritLookColor(&value.Hover, defaults.Hover)
}

func inheritLookColor(value **string, defaultValue *string) {
	if defaultValue == nil {
		return
	}
	if *value != nil {
		if _, ok := NormalizedColor(**value); ok {
			return
		}
	}
	*value = cloneString(defaultValue)
}
