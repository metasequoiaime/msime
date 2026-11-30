package blockedauthors_test

import (
	"context"
	"encoding/json"
	"sync"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"msime/settings-nsgo/internal/caps"
	"msime/settings-nsgo/internal/hostenv"
	"msime/settings-nsgo/internal/pages/blockedauthors"
	"msime/settings-nsgo/internal/platform"
	"msime/settings-nsgo/internal/rust"
	"msime/settings-nsgo/internal/rust/rusttest"
	"msime/settings-nsgo/internal/shell"
)

func TestMain(m *testing.M) { nsgotest.Main(m) }

type noShell struct{}

func (noShell) Can(platform.Capability) bool                { return false }
func (noShell) OpenPanel(context.Context, string) error     { return platform.ErrUnavailable }
func (noShell) OpenLegacy(context.Context, string) error    { return platform.ErrUnavailable }
func (noShell) OpenURL(context.Context, string) error       { return platform.ErrUnavailable }
func (noShell) OpenDirectory(context.Context, string) error { return platform.ErrUnavailable }
func (noShell) CallNative(context.Context, string, any) (any, error) {
	return nil, platform.ErrUnavailable
}

const accountDir = "/state/account"

type fixture struct {
	app      *nsgotest.App
	mu       sync.Mutex
	requests []map[string]any
	answer   func(op string, action map[string]any) (any, error)
}

func (f *fixture) ops(op string) []map[string]any {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []map[string]any
	for _, r := range f.requests {
		if a, _ := r["action"].(map[string]any); a["operation"] == op {
			out = append(out, r)
		}
	}
	return out
}

func (f *fixture) setAnswer(fn func(op string, action map[string]any) (any, error)) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.answer = fn
}

func start(t *testing.T, platformName string, answer func(op string, action map[string]any) (any, error)) *fixture {
	t.Helper()
	mobile := hostenv.IsMobile(platformName)
	f := &fixture{answer: answer}
	c := rusttest.New(rusttest.Options{Platform: platformName})
	request := []rust.Arg{{Name: "request", Enc: rust.EncJSON}}
	c.HandleJob(rust.Method{Name: "community", Shape: "buf", Args: request, Ret: "envelope", Job: rust.JobAllowed, Store: true}, func(_ *rusttest.Job, params json.RawMessage) (any, error) {
		var req map[string]any
		_ = json.Unmarshal(params, &req)
		a, _ := req["action"].(map[string]any)
		op, _ := a["operation"].(string)
		f.mu.Lock()
		f.requests = append(f.requests, req)
		fn := f.answer
		f.mu.Unlock()
		return fn(op, a)
	})
	c.Handle(rust.Method{Name: "account", Shape: "buf", Args: request, Ret: "envelope", Store: true}, func(json.RawMessage) (any, error) { return map[string]any{"user": nil}, nil })
	paths := hostenv.Paths{PreferencesDirectory: "/state/prefs"}
	if !mobile {
		paths.AccountDirectory = accountDir
	}
	f.app = nsgotest.Start(t, func(cx *core.Scope) core.Node {
		client, err := rust.NewClient(context.Background(), c, rust.Options{Graph: cx, PollWait: 200 * time.Millisecond})
		if err != nil {
			t.Fatalf("NewClient: %v", err)
		}
		cx.Cleanup(func() { _ = client.Close() })
		shell.Provide(cx, shell.Deps{Env: hostenv.Env{Platform: platformName, Mobile: mobile}, Paths: paths, Client: client, Shell: noShell{},
			Caps: caps.Caps{Platform: platformName, Mobile: mobile, Shell: noShell{}}})
		return blockedauthors.New(cx)
	}, nsgotest.Environment(core.Environment{Locale: "zh-Hans"}))
	return f
}

const (
	blockA = "11111111-1111-4111-8111-111111111111"
	blockB = "22222222-2222-4222-8222-222222222222"
)

func list(op string, _ map[string]any) (any, error) {
	switch op {
	case "block_list":
		return []any{
			map[string]any{"id": blockA, "name": "甲", "created_at": "2026-03-04T05:06:07Z"},
			map[string]any{"id": blockB, "name": "乙", "created_at": "not a time"},
		}, nil
	case "unblock":
		return nil, nil
	}
	return nil, rusttest.Failf("community_invalid", nil)
}

func TestTheListShowsEachAuthorAndTheDayAndUnblocks(t *testing.T) {
	f := start(t, hostenv.PlatformWindows, list)
	f.app.WaitFor("block-"+blockA, 5*time.Second)
	if req := f.ops("block_list")[0]; req["directory"] != accountDir {
		t.Fatalf("block_list request %v", req)
	}
	if !f.app.Exists("block-" + blockA + " >> text:" + blockedauthors.Day("2026-03-04T05:06:07Z")) {
		t.Errorf("the day is not shown: %v", f.app.Texts())
	}
	if f.app.Exists("block-" + blockB + "-status") {
		t.Error("an unreadable time shows a day")
	}
	if f.app.Find("label:取消屏蔽 甲") == nil {
		t.Error("the unblock button is not named after the author")
	}
	f.app.Press("unblock-" + blockA)
	f.app.WaitForGone("block-"+blockA, 5*time.Second)
	if a, _ := f.ops("unblock")[0]["action"].(map[string]any); a["id"] != blockA {
		t.Errorf("unblock action %v", a)
	}
	f.app.Press("unblock-" + blockB)
	f.app.WaitFor("blocks-empty", 5*time.Second)
}

func TestAFailedUnblockKeepsTheRowAndSaysWhy(t *testing.T) {
	f := start(t, hostenv.PlatformLinux, list)
	f.app.WaitFor("block-"+blockA, 5*time.Second)
	f.setAnswer(func(op string, a map[string]any) (any, error) {
		if op == "unblock" {
			return nil, rusttest.Failf("community_unauthorized", nil)
		}
		return list(op, a)
	})
	f.app.Press("unblock-" + blockA)
	f.app.WaitFor("text:登录水杉账号后才能屏蔽作者。", 5*time.Second)
	f.app.WaitFor("blocks-error-login", 5*time.Second)
	if !f.app.Exists("block-" + blockA) {
		t.Error("the row went after a failed unblock")
	}
}

func TestAListThatCannotBeReadOffersARetryOrTheSignIn(t *testing.T) {
	failing := func(string, map[string]any) (any, error) { return nil, rusttest.Failf("community_network", nil) }
	f := start(t, hostenv.PlatformAndroid, failing)
	f.app.WaitFor("text:暂时无法读取已屏蔽的作者，请重试。", 5*time.Second)
	if req := f.ops("block_list")[0]; req["directory"] != nil {
		t.Errorf("a phone named a directory: %v", req)
	}
	f.setAnswer(list)
	f.app.Press("blocks-retry")
	f.app.WaitFor("block-"+blockA, 5*time.Second)

	g := start(t, hostenv.PlatformMacOS, func(string, map[string]any) (any, error) { return nil, rusttest.Failf("community_unauthorized", nil) })
	g.app.WaitFor("blocks-error-login", 5*time.Second)
}

func TestNoBlocksSaysHowToBlock(t *testing.T) {
	f := start(t, hostenv.PlatformIOS, func(op string, _ map[string]any) (any, error) { return []any{}, nil })
	f.app.WaitFor("text:没有屏蔽任何作者。在社区作品详情里点「屏蔽作者」，就不会再看到这位作者的作品。", 5*time.Second)
}
