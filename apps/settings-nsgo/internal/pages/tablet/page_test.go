package tablet_test

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"msime/settings-nsgo/internal/caps"
	"msime/settings-nsgo/internal/hostenv"
	"msime/settings-nsgo/internal/pages/tablet"
	"msime/settings-nsgo/internal/platform"
	"msime/settings-nsgo/internal/prefs"
	"msime/settings-nsgo/internal/rust"
	"msime/settings-nsgo/internal/rust/rusttest"
	"msime/settings-nsgo/internal/shell"
)

func TestMain(m *testing.M) { nsgotest.Main(m) }

const dir = "/prefs"

// ios records the legacy routes the page opens.
type ios struct {
	mu     sync.Mutex
	routes []string
}

func (h *ios) Can(c platform.Capability) bool {
	return c == platform.CanOpenLegacy || c == platform.CanCallNative
}
func (h *ios) OpenPanel(context.Context, string) error { return platform.ErrUnavailable }
func (h *ios) OpenLegacy(_ context.Context, route string) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.routes = append(h.routes, route)
	return nil
}
func (h *ios) OpenDirectory(context.Context, string) error { return platform.ErrUnavailable }
func (h *ios) OpenURL(context.Context, string) error       { return platform.ErrUnavailable }
func (h *ios) CallNative(context.Context, string, any) (any, error) {
	return nil, platform.ErrUnavailable
}

func TestTheIPadRowsWriteTheSharedPreferencesAndTheRestOpensTheHostsPage(t *testing.T) {
	c := rusttest.New(rusttest.Options{Platform: hostenv.PlatformIOS})
	p := c.ServePhonePreferences(dir, map[string]any{"navigation": map[string]any{"tab": true, "page_down": "="}})
	host := &ios{}
	var store *prefs.Store
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		client, err := rust.NewClient(context.Background(), c, rust.Options{Graph: cx, PollWait: 200 * time.Millisecond})
		if err != nil {
			t.Fatalf("NewClient: %v", err)
		}
		cx.Cleanup(func() { _ = client.Close() })
		store = prefs.Open(cx, client, dir)
		shell.Provide(cx, shell.Deps{Env: hostenv.Env{Platform: hostenv.PlatformIOS, Mobile: true}, Paths: hostenv.Paths{PreferencesDirectory: dir},
			Client: client, Prefs: store, Shell: host, Caps: caps.Caps{Platform: hostenv.PlatformIOS, Mobile: true, Shell: host}})
		return core.View{Children: []core.Node{core.Dynamic(func(cx *core.Scope) core.Node {
			if store.State() != prefs.Ready {
				return core.View{}
			}
			return tablet.New(cx)
		})}}
	}, nsgotest.Environment(core.Environment{Locale: "zh-Hans", Idiom: core.IdiomTablet}), nsgotest.Size(700, 900))
	app.WaitUntil(5*time.Second, func() bool { return store.State() == prefs.Ready })
	app.Press("tab-candidates-switch")
	app.WaitUntil(5*time.Second, func() bool { return p.Get("navigation.tab") == false })
	if p.Get("navigation.page_down") != "=" {
		t.Errorf("writing navigation.tab lost the other paging keys: %v", p.Get("navigation"))
	}
	app.Press("one-handed-switch")
	app.WaitUntil(5*time.Second, func() bool { return p.Get("touch_one_handed_side_panel") == "number_pad" })
	app.Press("device-settings-open")
	app.WaitUntil(5*time.Second, func() bool {
		host.mu.Lock()
		defer host.mu.Unlock()
		return len(host.routes) == 1 && host.routes[0] == "settings:screen-keyboard"
	})
}
