package typingstats

import (
	"context"
	"encoding/json"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"

	"msime/settings-nsgo/internal/pages/typingstats/locales"
	"msime/settings-nsgo/internal/platform"
)

// Gate keeps Content unmounted until the phone's owner proved who they are with native.authenticate, so nothing behind it reads or uploads before then (statistics-authentication-gate.tsx). The host answers authenticated itself when its authentication setting is off or while its cooldown lasts, and unavailable when the device has no credential, which also opens the gate; a cancelled or failed prompt answers authenticated false and leaves the gate closed with a retry button. It asks once on entering, again after a press, and locks when the app goes to the background, asking again when it comes back.
type Gate struct {
	// Prompt is the line shown while locked, such as 验证身份后查看打字统计.
	Prompt string
	// Reason is the system prompt's reason, such as 查看打字统计.
	Reason  string
	Content func(cx *core.Scope) core.Node
	TestID  string
}

// Render implements core.Node.
func (g Gate) Render(cx *core.Scope) core.Node {
	shell := platform.Use(cx)
	colors := ui.ColorsOf(cx)
	authorized := core.NewSignal(cx, false)
	busy := core.NewSignal(cx, false)
	message := core.NewSignal(cx, "")
	generation := 0
	attempted := false
	var ctx context.Context
	cx.Run(func() { ctx = cx.Context() })
	authenticate := func() {
		if busy.GetUntracked() || authorized.GetUntracked() {
			return
		}
		generation++
		request := generation
		attempted = true
		busy.Set(true)
		message.Set("")
		go func() {
			passed, err := ask(ctx, shell, g.Reason)
			cx.Post(func() {
				if request != generation {
					return
				}
				busy.Set(false)
				if err != nil || !passed {
					message.Set(locales.GateFailed(cx))
					return
				}
				authorized.Set(true)
			})
		}()
	}
	lock := func() {
		generation++
		attempted = false
		authorized.Set(false)
		busy.Set(false)
		message.Set("")
	}
	lifecycle := core.NewMemo(cx, func() core.Lifecycle { return cx.Env().Lifecycle() })
	cx.Effect(func() {
		state := lifecycle.Get()
		core.Untracked(cx, func() bool {
			switch state {
			case core.LifecycleBackground:
				lock()
			case core.LifecycleActive:
				// The system's own prompt makes the app inactive, never background, so an answer that comes back finds the same generation.
				if !attempted {
					authenticate()
				}
			}
			return true
		})
	})
	cx.Cleanup(func() { generation++ })
	// The content is built once per unlock: the app turning inactive (a system sheet, the notification shade) must not rebuild it.
	unlocked := core.NewMemo(cx, func() bool { return authorized.Get() && lifecycle.Get() != core.LifecycleBackground })
	return core.Dynamic(func(cx *core.Scope) core.Node {
		if unlocked.Get() {
			return g.Content(cx)
		}
		prompt := ui.Textf(func() string {
			if m := message.Get(); m != "" {
				return m
			}
			return g.Prompt
		}, 14, ui.Regular, colors.Text)
		prompt.Role = core.RoleText
		prompt.TestID = testID(g.TestID, "prompt")
		button := core.Dynamic(func(cx *core.Scope) core.Node {
			text := locales.GateVerify(cx)
			if busy.Get() {
				text = locales.GateVerifying(cx)
			}
			return ui.Button{Text: text, Variant: ui.ButtonSecondary, TestID: testID(g.TestID, "verify"), Disabled: busy.Get, OnPress: authenticate}
		})
		return core.View{TestID: g.TestID, Style: core.Style{Gap: 12, Padding: core.All(16), AlignItems: core.AlignStart},
			Children: []core.Node{prompt, button}}
	})
}

// authentication is native.authenticate's answer (platform.NativeAuthenticate).
type authentication struct {
	Authenticated bool `json:"authenticated"`
	Unavailable   bool `json:"unavailable"`
}

// ask runs native.authenticate and reports whether the gate may open: the owner authenticated, or the device has no credential to ask for, which is when the original pages let the owner straight in (StatisticsAuthentication.swift passcodeNotSet, StatisticsAuthenticationPolicy.requiresAuthentication with an insecure keyguard). A dismissed or failed prompt answers authenticated false and keeps the gate closed, as does an answer that is not the documented shape.
func ask(ctx context.Context, shell platform.Shell, reason string) (bool, error) {
	if shell == nil || !shell.Can(platform.CanCallNative) {
		return false, platform.ErrUnavailable
	}
	res, err := shell.CallNative(ctx, platform.NativeAuthenticate, map[string]any{"reason": reason})
	if err != nil {
		return false, err
	}
	raw, err := json.Marshal(res)
	if err != nil {
		return false, err
	}
	var answer authentication
	if err := json.Unmarshal(raw, &answer); err != nil {
		return false, err
	}
	return answer.Authenticated || answer.Unavailable, nil
}

func testID(base, part string) string {
	if base == "" {
		return ""
	}
	return base + "-" + part
}
