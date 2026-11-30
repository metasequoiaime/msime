package hostsurface

import (
	"fmt"
	"strings"

	"msime/core/base/hostplatform"
	"msime/core/base/sjson"
)

// MaxRouteBytes is the longest route Parse accepts (host_surface.rs:15-17). Routes are embedded in command lines and environment variables, so they stay short and free of anything a shell or a line-framed channel would reinterpret.
const MaxRouteBytes = 64

// SettingsCategory is a page of the shared settings surface (host_surface.rs:991-1027). The zero value is no category: a bare settings route, Rust's Settings(None). The spellings of AsStr are the serde kebab-case names.
type SettingsCategory uint8

const (
	// SettingsAccount, SettingsChat and SettingsCommunity are the account page, the AI conversation and the community browser, pages of the same shared settings surface as the rest.
	SettingsAccount SettingsCategory = iota + 1
	SettingsChat
	SettingsCommunity
	SettingsAppearance
	SettingsInput
	// SettingsExpression is 标点与翻译.
	SettingsExpression
	SettingsTypingStatistics
	SettingsShortcuts
	SettingsDictionary
	// SettingsVocabulary is 背单词, next to the dictionary because both are word lists the user manages.
	SettingsVocabulary
	SettingsSkin
	SettingsScreenKeyboard
	SettingsHandwriting
	SettingsVoice
	// SettingsAI is AI 辅助, a page of the 工具 group and the parent of the AI conversation page.
	SettingsAI
	// SettingsMCP is the AI assistant connection page (MCP settings, skins, dictionary and diagnostics).
	SettingsMCP
	SettingsTools
	// SettingsPlugins is 插件: sound packs, background music, command tables and the @ name list.
	SettingsPlugins
	SettingsFloatingToolbar
	// SettingsDeveloper is 开发者选项, which holds the local MCP server.
	SettingsDeveloper
	SettingsHelp
	SettingsAbout
	SettingsFeedback
)

// hostsurfaceCategoryNames are the category identifiers the shared settings page renders, indexed by SettingsCategory (host_surface.rs:1029-1057).
var hostsurfaceCategoryNames = [...]string{
	SettingsAccount:          "account",
	SettingsChat:             "chat",
	SettingsCommunity:        "community",
	SettingsAppearance:       "appearance",
	SettingsInput:            "input",
	SettingsExpression:       "expression",
	SettingsTypingStatistics: "typing-statistics",
	SettingsShortcuts:        "shortcuts",
	SettingsDictionary:       "dictionary",
	SettingsVocabulary:       "vocabulary",
	SettingsSkin:             "skin",
	SettingsScreenKeyboard:   "screen-keyboard",
	SettingsHandwriting:      "handwriting",
	SettingsVoice:            "voice",
	SettingsAI:               "ai",
	SettingsMCP:              "mcp",
	SettingsTools:            "tools",
	SettingsPlugins:          "plugins",
	SettingsFloatingToolbar:  "floating-toolbar",
	SettingsDeveloper:        "developer",
	SettingsHelp:             "help",
	SettingsAbout:            "about",
	SettingsFeedback:         "feedback",
}

// AllSettingsCategories is SettingsCategory::ALL (host_surface.rs:1089-1113), in declaration order.
var AllSettingsCategories = [23]SettingsCategory{
	SettingsAccount, SettingsChat, SettingsCommunity, SettingsAppearance, SettingsInput, SettingsExpression, SettingsTypingStatistics, SettingsShortcuts, SettingsDictionary, SettingsVocabulary, SettingsSkin, SettingsScreenKeyboard, SettingsHandwriting, SettingsVoice, SettingsAI, SettingsMCP, SettingsTools, SettingsPlugins, SettingsFloatingToolbar, SettingsDeveloper, SettingsHelp, SettingsAbout, SettingsFeedback,
}

// AsStr is the identifier the shared settings page renders, also the serde name; empty for the zero value and for a value outside the enum.
func (c SettingsCategory) AsStr() string {
	if int(c) < len(hostsurfaceCategoryNames) {
		return hostsurfaceCategoryNames[c]
	}
	return ""
}

// String is AsStr.
func (c SettingsCategory) String() string { return c.AsStr() }

// ParseSettingsCategory reads a category identifier exactly as AsStr writes it (host_surface.rs:1059-1087): an empty value is RouteEmpty and anything else unknown is RouteUnknown.
func ParseSettingsCategory(value string) (SettingsCategory, error) {
	if value == "" {
		return 0, hostplatform.RouteEmpty
	}
	for _, category := range AllSettingsCategories {
		if hostsurfaceCategoryNames[category] == value {
			return category, nil
		}
	}
	return 0, hostplatform.RouteUnknown
}

// MarshalText writes the serde name; the zero value and values outside the enum have none and fail.
func (c SettingsCategory) MarshalText() ([]byte, error) {
	name := c.AsStr()
	if name == "" {
		return nil, fmt.Errorf("hostsurface: SettingsCategory %d has no name", uint8(c))
	}
	return []byte(name), nil
}

// UnmarshalText reads what serde's derived Deserialize reads from a string: exactly one of the names.
func (c *SettingsCategory) UnmarshalText(data []byte) error {
	category, err := ParseSettingsCategory(string(data))
	if err != nil {
		return fmt.Errorf("unknown variant `%s`", data)
	}
	*c = category
	return nil
}

// Surface names what a SurfaceRoute presents. The zero value is no surface; Parse never returns it.
type Surface uint8

const (
	// SurfaceSettings is the main settings window, optionally on one category.
	SurfaceSettings Surface = iota + 1
	SurfaceEmoji
	SurfaceKeyboard
	SurfaceHandwriting
	SurfaceVoice
	SurfaceClipboard
	SurfaceCloudClipboard
	SurfaceCloudDictionary
	// SurfaceVocabulary is the 背单词 review panel; settings:vocabulary is still the settings page that manages the word books.
	SurfaceVocabulary
)

// hostsurfaceSurfaceNames are the route heads and serde tags, indexed by Surface (host_surface.rs:1116-1130, 1155-1168).
var hostsurfaceSurfaceNames = [...]string{
	SurfaceSettings:        "settings",
	SurfaceEmoji:           "emoji",
	SurfaceKeyboard:        "keyboard",
	SurfaceHandwriting:     "handwriting",
	SurfaceVoice:           "voice",
	SurfaceClipboard:       "clipboard",
	SurfaceCloudClipboard:  "cloud-clipboard",
	SurfaceCloudDictionary: "cloud-dictionary",
	SurfaceVocabulary:      "vocabulary",
}

// AsStr is the route head and serde tag of the surface; empty for the zero value and for a value outside the enum.
func (s Surface) AsStr() string {
	if int(s) < len(hostsurfaceSurfaceNames) {
		return hostsurfaceSurfaceNames[s]
	}
	return ""
}

// String is AsStr.
func (s Surface) String() string { return s.AsStr() }

// SurfaceRoute is a surface a platform host can ask the shared shell to present (host_surface.rs:1116-1130). Category is only meaningful for SurfaceSettings, where its zero value is Rust's Settings(None); every constructor in this package leaves it zero for the other surfaces, so two routes are equal exactly when the Rust values are.
type SurfaceRoute struct {
	Surface  Surface
	Category SettingsCategory
}

// SettingsRoute is Rust's SurfaceRoute::Settings(category); pass 0 for Settings(None).
func SettingsRoute(category SettingsCategory) SurfaceRoute {
	return SurfaceRoute{Surface: SurfaceSettings, Category: category}
}

// AllSurfaceRoutes is SurfaceRoute::ALL (host_surface.rs:1308-1318).
var AllSurfaceRoutes = [9]SurfaceRoute{
	{Surface: SurfaceSettings},
	{Surface: SurfaceEmoji},
	{Surface: SurfaceKeyboard},
	{Surface: SurfaceHandwriting},
	{Surface: SurfaceVoice},
	{Surface: SurfaceClipboard},
	{Surface: SurfaceCloudClipboard},
	{Surface: SurfaceCloudDictionary},
	{Surface: SurfaceVocabulary},
}

// AsArg is the canonical route string, which round-trips through ParseSurfaceRoute (host_surface.rs:1154-1168).
func (r SurfaceRoute) AsArg() string {
	if r.Surface == SurfaceSettings && r.Category != 0 {
		return "settings:" + r.Category.AsStr()
	}
	return r.Surface.AsStr()
}

// String is AsArg.
func (r SurfaceRoute) String() string { return r.AsArg() }

// ParseSurfaceRoute reads a route (host_surface.rs:1170-1204): at most MaxRouteBytes bytes of [a-z0-9:-], and a sub-route only after settings, naming a real category. The errors are hostplatform's RouteError values, checked in the Rust order.
func ParseSurfaceRoute(value string) (SurfaceRoute, error) {
	if value == "" {
		return SurfaceRoute{}, hostplatform.RouteEmpty
	}
	if len(value) > MaxRouteBytes {
		return SurfaceRoute{}, hostplatform.RouteTooLong
	}
	for i := 0; i < len(value); i++ {
		b := value[i]
		if !(b >= 'a' && b <= 'z' || b >= '0' && b <= '9' || b == '-' || b == ':') {
			return SurfaceRoute{}, hostplatform.RouteIllegalCharacter
		}
	}
	head, tail, hasTail := strings.Cut(value, ":")
	if hasTail {
		// Only settings takes a sub-route, and it must name a real category.
		if head != "settings" || strings.Contains(tail, ":") {
			return SurfaceRoute{}, hostplatform.RouteUnknown
		}
		category, err := ParseSettingsCategory(tail)
		if err != nil {
			return SurfaceRoute{}, err
		}
		return SettingsRoute(category), nil
	}
	for _, route := range AllSurfaceRoutes {
		if route.Surface.AsStr() == head {
			return route, nil
		}
	}
	return SurfaceRoute{}, hostplatform.RouteUnknown
}

// SettingsCategory is the settings section this route names, if it names one (host_surface.rs:1206-1213); ok is false for a bare settings route and for every panel route. Hosts use it to open the settings window directly on the section a menu entry asked for.
func (r SurfaceRoute) SettingsCategory() (category SettingsCategory, ok bool) {
	if r.Surface == SurfaceSettings && r.Category != 0 {
		return r.Category, true
	}
	return 0, false
}

// MarshalJSON writes the serde adjacently tagged form (tag "surface", content "category", host_surface.rs:1117-1118): {"surface":"settings","category":null} or {"surface":"settings","category":"<name>"} for settings, {"surface":"<name>"} for a panel.
func (r SurfaceRoute) MarshalJSON() ([]byte, error) {
	name := r.Surface.AsStr()
	if name == "" {
		return nil, fmt.Errorf("hostsurface: Surface %d has no name", uint8(r.Surface))
	}
	if r.Surface != SurfaceSettings {
		if r.Category != 0 {
			return nil, fmt.Errorf("hostsurface: surface %s takes no category", name)
		}
		return sjson.Marshal(struct {
			Surface string `json:"surface"`
		}{name})
	}
	var category *SettingsCategory
	if r.Category != 0 {
		category = &r.Category
	}
	return sjson.Marshal(struct {
		Surface  string            `json:"surface"`
		Category *SettingsCategory `json:"category"`
	}{name, category})
}

// PanelPlacement is where a panel window opens on the work area, for hosts that place panels themselves (host_surface.rs:1132-1139).
type PanelPlacement uint8

const (
	// PlacementBottomCenter is centred horizontally, 12 pixels above the bottom of the work area.
	PlacementBottomCenter PanelPlacement = iota
	// PlacementCenter is centred on the work area.
	PlacementCenter
)

// PanelSurface is the geometry and identity of a panel surface, so the window size lives beside the route instead of being repeated per host (host_surface.rs:1141-1151). It has no serde form in Rust; host-api writes label, query, title, width and height itself.
type PanelSurface struct {
	Label     string
	Query     string
	Title     string
	Width     uint32
	Height    uint32
	Placement PanelPlacement
}

// Panel is the panel window this route opens; ok is false when the route targets the main settings window (host_surface.rs:1215-1285).
func (r SurfaceRoute) Panel() (panel PanelSurface, ok bool) {
	switch r.Surface {
	case SurfaceKeyboard:
		return PanelSurface{Label: "keyboard-panel", Query: "keyboard", Title: "水杉屏幕键盘", Width: 1100, Height: 400}, true
	case SurfaceHandwriting:
		return PanelSurface{Label: "handwriting-panel", Query: "handwriting", Title: "水杉手写识别板", Width: 980, Height: 650}, true
	case SurfaceEmoji:
		return PanelSurface{Label: "emoji-panel", Query: "emoji", Title: "Emoji and more", Width: 720, Height: 720}, true
	case SurfaceVoice:
		return PanelSurface{Label: "voice-panel", Query: "voice", Title: "水杉语音输入", Width: 620, Height: 520}, true
	case SurfaceClipboard:
		return PanelSurface{Label: "clipboard-panel", Query: "clipboard", Title: "水杉本地剪贴板", Width: 560, Height: 620}, true
	case SurfaceCloudClipboard:
		return PanelSurface{Label: "cloud-clipboard-panel", Query: "cloud-clipboard", Title: "水杉云剪贴板", Width: 560, Height: 560}, true
	case SurfaceCloudDictionary:
		return PanelSurface{Label: "cloud-dictionary-panel", Query: "cloud-dictionary", Title: "水杉云词库", Width: 760, Height: 700}, true
	case SurfaceVocabulary:
		return PanelSurface{Label: "vocabulary-panel", Query: "vocabulary", Title: "水杉背单词", Width: 560, Height: 680}, true
	}
	return PanelSurface{}, false
}

// PanelFor is the panel window this route opens on the given host (host_surface.rs:1287-1306). Every host opens Panel except Windows, which follows the shipped native panels: the emoji panel opens at 550 by 610 and the handwriting panel at its shared size, both centred on the work area, while the keyboard and the rest stay bottom-centred.
func (r SurfaceRoute) PanelFor(platform hostplatform.Platform) (PanelSurface, bool) {
	panel, ok := r.Panel()
	if !ok || platform != hostplatform.Windows {
		return panel, ok
	}
	switch r.Surface {
	case SurfaceEmoji:
		panel.Width, panel.Height, panel.Placement = 550, 610, PlacementCenter
	case SurfaceHandwriting:
		panel.Placement = PlacementCenter
	}
	return panel, true
}
