package appicon_test

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
	"github.com/nsgo-dev/nsgo/ui"

	"msime/settings-nsgo/internal/caps"
	"msime/settings-nsgo/internal/hostenv"
	"msime/settings-nsgo/internal/pages/appicon"
	"msime/settings-nsgo/internal/platform"
	"msime/settings-nsgo/internal/shell"
)

func TestMain(m *testing.M) { nsgotest.Main(m) }

// hostShell is the phone shell as the app has it: native calls go to the embedding host over NSGo's host channel, here an nsgotest.Host.
type hostShell struct{ root *core.Scope }

func (s *hostShell) Can(c platform.Capability) bool {
	return c == platform.CanCallNative || c == platform.CanOpenLegacy
}
func (s *hostShell) OpenPanel(context.Context, string) error     { return platform.ErrUnavailable }
func (s *hostShell) OpenLegacy(context.Context, string) error    { return nil }
func (s *hostShell) OpenURL(context.Context, string) error       { return platform.ErrUnavailable }
func (s *hostShell) OpenDirectory(context.Context, string) error { return platform.ErrUnavailable }
func (s *hostShell) CallNative(ctx context.Context, name string, data any) (any, error) {
	type reply struct {
		v   any
		err error
	}
	ch := make(chan reply, 1)
	s.root.Post(func() {
		s.root.CallHostTimeout(name, data, 10*time.Second, func(v any, err error) { ch <- reply{v, err} })
	})
	select {
	case r := <-ch:
		return r.v, r.err
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// system is UIApplication's icon as the iOS host answers for it.
type system struct {
	mu        sync.Mutex
	supported bool
	name      string
	// fail makes the next switch report err; applied says whether the system changed the icon anyway, as the simulator does.
	fail    string
	applied bool
	calls   []any
}

func (s *system) handle(call *core.HostCall) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.calls = append(s.calls, call.Data)
	answer := map[string]any{"supported": s.supported}
	if m, ok := call.Data.(map[string]any); ok {
		want, _ := m["name"].(string)
		if s.fail != "" {
			answer["error"] = s.fail
			if s.applied {
				s.name = want
			}
			s.fail = ""
		} else {
			s.name = want
		}
	}
	answer["name"] = s.name
	call.Resolve(answer)
}

func (s *system) sent() []any {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]any(nil), s.calls...)
}

func start(t *testing.T, s *system) *nsgotest.App {
	t.Helper()
	h := core.NewHost()
	h.Handle(platform.NativeSetAppIcon, s.handle)
	return nsgotest.Start(t, func(cx *core.Scope) core.Node {
		sh := &hostShell{root: cx}
		shell.Provide(cx, shell.Deps{Env: hostenv.Env{Platform: hostenv.PlatformIOS, Mobile: true}, Shell: sh,
			Caps: caps.Caps{Platform: hostenv.PlatformIOS, Mobile: true, Shell: sh}})
		return ui.ScrollView{Style: ui.FillRest, ContentStyle: core.Style{Padding: core.All(16)}, Children: []core.Node{appicon.New(cx)}}
	}, nsgotest.Host(h), nsgotest.Environment(core.Environment{Locale: "zh-Hans", Idiom: core.IdiomPhone, Lifecycle: core.LifecycleActive}), nsgotest.Size(420, 1400))
}

func waitText(app *nsgotest.App, id, want string) {
	app.WaitUntil(5*time.Second, func() bool { return app.Exists(id) && strings.Contains(app.Find(id).Text, want) })
}

func TestThePageMarksTheIconTheSystemHolds(t *testing.T) {
	s := &system{supported: true, name: "AppIconSky"}
	app := start(t, s)
	waitText(app, "icon-sky-state", "使用中")
	if got := app.Find("icon-forest-state").Text; got != "使用此图标" {
		t.Errorf("an icon not in use reads %q", got)
	}
	if app.Exists("unsupported") {
		t.Error("a device that can switch says it cannot")
	}
	if got := s.sent(); len(got) != 1 || got[0] != nil {
		t.Errorf("the first read sent %v", got)
	}
	app.Find("text:晴空")
	app.Find("text:朱红印记，纸上东方")
}

func TestChoosingAnIconSwitchesItAndTheClassicOneIsThePrimary(t *testing.T) {
	s := &system{supported: true, name: ""}
	app := start(t, s)
	waitText(app, "icon-classic-state", "使用中")
	app.Press("icon-classic")
	app.Press("icon-forest")
	waitText(app, "icon-forest-state", "使用中")
	got := s.sent()
	if len(got) != 2 {
		t.Fatalf("calls %v", got)
	}
	if m, _ := got[1].(map[string]any); m["name"] != "AppIconForest" {
		t.Errorf("switched with %v", got[1])
	}
	app.Press("icon-classic")
	waitText(app, "icon-classic-state", "使用中")
	if m, _ := s.sent()[2].(map[string]any); m["name"] != "" {
		t.Errorf("the classic icon is %v", m)
	}
}

func TestAFailedSwitchSaysWhyUnlessTheIconChangedAnyway(t *testing.T) {
	s := &system{supported: true, name: "", fail: "The operation couldn’t be completed.", applied: true}
	app := start(t, s)
	waitText(app, "icon-classic-state", "使用中")
	app.Press("icon-dusk")
	waitText(app, "icon-dusk-state", "使用中")
	if app.Exists("icon-failed") {
		t.Fatal("a switch the system applied reports a failure")
	}
	s.mu.Lock()
	s.fail, s.applied = "Resource temporarily unavailable", false
	s.mu.Unlock()
	app.Press("icon-vermilion")
	app.WaitFor("icon-failed-ok", 5*time.Second)
	app.Find("text:暂时无法更换图标")
	app.Find("text:图标未能更换，请稍后重试。\nResource temporarily unavailable")
	app.Press("icon-failed-ok")
	waitText(app, "icon-dusk-state", "使用中")
}

func TestADeviceThatCannotSwitchSaysSo(t *testing.T) {
	s := &system{supported: false}
	app := start(t, s)
	app.WaitFor("unsupported", 5*time.Second)
	app.Find("text:当前设备暂不支持更换 App 图标。")
	if app.Enabled("icon-forest") {
		t.Error("an icon can be chosen on a device that cannot switch")
	}
}

func TestComingBackReadsTheIconAgain(t *testing.T) {
	s := &system{supported: true, name: "AppIconSky"}
	app := start(t, s)
	waitText(app, "icon-sky-state", "使用中")
	app.SetEnvironment(core.Environment{Locale: "zh-Hans", Idiom: core.IdiomPhone, Lifecycle: core.LifecycleBackground})
	s.mu.Lock()
	s.name = "AppIconForest"
	s.mu.Unlock()
	app.SetEnvironment(core.Environment{Locale: "zh-Hans", Idiom: core.IdiomPhone, Lifecycle: core.LifecycleActive})
	waitText(app, "icon-forest-state", "使用中")
	if n := len(s.sent()); n != 2 {
		t.Errorf("%d reads", n)
	}
}

func TestEveryIconHasItsPlistNameAndPreview(t *testing.T) {
	want := map[appicon.Icon]string{appicon.Classic: "", appicon.Forest: "AppIconForest", appicon.Sky: "AppIconSky", appicon.Dusk: "AppIconDusk", appicon.Vermilion: "AppIconVermilion"}
	for i, name := range want {
		if i.Name() != name {
			t.Errorf("%s is named %q", i, i.Name())
		}
		if back, ok := appicon.IconNamed(name); !ok || back != i {
			t.Errorf("%q names %v", name, back)
		}
	}
	if _, ok := appicon.IconNamed("AppIconUnknown"); ok {
		t.Error("an unknown alternate icon is known")
	}
}
