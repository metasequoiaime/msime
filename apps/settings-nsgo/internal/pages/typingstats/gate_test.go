package typingstats_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
	"github.com/nsgo-dev/nsgo/ui"

	"msime/settings-nsgo/internal/pages/typingstats"
	"msime/settings-nsgo/internal/platform"
)

// hostShell is the phone shell as the app has it: native calls go to the embedding host over NSGo's host channel, here an nsgotest.Host.
type hostShell struct{ root *core.Scope }

func (s *hostShell) Can(c platform.Capability) bool              { return c == platform.CanCallNative }
func (s *hostShell) OpenPanel(context.Context, string) error     { return platform.ErrUnavailable }
func (s *hostShell) OpenLegacy(context.Context, string) error    { return platform.ErrUnavailable }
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

// gateHost answers native.authenticate with the answers given, in order, and counts the prompts.
type gateHost struct {
	mu      sync.Mutex
	answers []func(*core.HostCall)
	asked   int
}

func (g *gateHost) prompts() int {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.asked
}

func startGate(t *testing.T, answers ...func(*core.HostCall)) (*nsgotest.App, *gateHost) {
	t.Helper()
	g := &gateHost{answers: answers}
	h := core.NewHost()
	h.Handle(platform.NativeAuthenticate, func(call *core.HostCall) {
		g.mu.Lock()
		answer := g.answers[g.asked]
		g.asked++
		g.mu.Unlock()
		answer(call)
	})
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		platform.Provide(cx, &hostShell{root: cx})
		return typingstats.Gate{Prompt: "验证身份后查看打字统计", Reason: "查看打字统计", TestID: "gate",
			Content: func(cx *core.Scope) core.Node { return ui.Text("统计内容", 14, ui.Regular, ui.ColorsOf(cx).Text) }}
	}, nsgotest.Host(h), nsgotest.Environment(core.Environment{Locale: "zh-Hans", Idiom: core.IdiomPhone}))
	return app, g
}

func answer(v any) func(*core.HostCall) { return func(c *core.HostCall) { c.Resolve(v) } }

func TestADismissedPromptKeepsTheGateClosed(t *testing.T) {
	app, g := startGate(t,
		answer(map[string]any{"authenticated": false}),
		func(c *core.HostCall) { c.Reject(errors.New("LAError")) },
		answer(map[string]any{"authenticated": true}))
	app.WaitFor("text:未完成身份验证，请重试。", 5*time.Second)
	app.WaitUntil(5*time.Second, func() bool { return app.Enabled("gate-verify") })
	if app.Exists("text:统计内容") {
		t.Fatal("a dismissed prompt opened the gate")
	}
	app.Press("gate-verify")
	app.WaitUntil(5*time.Second, func() bool { return g.prompts() == 2 && app.Enabled("gate-verify") })
	if app.Exists("text:统计内容") {
		t.Fatal("a failed prompt opened the gate")
	}
	app.Press("gate-verify")
	app.WaitFor("text:统计内容", 5*time.Second)
}

func TestADeviceWithoutACredentialOpensTheGate(t *testing.T) {
	app, _ := startGate(t, answer(map[string]any{"authenticated": false, "unavailable": true}))
	app.WaitFor("text:统计内容", 5*time.Second)
}

func TestAnAnswerOfAnotherShapeKeepsTheGateClosed(t *testing.T) {
	app, _ := startGate(t, answer("yes"))
	app.WaitFor("text:未完成身份验证，请重试。", 5*time.Second)
	if app.Exists("text:统计内容") {
		t.Fatal("an answer that is not {authenticated} opened the gate")
	}
}
