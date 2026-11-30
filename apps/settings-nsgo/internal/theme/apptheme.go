package theme

import (
	"context"
	"log"
	"strconv"
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo/core"

	"msime/settings-nsgo/internal/prefs"
	"msime/settings-nsgo/internal/rust"
)

// Host parameter and event that carry the user's app theme. The app theme is the phone hosts' own setting (Android's local general.app_theme, iOS' App Group key of the same name), not a member of the shared preferences: the host passes it in the parameters it starts the app with and sends the event when the user changes it while the app runs. Desktop hosts have none and keep msime's brand look.
const (
	ParamAppTheme = "app_theme"
	EventAppTheme = "app_theme"
)

// Preferences the app's light or dark appearance follows: the settings window's own override, then the colour mode (resolveSettingsTheme).
const (
	SettingsThemeKey = "settings_theme"
	ColorModeKey     = "theme"
)

// AppTheme is resolve_app_theme's answer: one mode of an app theme in the season the host's month falls in.
type AppTheme struct {
	ID              string `json:"id"`
	Season          string `json:"season"`
	Accent          string `json:"accent"`
	AccentSoft      string `json:"accent_soft"`
	OnAccent        string `json:"on_accent"`
	Background      string `json:"background"`
	Card            string `json:"card"`
	Hair            string `json:"hair"`
	CandidateAccent string `json:"candidate_accent"`
}

// Look keeps the app's colours and appearance following the user's choices: the app theme the host reports, resolved through Rust for the current month in both modes, and the light or dark appearance the preferences ask for.
type Look struct {
	cx *core.Scope
	id *core.Signal[string]
	// month is the host month the colours were resolved for, so the seasonal theme changes with it.
	month *core.Signal[int]
	// season is the season the current colours paint, "" while the brand look shows.
	season *core.Signal[string]
	now    func() time.Time
}

// Follow gives cx, the app's root scope, msime's theme and starts following the host's app theme. Call it before cx builds anything: the appearance it sets later reaches only what is built after this call.
func Follow(cx *core.Scope) *Look {
	return follow(cx, time.Now)
}

func follow(cx *core.Scope, now func() time.Time) *Look {
	Apply(cx)
	cx.SetSubtreeAppearance(core.AppearanceSystem)
	id, _ := cx.HostParams()[ParamAppTheme].(string)
	l := &Look{cx: cx, id: core.NewSignal(cx, strings.TrimSpace(id)), month: core.NewSignal(cx, int(now().Month())),
		season: core.NewSignal(cx, ""), now: now}
	cx.OnHostEvent(EventAppTheme, func(data any) {
		if s, ok := data.(string); ok {
			l.id.Set(strings.TrimSpace(s))
		}
	})
	return l
}

// AppThemeID is the app theme the host reports, "" for none, tracked.
func (l *Look) AppThemeID() string { return l.id.Get() }

// Season is the season the app's colours are painted in, "" while it shows msime's brand look, tracked.
func (l *Look) Season() string { return l.season.Get() }

// Appearance is the appearance the preferences ask the settings app for: settings_theme when it is light or dark, else the colour mode when it is, else the system's.
func Appearance(settingsTheme, colorMode string) core.Appearance {
	for _, v := range []string{settingsTheme, colorMode} {
		switch v {
		case "light":
			return core.AppearanceLight
		case "dark":
			return core.AppearanceDark
		}
	}
	return core.AppearanceSystem
}

// Bind starts following the preferences and resolving the app theme through c, once the app is connected. Call it on the graph goroutine.
func (l *Look) Bind(c *rust.Client, st *prefs.Store) {
	cx := l.cx
	cx.Run(func() {
		if st != nil {
			settingsTheme := prefs.String(st, SettingsThemeKey, "follow")
			mode := prefs.String(st, ColorModeKey, "system")
			cx.Effect(func() { cx.SetSubtreeAppearance(Appearance(settingsTheme(), mode())) })
		}
		res := core.NewResource(cx, func() (key, bool) {
			k := key{id: l.id.Get(), month: l.month.Get()}
			return k, c != nil
		}, func(ctx context.Context, k key, _ core.ResourceInfo) (*resolved, error) {
			if k.id == "" {
				return nil, nil
			}
			light, err := resolveAppTheme(ctx, c, k.id, k.month, false)
			if err != nil {
				return nil, err
			}
			dark, err := resolveAppTheme(ctx, c, k.id, k.month, true)
			if err != nil {
				return nil, err
			}
			return withAppTheme(light, dark), nil
		})
		cx.Effect(func() {
			t, ok := res.Get()
			if err := res.Err(); err != nil {
				// A theme the core cannot resolve keeps msime's brand look rather than leaving colours unset.
				log.Printf("theme: resolve_app_theme %q: %v", core.Untracked(cx, l.id.Get), err)
				t, ok = nil, true
			}
			if !ok {
				return
			}
			if t == nil {
				cx.SetTheme(New())
				l.season.Set("")
				return
			}
			cx.SetTheme(t.theme)
			l.season.Set(t.season)
		})
		l.scheduleMonth()
	})
}

type key struct {
	id    string
	month int
}

// resolved is an app theme ready to set, with the season it paints.
type resolved struct {
	theme  *core.Theme
	season string
}

// scheduleMonth re-resolves when the host's month turns, which is when the seasonal theme may change its season.
func (l *Look) scheduleMonth() {
	now := l.now()
	next := time.Date(now.Year(), now.Month()+1, 1, 0, 0, 0, 0, now.Location())
	l.cx.AfterFunc(next.Sub(now)+time.Second, func() {
		l.month.Set(int(l.now().Month()))
		l.scheduleMonth()
	})
}

func resolveAppTheme(ctx context.Context, c *rust.Client, id string, month int, dark bool) (AppTheme, error) {
	var t AppTheme
	err := c.Call(ctx, "resolve_app_theme", map[string]any{"app_theme": id, "month": month, "dark": dark}, &t)
	return t, err
}

// withAppTheme is msime's theme recoloured by an app theme's light and dark colours, as the HarmonyOS phone settings recolour themselves (appThemeStyle): the accent family everywhere, and the season's page, card and hairline colours.
func withAppTheme(light, dark AppTheme) *resolved {
	t := New()
	paint(&t.Light, light, false)
	paint(&t.Dark, dark, true)
	return &resolved{theme: t, season: light.Season}
}

func paint(p *core.Palette, a AppTheme, dark bool) {
	set := func(dst *core.Color, hex string) {
		if c, ok := parseHex(hex); ok {
			*dst = c
		}
	}
	accent, ok := parseHex(a.Accent)
	if ok {
		p.Accent = accent
		shade := core.RGB(0x000000)
		if dark {
			p.AccentHover = core.RGB(0xFFFFFF).Faded(0.12).Over(accent)
		} else {
			p.AccentHover = shade.Faded(0.08).Over(accent)
		}
		p.AccentPressed = shade.Faded(0.16).Over(accent)
		p.Focus = accent.Faded(0.5)
		p.SetColor("accentFill", accent)
	}
	set(&p.AccentText, a.OnAccent)
	set(&p.Selection, a.AccentSoft)
	set(&p.Background, a.Background)
	set(&p.Surface, a.Card)
	if !dark {
		// The dark hairline is a shared grey the theme already has.
		set(&p.Border, a.Hair)
	}
}

// parseHex reads #RRGGBB or #RRGGBBAA.
func parseHex(s string) (core.Color, bool) {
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
