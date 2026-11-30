package providers

import (
	"context"
	"encoding/json"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"

	"msime/settings-nsgo/internal/hostenv"
	"msime/settings-nsgo/internal/pages/ai/providers/locales"
	"msime/settings-nsgo/internal/rust"
	"msime/settings-nsgo/internal/widgets/row"
)

// The check services the pages test (ApiCredentialTestService).
const (
	ServiceTencent  = "translation.tencent"
	ServiceNiuTrans = "translation.niutrans"
	ServiceCustom   = "translation.custom"
	ServiceAITrans  = "translation.ai"
	ServiceAI       = "ai.assistant"
)

// Result is what a check answered: {ok, message}, the message the line under the row shows. It never carries the provider's reply or the credential.
type Result struct {
	OK      bool   `json:"ok"`
	Message string `json:"message"`
}

// Test is the 「测试配置」 row of a service: it runs one check of the configuration the page shows now, as a job of providers.test_api_credential, which can take up to about 45 seconds without holding the page, and offers 取消测试 while it runs. A result shows while the configuration is the one it was for, as credential-test-section.tsx compares signatures.
type Test struct {
	Service string
	// Title names the row and its button, such as 测试 AI 辅助配置.
	Title    string
	Config   func() map[string]any
	Disabled func() bool
	TestID   string
}

func (t Test) id(part string) string {
	if t.TestID == "" {
		return ""
	}
	return t.TestID + "-" + part
}

type testState struct {
	signature string
	busy      bool
	result    Result
	// failed is a message the check could not answer with (no provider, cancelled).
	failed string
	job    *rust.Job
	run    int
	// stop is a cancel pressed before the job's handle came back.
	stop bool
}

// signature is the configuration as one comparable string.
func signature(config map[string]any) string {
	b, err := json.Marshal(config)
	if err != nil {
		return ""
	}
	return string(b)
}

// Render implements core.Node.
func (t Test) Render(cx *core.Scope) core.Node {
	client := rust.Use(cx)
	if client == nil || !client.Has(MethodTest) {
		return core.View{}
	}
	options := hostenv.Use(cx).HostOptions
	state := core.NewSignal(cx, testState{})
	current := func() string { return signature(t.Config()) }
	shown := func() (testState, bool) {
		s := state.Get()
		return s, s.signature != "" && s.signature == current()
	}
	cancel := func(job *rust.Job) {
		go func() {
			ctx, stop := context.WithTimeout(context.Background(), 5*time.Second)
			defer stop()
			_, _ = job.Cancel(ctx)
		}()
	}
	// The owner cancels a check still running when the row goes, also one whose job.start was still in flight.
	owner := rust.NewOwner(cx)
	start := func() {
		prev := state.GetUntracked()
		if prev.job != nil {
			cancel(prev.job)
		}
		config := core.Untracked(cx, t.Config)
		params := map[string]any{"service": t.Service, "config": config}
		if options != "" {
			params["options"] = options
		}
		run := prev.run + 1
		state.Set(testState{signature: signature(config), busy: true, run: run})
		var out Result
		rust.Do(cx, func(ctx context.Context) error {
			job, err := owner.Start(client, MethodTest, params)
			if err != nil {
				return err
			}
			cx.Post(func() {
				s := state.GetUntracked()
				if s.run != run {
					cancel(job)
					return
				}
				s.job = job
				state.Set(s)
				if s.stop {
					cancel(job)
				}
			})
			return job.Wait(ctx, &out)
		}, func(err error) {
			s := state.GetUntracked()
			if s.run != run {
				return
			}
			s.busy, s.job = false, nil
			switch {
			case err == nil:
				s.result = out
			case Cancelled(err):
				s.failed = locales.TestCancelled(cx)
			default:
				s.failed = locales.TestFailed(cx)
			}
			state.Set(s)
		})
	}
	busy := func() bool {
		s, ok := shown()
		return ok && s.busy
	}
	status := func() string {
		if s, ok := shown(); ok && !s.busy && s.failed == "" && s.result.OK {
			return s.result.Message
		}
		return ""
	}
	problem := func() string {
		s, ok := shown()
		switch {
		case !ok || s.busy:
			return ""
		case s.failed != "":
			return s.failed
		case !s.result.OK:
			return s.result.Message
		}
		return ""
	}
	control := core.Dynamic(func(cx *core.Scope) core.Node {
		if busy() {
			return core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 8}, Children: []core.Node{
				ui.Spinner{Size: 14},
				ui.Button{Text: locales.TestCancel(cx), Variant: ui.ButtonSecondary, Size: ui.SizeSmall, TestID: t.id("cancel"),
					OnPress: func() {
						s := state.GetUntracked()
						if s.job != nil {
							cancel(s.job)
							return
						}
						s.stop = true
						state.Set(s)
					}},
			}}
		}
		return ui.Button{Text: locales.TestButton(cx), Label: t.Title, Variant: ui.ButtonSecondary, Size: ui.SizeSmall, TestID: t.id("button"),
			Disabled: t.Disabled, OnPress: start}
	})
	return row.Row{Title: t.Title, Status: status, Problem: problem, TestID: t.TestID, Control: control}
}
