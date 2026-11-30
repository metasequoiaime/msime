// Package shell is the settings app's frame: it connects to the Rust core, provides the client, preferences, capabilities and platform shell to the pages, and navigates them, with a sidebar on desktops and an embedded navigation stack on phones (whose hosts draw their own tab bar).
package shell

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"math"
	"os"
	"strconv"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"

	"msime/settings-nsgo/internal/caps"
	"msime/settings-nsgo/internal/hostenv"
	"msime/settings-nsgo/internal/instance"
	"msime/settings-nsgo/internal/legacy"
	"msime/settings-nsgo/internal/platform"
	"msime/settings-nsgo/internal/prefs"
	"msime/settings-nsgo/internal/rust"
	"msime/settings-nsgo/internal/theme"
	"msime/settings-nsgo/locales"
)

// Deps are what pages reach through their scope (hostenv.Use, rust.Use, prefs.Use, caps.Use, platform.Use).
type Deps struct {
	Env    hostenv.Env
	Paths  hostenv.Paths
	Client *rust.Client
	Prefs  *prefs.Store
	Caps   caps.Caps
	Shell  platform.Shell
}

// Provide makes d available to cx's subtree. The shell calls it once connected; page tests call it with a client over a test transport.
func Provide(cx *core.Scope, d Deps) {
	hostenv.Provide(cx, d.Env)
	hostenv.ProvidePaths(cx, d.Paths)
	rust.Provide(cx, d.Client)
	prefs.Provide(cx, d.Prefs)
	caps.Provide(cx, d.Caps)
	platform.Provide(cx, d.Shell)
}

// Options configure App.
type Options struct {
	// Env is the desktop launch environment, read in main before nsgo.Run; phones read theirs from the host's parameters inside the app.
	Env hostenv.Env
	// Instance delivers the routes later desktop launches forward; nil on phones.
	Instance *instance.Instance
	// Shell replaces the platform's shell, for tests that must not launch other apps; nil uses platform.New.
	Shell platform.Shell
}

// App returns the app's root component.
func App(opts Options) func(cx *core.Scope) core.Node {
	return func(cx *core.Scope) core.Node { return root(cx, opts) }
}

// phase is where the connection stands.
type phase uint8

const (
	connecting phase = iota
	failed
	ready
)

func root(cx *core.Scope, opts Options) core.Node {
	look := theme.Follow(cx)
	env := opts.Env
	// Phones embed the app: what desktop launchers pass in argv and the environment comes in the host's parameters instead.
	if env.Mobile || hostenv.IsMobile(env.Platform) {
		var err error
		if env, err = hostenv.FromHostParams(cx.HostParams(), os.Getenv); err != nil {
			log.Printf("settings: %v", err)
		}
	}
	shell := opts.Shell
	if shell == nil {
		shell = platform.New(cx, env)
	}
	platform.Provide(cx, shell)
	hostenv.Provide(cx, env)

	state := core.NewSignal(cx, connecting)
	reason := core.NewSignal(cx, "")
	nav := newRouter(cx, env.Mobile)
	nav.Navigate(env.Route, true)

	if opts.Instance != nil {
		opts.Instance.OnRequest(func(r instance.Request) {
			cx.Post(func() {
				route, _ := hostenv.ParseRoute(r.Route)
				nav.Navigate(route, true)
				if w := cx.MainWindow(); w != nil {
					w.Focus()
				}
			})
		})
	}
	if env.Mobile {
		cx.OnHostEvent(platform.EventRoute, func(data any) {
			raw, _ := data.(string)
			route, err := hostenv.ParseRoute(raw)
			if err != nil {
				return
			}
			nav.Navigate(route, true)
		})
	}

	fail := func(err error) {
		reason.Set(err.Error())
		state.Set(failed)
	}
	var connect func()
	connect = func() {
		state.Set(connecting)
		rust.Connect(cx, env, func(c *rust.Client, err error) {
			if err != nil {
				fail(err)
				return
			}
			go func() {
				d, err := prepare(c, env, shell)
				cx.Post(func() {
					if err != nil {
						_ = c.Close()
						fail(err)
						return
					}
					d.Prefs = prefs.Open(cx, c, d.Paths.PreferencesDirectory)
					if env.Mobile {
						d.Prefs.OnSaved(func(revision uint64) {
							cx.PostHost(platform.NativePreferencesSaved, map[string]any{"revision": strconv.FormatUint(revision, 10)})
						})
					}
					Provide(cx, d)
					look.Bind(c, d.Prefs)
					nav.Ready(d.Caps.Page)
					state.Set(ready)
				})
			}()
		})
	}
	connect()

	if !env.Mobile {
		cx.SetTitle(locales.AppName(cx))
	}
	return core.View{Style: ui.FillRest.Merge(core.Style{Width: core.Pct(100), Height: core.Pct(100)}), Children: []core.Node{
		core.Dynamic(func(cx *core.Scope) core.Node {
			switch state.Get() {
			case ready:
				if env.Mobile {
					return mobileShell(cx, nav)
				}
				return desktopShell(cx, nav)
			case failed:
				return failure(cx, reason.Get, connect)
			default:
				return connectingView(cx)
			}
		}),
	}}
}

// prepare finishes connecting off the graph goroutine: the phone's session store, the directories, the capabilities, the host ops the shell serves and, on desktop, the resident monitor.
func prepare(c *rust.Client, env hostenv.Env, shell platform.Shell) (Deps, error) {
	ctx := context.Background()
	if env.Mobile && env.SessionStore == 0 && shell.Can(platform.CanCallNative) {
		if store, err := nativeSessionStore(ctx, shell); err != nil {
			log.Printf("settings: %s: %v", platform.NativeSessionStore, err)
		} else {
			env.SessionStore = store
			c.SetSessionStore(store)
		}
	}
	paths, err := hostenv.ResolvePaths(ctx, env, c)
	if err != nil {
		return Deps{}, err
	}
	cp, err := caps.Load(ctx, c, env, shell)
	if err != nil {
		return Deps{}, err
	}
	platform.Bind(shell, c)
	if shell.Can(platform.CanOpenURL) {
		c.ServeHost("open_url", func(ctx context.Context, data json.RawMessage) (any, error) {
			var d struct {
				URL string `json:"url"`
			}
			if err := json.Unmarshal(data, &d); err != nil || d.URL == "" {
				return nil, fmt.Errorf("open_url needs a url")
			}
			return nil, shell.OpenURL(ctx, d.URL)
		})
	}
	if !env.Mobile && c.Has("desktop.monitor_start") {
		if err := c.Call(ctx, "desktop.monitor_start", nil, nil); err != nil {
			log.Printf("settings: desktop.monitor_start: %v", err)
		}
	}
	return Deps{Env: env, Paths: paths, Client: c, Caps: cp, Shell: shell}, nil
}

// nativeSessionStore asks the phone host to register the account session store in its main process.
func nativeSessionStore(ctx context.Context, shell platform.Shell) (uint64, error) {
	res, err := shell.CallNative(ctx, platform.NativeSessionStore, nil)
	if err != nil {
		return 0, err
	}
	m, _ := res.(map[string]any)
	n, ok := m["session_store"].(float64)
	if !ok || n <= 0 || n > 1<<53-1 || n != math.Trunc(n) {
		return 0, fmt.Errorf("%s answered %v", platform.NativeSessionStore, res)
	}
	return uint64(n), nil
}

func connectingView(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	return core.View{TestID: "connecting", Style: core.Style{FlexGrow: 1, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter, Gap: 12},
		Children: []core.Node{
			ui.Spinner{},
			ui.Text(locales.Connecting(cx), 13, ui.Regular, colors.Muted),
		}}
}

// failure is all the app shows when the core cannot be reached: what happened, and the legacy settings where this platform can open them.
func failure(cx *core.Scope, reason func() string, retry func()) core.Node {
	colors := ui.ColorsOf(cx)
	shell := platform.Use(cx)
	buttons := []core.Node{ui.Button{Text: locales.Retry(cx), Variant: ui.ButtonSecondary, OnPress: retry, TestID: "connect-retry"}}
	if shell != nil && shell.Can(platform.CanOpenLegacy) {
		buttons = append(buttons, ui.Button{Text: locales.OpenLegacy(cx), TestID: "connect-legacy",
			OnPress: func() { legacy.Open(cx, hostenv.SurfaceSettings, nil) }})
	}
	detail := ui.Textf(func() string { return locales.ConnectFailedDetail(cx, reason()) }, 12, ui.Regular, colors.Muted)
	detail.TestID = "connect-reason"
	detail.Style.TextAlign = core.TextAlignCenter
	return core.View{TestID: "connect-failed", Style: core.Style{FlexGrow: 1, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter, Gap: 12, Padding: core.All(32)},
		Children: []core.Node{
			core.Text{Content: locales.ConnectFailed(cx), Style: ui.TypeTitle, Role: core.RoleHeader,
				StyleFunc: func() core.Style { return core.Style{Color: colors.Text()} }},
			detail,
			core.View{Style: core.Style{Direction: core.Row, Gap: 8}, Children: buttons},
		}}
}
