package theme

import (
	"fmt"
	"strconv"
	"time"

	"msime/core/base/sjson"
)

// Season 是应用主题按月份使用的四季。
type Season uint8

const (
	SeasonSpring Season = iota
	SeasonSummer
	SeasonAutumn
	SeasonWinter
)

var allSeasons = [...]Season{SeasonSpring, SeasonSummer, SeasonAutumn, SeasonWinter}

func (s Season) ID() string {
	switch s {
	case SeasonSpring:
		return "spring"
	case SeasonSummer:
		return "summer"
	case SeasonAutumn:
		return "autumn"
	case SeasonWinter:
		return "winter"
	default:
		return ""
	}
}

func (s Season) MarshalText() ([]byte, error) {
	if id := s.ID(); id != "" {
		return []byte(id), nil
	}
	return nil, fmt.Errorf("theme: invalid season %d", uint8(s))
}

// AppTheme 是应用设置页使用的主题 ID，与全局候选区主题分开保存。
type AppTheme uint8

const (
	AppThemeSiji AppTheme = iota
	AppThemeChunya
	AppThemeXiayin
	AppThemeQiushan
	AppThemeDongxue
)

var allAppThemes = [...]AppTheme{AppThemeSiji, AppThemeChunya, AppThemeXiayin, AppThemeQiushan, AppThemeDongxue}

func (t AppTheme) ID() string {
	switch t {
	case AppThemeSiji:
		return "siji"
	case AppThemeChunya:
		return "chunya"
	case AppThemeXiayin:
		return "xiayin"
	case AppThemeQiushan:
		return "qiushan"
	case AppThemeDongxue:
		return "dongxue"
	default:
		return ""
	}
}

func (t AppTheme) MarshalText() ([]byte, error) {
	if id := t.ID(); id != "" {
		return []byte(id), nil
	}
	return nil, fmt.Errorf("theme: invalid app theme %d", uint8(t))
}

// AppThemeFromID 将设置边界上的主题 ID 严格解析为应用主题。
func AppThemeFromID(id string) (AppTheme, bool) {
	for _, theme := range allAppThemes {
		if theme.ID() == id {
			return theme, true
		}
	}
	return 0, false
}

func (t AppTheme) title() string {
	switch t {
	case AppThemeSiji:
		return "水杉四季"
	case AppThemeChunya:
		return "春芽"
	case AppThemeXiayin:
		return "夏荫"
	case AppThemeQiushan:
		return "秋杉"
	case AppThemeDongxue:
		return "冬雪"
	default:
		return ""
	}
}

func (t AppTheme) fixedSeason() *Season {
	var season Season
	switch t {
	case AppThemeChunya:
		season = SeasonSpring
	case AppThemeXiayin:
		season = SeasonSummer
	case AppThemeQiushan:
		season = SeasonAutumn
	case AppThemeDongxue:
		season = SeasonWinter
	default:
		return nil
	}
	return &season
}

type appThemeSeed struct {
	Accent          string
	Background      string
	Card            string
	Hair            string
	CandidateAccent string
	OnAccent        string
}

type appThemeSeason struct {
	Season Season
	Light  appThemeSeed
	Dark   appThemeSeed
}

var appThemeSeeds = [...]appThemeSeason{
	{Season: SeasonSpring, Light: appThemeSeed{Accent: "#4E9A3A", Background: "#EAF4E0", Card: "#FAFDF6", Hair: "#4E9A3A2E", CandidateAccent: "#267308"}, Dark: appThemeSeed{Accent: "#9AD983", Background: "#16200F", Card: "#202C18", Hair: "#2A2F2A"}},
	{Season: SeasonSummer, Light: appThemeSeed{Accent: "#17704A", Background: "#DDEFE4", Card: "#F6FBF8", Hair: "#17704A2E", CandidateAccent: "#0F6B46"}, Dark: appThemeSeed{Accent: "#5FD39A", Background: "#0C1C14", Card: "#14281D", Hair: "#2A2F2A"}},
	{Season: SeasonAutumn, Light: appThemeSeed{Accent: "#B07800", Background: "#FAF5E8", Card: "#FFFDF6", Hair: "#B0780033", CandidateAccent: "#905A00", OnAccent: "#1A1200"}, Dark: appThemeSeed{Accent: "#F3C14F", Background: "#1C1910", Card: "#28241A", Hair: "#2A2F2A"}},
	{Season: SeasonWinter, Light: appThemeSeed{Accent: "#3A6A8A", Background: "#E6EEF4", Card: "#FAFCFE", Hair: "#3A6A8A2E", CandidateAccent: "#346484"}, Dark: appThemeSeed{Accent: "#93C7E6", Background: "#0F1820", Card: "#18232D", Hair: "#2A2F2A"}},
}

// AppThemeColors 是一种应用主题在一种明暗模式下的颜色。
type AppThemeColors struct {
	Accent          string `json:"accent"`
	AccentSoft      string `json:"accent_soft"`
	OnAccent        string `json:"on_accent"`
	Background      string `json:"background"`
	Card            string `json:"card"`
	Hair            string `json:"hair"`
	CandidateAccent string `json:"candidate_accent"`
}

// AppThemeCatalogEntry 是应用主题选择器的一项。
type AppThemeCatalogEntry struct {
	ID       AppTheme       `json:"id"`
	Title    string         `json:"title"`
	Season   *Season        `json:"season"`
	Seasonal bool           `json:"seasonal"`
	Light    AppThemeColors `json:"light"`
	Dark     AppThemeColors `json:"dark"`
}

func appThemeColors(seed appThemeSeed, dark bool) AppThemeColors {
	softAlpha := "22"
	onAccent := "#FFFFFF"
	if dark {
		softAlpha = "40"
		onAccent = mixAppAccent(seed.Accent)
	}
	if seed.OnAccent != "" {
		onAccent = seed.OnAccent
	}
	candidate := seed.CandidateAccent
	if candidate == "" {
		candidate = seed.Accent
	}
	return AppThemeColors{
		Accent:          seed.Accent,
		AccentSoft:      seed.Accent + softAlpha,
		OnAccent:        onAccent,
		Background:      seed.Background,
		Card:            seed.Card,
		Hair:            seed.Hair,
		CandidateAccent: candidate,
	}
}

// ResolvedAppTheme 是宿主当前月份和明暗模式下实际使用的应用主题颜色。
type ResolvedAppTheme struct {
	ID AppTheme `json:"id"`
	// Season 是实际使用的季节，水杉四季随月份变化。
	Season Season `json:"season"`
	AppThemeColors
}

// SeasonForMonth 返回设计规定的月份季节，月份不在 1 到 12 时返回 false。
func SeasonForMonth(month uint8) (Season, bool) {
	switch month {
	case 3, 4, 5:
		return SeasonSpring, true
	case 6, 7, 8:
		return SeasonSummer, true
	case 9, 10, 11:
		return SeasonAutumn, true
	case 1, 2, 12:
		return SeasonWinter, true
	default:
		return 0, false
	}
}

// ResolveAppTheme 根据主题、月份和明暗模式返回宿主实际绘制的颜色。
func ResolveAppTheme(id AppTheme, season Season, dark bool) (ResolvedAppTheme, bool) {
	if id.ID() == "" || season.ID() == "" {
		return ResolvedAppTheme{}, false
	}
	if fixed := id.fixedSeason(); fixed != nil {
		season = *fixed
	}
	for _, row := range appThemeSeeds {
		if row.Season == season {
			seed := row.Light
			if dark {
				seed = row.Dark
			}
			return ResolvedAppTheme{ID: id, Season: season, AppThemeColors: appThemeColors(seed, dark)}, true
		}
	}
	return ResolvedAppTheme{}, false
}

// ResolveAppThemeJSON 解析 resolve_app_theme 的有界请求。
func ResolveAppThemeJSON(data []byte) (ResolvedAppTheme, error) {
	if len(data) == 0 || len(data) > 4096 {
		return ResolvedAppTheme{}, fmt.Errorf("invalid app theme request")
	}
	var request struct {
		_        sjson.DenyUnknownFields
		AppTheme string `json:"app_theme"`
		Month    *uint8 `json:"month"`
		Dark     bool   `json:"dark"`
	}
	if err := sjson.Unmarshal(data, &request); err != nil {
		return ResolvedAppTheme{}, fmt.Errorf("invalid app theme request")
	}
	id, ok := AppThemeFromID(request.AppTheme)
	if !ok {
		return ResolvedAppTheme{}, fmt.Errorf("invalid app theme request")
	}
	month := uint8(time.Now().UTC().Month())
	if request.Month != nil {
		month = *request.Month
	}
	season, ok := SeasonForMonth(month)
	if !ok {
		return ResolvedAppTheme{}, fmt.Errorf("invalid app theme request")
	}
	resolved, ok := ResolveAppTheme(id, season, request.Dark)
	if !ok {
		return ResolvedAppTheme{}, fmt.Errorf("invalid app theme request")
	}
	return resolved, nil
}

func mixAppAccent(color string) string {
	value, err := strconv.ParseUint(color[1:7], 16, 32)
	if err != nil {
		panic("theme: invalid app theme accent")
	}
	channel := func(shift uint) uint64 {
		scaled := ((value >> shift) & 0xff) * 25
		quotient, remainder := scaled/100, scaled%100
		if remainder > 50 || (remainder == 50 && quotient%2 == 1) {
			quotient++
		}
		return quotient
	}
	return fmt.Sprintf("#%02X%02X%02X", channel(16), channel(8), channel(0))
}

// AppThemeCatalog 返回按选择器顺序排列的应用主题目录。水杉四季固定用秋色作为预览。
func AppThemeCatalog() []AppThemeCatalogEntry {
	entries := make([]AppThemeCatalogEntry, 0, len(allAppThemes))
	for _, id := range allAppThemes {
		season := id.fixedSeason()
		previewSeason := SeasonAutumn
		if season != nil {
			previewSeason = *season
		}
		for _, row := range appThemeSeeds {
			if row.Season == previewSeason {
				entries = append(entries, AppThemeCatalogEntry{ID: id, Title: id.title(), Season: season, Seasonal: season == nil, Light: appThemeColors(row.Light, false), Dark: appThemeColors(row.Dark, true)})
				break
			}
		}
	}
	return entries
}
