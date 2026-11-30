package theme

import (
	"context"
	"encoding/json"
	"sync"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"msime/settings-nsgo/internal/prefs"
	"msime/settings-nsgo/internal/rust"
	"msime/settings-nsgo/internal/rust/rusttest"
)

func TestMain(m *testing.M) { nsgotest.Main(m) }

func TestAppearanceFollowsTheSettingsWindowThenTheColourMode(t *testing.T) {
	for _, c := range []struct {
		settings, mode string
		want           core.Appearance
	}{
		{"follow", "system", core.AppearanceSystem},
		{"follow", "dark", core.AppearanceDark},
		{"follow", "light", core.AppearanceLight},
		{"light", "dark", core.AppearanceLight},
		{"dark", "system", core.AppearanceDark},
		{"", "", core.AppearanceSystem},
	} {
		if got := Appearance(c.settings, c.mode); got != c.want {
			t.Errorf("Appearance(%q, %q) = %v, want %v", c.settings, c.mode, got, c.want)
		}
	}
}

// seasons answers resolve_app_theme as the core does for the two themes the tests use: qiushan is autumn's red, siji paints the season of the month.
func seasons(core *rusttest.Core) *sync.Map {
	var asked sync.Map
	core.Handle(rust.Method{Name: "resolve_app_theme", Shape: "buf", Args: []rust.Arg{{Name: "request", Enc: rust.EncJSON}}, Ret: "envelope"},
		func(params json.RawMessage) (any, error) {
			var req struct {
				AppTheme string `json:"app_theme"`
				Month    int    `json:"month"`
				Dark     bool   `json:"dark"`
			}
			if err := json.Unmarshal(params, &req); err != nil || req.Month < 1 || req.Month > 12 {
				return nil, rusttest.Failf(rust.CodeInvalidParams, nil)
			}
			asked.Store(req.AppTheme, req.Month)
			season, accent := "autumn", "#B5523B"
			switch {
			case req.AppTheme == "chunya":
				season, accent = "spring", "#3F8F5A"
			case req.AppTheme == "siji" && req.Month >= 3 && req.Month <= 5:
				season, accent = "spring", "#3F8F5A"
			case req.AppTheme != "qiushan" && req.AppTheme != "siji":
				return nil, rusttest.Failf("unknown app theme", nil)
			}
			if req.Dark {
				accent = "#E08A73"
			}
			return AppTheme{ID: req.AppTheme, Season: season, Accent: accent, AccentSoft: accent + "22", OnAccent: "#FFFFFF",
				Background: "#FAF6F2", Card: "#FFFFFF", Hair: "#E5DDD5", CandidateAccent: accent}, nil
		})
	return &asked
}

type fixture struct {
	app   *nsgotest.App
	prefs *rusttest.Preferences
	look  *Look
	host  *core.Host
}

// start runs a root following the app theme, as shell.root does, with a probe that paints the accent and says whether it shows dark.
func start(t *testing.T, params map[string]any, doc map[string]any, now time.Time) *fixture {
	t.Helper()
	f := &fixture{host: core.NewHost()}
	if params != nil {
		if err := f.host.SetParams(params); err != nil {
			t.Fatal(err)
		}
	}
	c := rusttest.New(rusttest.Options{})
	f.prefs = c.ServePreferences("/prefs", doc)
	seasons(c)
	f.app = nsgotest.Start(t, func(cx *core.Scope) core.Node {
		f.look = follow(cx, func() time.Time { return now })
		client, err := rust.NewClient(context.Background(), c, rust.Options{Graph: cx, PollWait: 200 * time.Millisecond})
		if err != nil {
			t.Fatalf("NewClient: %v", err)
		}
		cx.Cleanup(func() { _ = client.Close() })
		st := prefs.Open(cx, client, "/prefs")
		f.look.Bind(client, st)
		return core.View{Children: []core.Node{
			core.View{TestID: "accent", Style: core.Style{Width: core.Pt(10), Height: core.Pt(10)},
				StyleFunc: func() core.Style { return core.Style{Background: cx.Palette().Accent} }},
			core.Text{TestID: "mode", ContentFunc: func() string {
				if cx.Dark() {
					return "dark"
				}
				return "light"
			}},
		}}
	}, nsgotest.Host(f.host), nsgotest.Environment(core.Environment{Locale: "zh-Hans"}))
	// Another process's write reaches the store through its watch, which the store asks for on a goroutine: a test's prefs.Write before it is in place is never heard.
	f.app.WaitUntil(5*time.Second, func() bool { return len(c.Watched()) == 1 })
	return f
}

func (f *fixture) accent() core.Color { return f.app.Find("accent").Style.Background }

func TestWithoutAnAppThemeTheBrandGreenShows(t *testing.T) {
	f := start(t, nil, map[string]any{"theme": "system"}, time.Date(2026, 11, 15, 12, 0, 0, 0, time.UTC))
	f.app.WaitUntil(5*time.Second, func() bool { return f.accent() == accentLight })
	if f.look.Season() != "" {
		t.Errorf("season %q without an app theme", f.look.Season())
	}
}

func TestTheAppThemeRecoloursTheAppInBothModes(t *testing.T) {
	f := start(t, map[string]any{ParamAppTheme: "qiushan"}, map[string]any{"theme": "light"}, time.Date(2026, 11, 15, 12, 0, 0, 0, time.UTC))
	f.app.WaitUntil(5*time.Second, func() bool { return f.accent() == core.RGB(0xB5523B) })
	if f.look.Season() != "autumn" {
		t.Errorf("season %q", f.look.Season())
	}
	// The dark mode, asked for by the colour mode, takes the dark colours resolved alongside.
	f.prefs.Write("theme", "dark")
	f.app.WaitUntil(5*time.Second, func() bool { return f.app.Find("mode").Text == "dark" && f.accent() == core.RGB(0xE08A73) })
	// The settings window's own override wins over the colour mode.
	f.prefs.Write("settings_theme", "light")
	f.app.WaitUntil(5*time.Second, func() bool { return f.app.Find("mode").Text == "light" && f.accent() == core.RGB(0xB5523B) })
}

func TestTheHostChangingTheAppThemeRecoloursTheApp(t *testing.T) {
	f := start(t, map[string]any{ParamAppTheme: "qiushan"}, map[string]any{"theme": "light"}, time.Date(2026, 11, 15, 12, 0, 0, 0, time.UTC))
	f.app.WaitUntil(5*time.Second, func() bool { return f.accent() == core.RGB(0xB5523B) })
	if err := f.host.Send(EventAppTheme, "chunya"); err != nil {
		t.Fatal(err)
	}
	f.app.WaitUntil(5*time.Second, func() bool { return f.accent() == core.RGB(0x3F8F5A) && f.look.Season() == "spring" })
	// A theme the core does not know keeps the brand look.
	if err := f.host.Send(EventAppTheme, "unknown"); err != nil {
		t.Fatal(err)
	}
	f.app.WaitUntil(5*time.Second, func() bool { return f.accent() == accentLight && f.look.Season() == "" })
}

func TestTheSeasonalThemeIsResolvedForTheHostsMonth(t *testing.T) {
	f := start(t, map[string]any{ParamAppTheme: "siji"}, map[string]any{"theme": "light"}, time.Date(2026, 4, 2, 9, 0, 0, 0, time.Local))
	f.app.WaitUntil(5*time.Second, func() bool { return f.look.Season() == "spring" })
	if f.accent() != core.RGB(0x3F8F5A) {
		t.Errorf("accent %v", f.accent())
	}
}

func TestPaintParsesTheResolvedColours(t *testing.T) {
	r := withAppTheme(AppTheme{Accent: "#B5523B", AccentSoft: "#B5523B22", OnAccent: "#FFFFFF", Background: "#FAF6F2", Card: "#FFFFFF", Hair: "#E5DDD5", Season: "autumn"},
		AppTheme{Accent: "#E08A73", AccentSoft: "#E08A7340", OnAccent: "#382219", Background: "#121212", Card: "#1E1E1E", Hair: "#333333"})
	if r.theme.Light.Accent != core.RGB(0xB5523B) || r.theme.Light.Background != core.RGB(0xFAF6F2) || r.theme.Light.Border != core.RGB(0xE5DDD5) {
		t.Errorf("light %+v", r.theme.Light)
	}
	if r.theme.Dark.Accent != core.RGB(0xE08A73) || r.theme.Dark.AccentText != core.RGB(0x382219) || r.theme.Dark.Selection != core.RGBA(0xE08A73, float32(0x40)/255) {
		t.Errorf("dark %+v", r.theme.Dark)
	}
	if r.theme.Dark.Border == core.RGB(0x333333) {
		t.Error("the dark hairline replaced the theme's")
	}
	if _, ok := parseHex("#12"); ok {
		t.Error("a short colour parsed")
	}
}
