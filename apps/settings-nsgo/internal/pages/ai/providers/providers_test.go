package providers_test

import (
	"encoding/json"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"msime/settings-nsgo/internal/hostenv"
	"msime/settings-nsgo/internal/pages/ai/aitest"
	"msime/settings-nsgo/internal/pages/ai/providers"
	"msime/settings-nsgo/internal/rust"
	"msime/settings-nsgo/internal/rust/rusttest"
)

func TestMain(m *testing.M) { nsgotest.Main(m) }

const storedSecret = "sk-stored-secret-value"

func TestASecretIsNeverShownAndOnlyReplacedOrCleared(t *testing.T) {
	var commits []string
	cleared := 0
	f := aitest.Start(t, aitest.Setup{}, func(cx *core.Scope) core.Node {
		stored := core.NewSignal(cx, storedSecret)
		return providers.Secret{Title: "API Key", TestID: "key",
			Stored:   func() bool { return stored.Get() != "" },
			OnCommit: func(v string) { commits = append(commits, v); stored.Set(v) },
			OnClear:  func() { cleared++; stored.Set("") }}
	})
	if text := f.App.Find("key-input").Text; text != "" {
		t.Fatalf("the field shows %q, want nothing of the stored secret", text)
	}
	for _, s := range f.App.Texts() {
		if strings.Contains(s, storedSecret) {
			t.Fatalf("the stored secret shows on the page: %q", s)
		}
	}
	f.WaitText("key-status", "已保存")
	f.App.Type("key-input", "sk-new\n")
	if len(commits) != 1 || commits[0] != "sk-new" {
		t.Fatalf("commits = %v", commits)
	}
	if text := f.App.Find("key-input").Text; text != "" {
		t.Fatalf("after the commit the field still holds %q", text)
	}
	f.App.Press("key-clear")
	if cleared != 1 {
		t.Fatalf("clear ran %d times", cleared)
	}
	f.WaitText("key-status", "未填写")
	f.App.WaitForGone("key-clear", time.Second)
}

// slowCheck is a check that answers only when released or cancelled, as one longer than 30 seconds does.
type slowCheck struct {
	mu       sync.Mutex
	params   []json.RawMessage
	release  chan struct{}
	canceled int
}

func (s *slowCheck) handle(c *rusttest.Core) {
	c.HandleJob(aitest.Ext(providers.MethodTest, rust.JobAllowed), func(job *rusttest.Job, params json.RawMessage) (any, error) {
		s.mu.Lock()
		s.params = append(s.params, params)
		release := s.release
		s.mu.Unlock()
		select {
		case <-job.Cancelled():
			s.mu.Lock()
			s.canceled++
			s.mu.Unlock()
			return nil, rusttest.Failf(providers.CodeCancelled, nil)
		case <-release:
			return map[string]any{"ok": false, "message": "腾讯云拒绝了凭据"}, nil
		}
	})
}

func TestALongCheckRunsAsAJobTheUserCanCancel(t *testing.T) {
	check := &slowCheck{release: make(chan struct{})}
	f := aitest.Start(t, aitest.Setup{Platform: hostenv.PlatformLinux, HostOptions: "/run/options.json", Core: check.handle}, func(cx *core.Scope) core.Node {
		id := core.NewSignal(cx, "AKID")
		return core.View{Children: []core.Node{
			providers.Test{Service: providers.ServiceTencent, Title: "测试腾讯云翻译配置", TestID: "test",
				Config: func() map[string]any { return map[string]any{"secret_id": id.Get()} }},
		}}
	})
	f.App.Press("test-button")
	// The page goes on while the check runs: the cancel shows, and nothing waits on the graph.
	f.App.WaitFor("test-cancel", 5*time.Second)
	f.App.Advance(31 * time.Second)
	if !f.App.Exists("test-cancel") {
		t.Fatal("the check stopped by itself")
	}
	f.App.Press("test-cancel")
	f.WaitText("test-problem", "已取消测试")
	f.App.WaitFor("test-button", 5*time.Second)
	check.mu.Lock()
	canceled, params := check.canceled, check.params
	check.mu.Unlock()
	if canceled != 1 || len(params) != 1 {
		t.Fatalf("cancelled %d of %d checks", canceled, len(params))
	}
	var sent struct {
		Service string         `json:"service"`
		Config  map[string]any `json:"config"`
		Options string         `json:"options"`
	}
	if err := json.Unmarshal(params[0], &sent); err != nil {
		t.Fatal(err)
	}
	if sent.Service != providers.ServiceTencent || sent.Config["secret_id"] != "AKID" || sent.Options != "/run/options.json" {
		t.Fatalf("sent %+v", sent)
	}

	close(check.release)
	f.App.Press("test-button")
	f.WaitText("test-problem", "腾讯云拒绝了凭据")
}

func TestLinuxCredentialsNeverComeBackAndSaveThroughTheFile(t *testing.T) {
	var saved []json.RawMessage
	var mu sync.Mutex
	status := map[string]any{"ai": []any{map[string]any{"provider": "deepseek", "endpoint": "https://api.deepseek.com/chat/completions", "model": "deepseek-chat"}},
		"aiInvalid": false, "tencent": nil, "tencentInvalid": false}
	setup := aitest.Setup{Platform: hostenv.PlatformLinux, Core: func(c *rusttest.Core) {
		c.Handle(aitest.Void(providers.MethodLinuxStatus), func(json.RawMessage) (any, error) { return status, nil })
		c.Handle(aitest.Ext(providers.MethodLinuxSaveTencent, rust.JobNever), func(params json.RawMessage) (any, error) {
			mu.Lock()
			saved = append(saved, params)
			mu.Unlock()
			var p struct {
				SecretKey string `json:"secret_key"`
			}
			_ = json.Unmarshal(params, &p)
			if strings.HasPrefix(p.SecretKey, "<") {
				return nil, rusttest.Failf("provider_credentials_invalid_secret", nil)
			}
			out := map[string]any{}
			for k, v := range status {
				out[k] = v
			}
			out["tencent"] = map[string]any{"region": "ap-shanghai"}
			return out, nil
		})
	}}
	var linux *providers.Linux
	f := aitest.Start(t, setup, func(cx *core.Scope) core.Node {
		linux = providers.NewLinux(cx)
		return providers.Actions{Linux: linux, Kind: providers.KindTencent, TestID: "actions",
			Stored: func() bool { s := linux.Status(); return s != nil && s.Tencent != nil },
			OnSave: func() {
				linux.Run(providers.KindTencent, providers.MethodLinuxSaveTencent, map[string]any{"secret_key": "<placeholder>", "region": "ap-shanghai"}, "saved", nil)
			}}
	})
	f.App.WaitUntil(5*time.Second, func() bool { _, ok := linux.AI("deepseek"); return ok })
	f.App.Press("actions-save")
	f.WaitText("actions-message", "凭据只能包含可见的 ASCII 字符")
	if f.App.Exists("actions-clear") {
		t.Fatal("清除凭据 shows without a stored credential")
	}
	mu.Lock()
	n := len(saved)
	mu.Unlock()
	if n != 1 {
		t.Fatalf("saved %d times", n)
	}
}
