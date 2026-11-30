package ai_test

import (
	"encoding/json"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/nsgotest"

	"msime/settings-nsgo/internal/hostenv"
	"msime/settings-nsgo/internal/pages/ai"
	"msime/settings-nsgo/internal/pages/ai/aitest"
	"msime/settings-nsgo/internal/pages/ai/providers"
	"msime/settings-nsgo/internal/pages/mcp"
	"msime/settings-nsgo/internal/rust"
	"msime/settings-nsgo/internal/rust/rusttest"
)

func TestMain(m *testing.M) { nsgotest.Main(m) }

var catalog = []map[string]any{
	{"id": "everyapi", "title": "EveryAPI", "endpoint": "https://api.everyapi.ai/v1/chat/completions", "model": "deepseek-v4-flash",
		"models": []string{"deepseek-v4-flash", "deepseek-v4-pro"}, "documentation": "https://everyapi.ai/models", "uses_token": true},
	{"id": "deepseek", "title": "DeepSeek", "endpoint": ai.DeepSeekEndpoint, "model": "deepseek-v4-flash",
		"models": []string{"deepseek-v4-flash", "deepseek-v4-pro"}, "documentation": "https://api-docs.deepseek.com/", "uses_token": true},
	{"id": "ollama", "title": "Ollama", "endpoint": "http://localhost:11434/v1/chat/completions", "model": "qwen3", "uses_token": false},
}

const origin = "https://api.deepseek.com:443"

// core serves what the page reads: the catalog, the endpoint check (an origin for https endpoints, a hint otherwise), the provider switch, the model list and the checks.
type core_ struct {
	mu      sync.Mutex
	updates []json.RawMessage
	models  []json.RawMessage
	tests   []json.RawMessage
	polish  []json.RawMessage
}

func (k *core_) serve(c *rusttest.Core) {
	c.Handle(aitest.Void(ai.MethodCatalog), func(json.RawMessage) (any, error) { return catalog, nil })
	c.Handle(aitest.Text(ai.MethodEndpointCheck, "endpoint"), func(params json.RawMessage) (any, error) {
		var endpoint string
		_ = json.Unmarshal(params, &endpoint)
		if strings.HasPrefix(endpoint, "https://") {
			host := strings.SplitN(strings.TrimPrefix(endpoint, "https://"), "/", 2)[0]
			return map[string]any{"origin": "https://" + host + ":443", "problem": nil, "hint": ""}, nil
		}
		return map[string]any{"origin": nil, "problem": "cleartext_public", "hint": "http:// 只能用于本机或局域网地址"}, nil
	})
	c.Handle(aitest.JSONMethod(ai.MethodProviderPatch, rust.JobNever), func(params json.RawMessage) (any, error) {
		k.mu.Lock()
		k.updates = append(k.updates, params)
		k.mu.Unlock()
		return map[string]any{"enabled": true, "provider": "everyapi", "endpoint": "https://api.everyapi.ai/v1/chat/completions",
			"model": "deepseek-v4-flash", "endpoints": map[string]any{"deepseek": "https://proxy.example/v1/chat/completions"}, "models": map[string]any{}}, nil
	})
	c.HandleJob(aitest.Ext(providers.MethodModels, rust.JobAllowed), func(_ *rusttest.Job, params json.RawMessage) (any, error) {
		k.mu.Lock()
		k.models = append(k.models, params)
		k.mu.Unlock()
		return []string{"deepseek-chat", "deepseek-reasoner"}, nil
	})
	c.HandleJob(aitest.Ext(providers.MethodTest, rust.JobAllowed), func(_ *rusttest.Job, params json.RawMessage) (any, error) {
		k.mu.Lock()
		k.tests = append(k.tests, params)
		k.mu.Unlock()
		return map[string]any{"ok": true, "message": "配置可用。"}, nil
	})
	c.HandleJob(aitest.Ext(providers.MethodPolish, rust.JobAllowed), func(_ *rusttest.Job, params json.RawMessage) (any, error) {
		k.mu.Lock()
		k.polish = append(k.polish, params)
		k.mu.Unlock()
		return "润色后的文字", nil
	})
}

func (k *core_) last(list *[]json.RawMessage) map[string]any {
	k.mu.Lock()
	defer k.mu.Unlock()
	if len(*list) == 0 {
		return nil
	}
	var out map[string]any
	_ = json.Unmarshal((*list)[len(*list)-1], &out)
	return out
}

func doc(token string) map[string]any {
	return map[string]any{"ai_assistant": map[string]any{"enabled": true, "provider": "deepseek", "model": "deepseek-v4-flash",
		"endpoint": ai.DeepSeekEndpoint, "candidate_limit": 3, "token": "legacy", "tokens": map[string]any{origin: token},
		"endpoints": map[string]any{}, "models": map[string]any{}, "thinking": "disabled", "prompt_id": "custom_1",
		"prompt_custom_1": "", "prompt_custom_2": "", "prompt_custom_3": ""}}
}

func TestTheStoredTokenNeverShowsAndATypedOneIsStoredUnderTheOrigin(t *testing.T) {
	k := &core_{}
	f := aitest.Start(t, aitest.Setup{Doc: doc("sk-secret-token"), Core: k.serve}, ai.Assistance)
	f.WaitText("ai-token-status", "服务地址：https://api.deepseek.com")
	f.WaitText("ai-token-status", "已保存")
	if f.App.Find("ai-token-input").Text != "" {
		t.Fatal("the token field shows the stored token")
	}
	for _, s := range f.App.Texts() {
		if strings.Contains(s, "sk-secret-token") {
			t.Fatalf("the stored token shows: %q", s)
		}
	}
	f.App.Type("ai-token-input", "sk-new-token\n")
	f.Saved("ai_assistant.tokens", map[string]any{origin: "sk-new-token"})
	f.Saved("ai_assistant.token", "")

	// The check sends the token the page holds, where the shell sends the request itself.
	f.App.Press("ai-test-button")
	f.WaitText("ai-test-status", "配置可用")
	sent := k.last(&k.tests)
	config, _ := sent["config"].(map[string]any)
	if sent["service"] != providers.ServiceAI || config["token"] != "sk-new-token" || config["model"] != "deepseek-v4-flash" {
		t.Fatalf("check sent %v", sent)
	}
}

func TestSwitchingTheProviderAppliesTheCoresPatch(t *testing.T) {
	k := &core_{}
	f := aitest.Start(t, aitest.Setup{Doc: doc(""), Core: k.serve}, ai.Assistance)
	f.WaitCall(ai.MethodCatalog, 1)
	f.App.Advance(100 * time.Millisecond)
	f.Choose("ai-provider-select", "EveryAPI")
	f.Saved("ai_assistant.provider", "everyapi")
	f.Saved("ai_assistant.endpoints", map[string]any{"deepseek": "https://proxy.example/v1/chat/completions"})
	sent := k.last(&k.updates)
	current, _ := sent["current"].(map[string]any)
	if sent["provider"] != "everyapi" || current["provider"] != "deepseek" || current["endpoint"] != ai.DeepSeekEndpoint {
		t.Fatalf("provider update sent %v", sent)
	}
	if _, token := current["token"]; token {
		t.Fatal("the provider switch carries the token")
	}
}

func TestEditingTheEndpointKeepsTheProvidersSlot(t *testing.T) {
	k := &core_{}
	f := aitest.Start(t, aitest.Setup{Doc: doc(""), Core: k.serve}, ai.Assistance)
	f.App.Clear("ai-endpoint-input")
	f.App.Type("ai-endpoint-input", "http://203.0.113.5/v1/chat/completions\n")
	f.Saved("ai_assistant.endpoint", "http://203.0.113.5/v1/chat/completions")
	f.Saved("ai_assistant.endpoints", map[string]any{"deepseek": "http://203.0.113.5/v1/chat/completions"})
	f.WaitText("ai-endpoint-hint", "http:// 只能用于本机或局域网地址")
	if f.App.Enabled("ai-token-input") {
		t.Fatal("a token can be entered for an endpoint without a usable origin")
	}
	f.App.Clear("ai-endpoint-input")
	f.App.Type("ai-endpoint-input", ai.DeepSeekEndpoint+"\n")
	// The catalog default is no custom value, so the slot goes.
	f.Saved("ai_assistant.endpoints", map[string]any{})
}

func TestFetchedModelsReplaceAModelTheServiceLacks(t *testing.T) {
	k := &core_{}
	f := aitest.Start(t, aitest.Setup{Doc: doc("sk-a"), Core: k.serve}, ai.Assistance)
	f.WaitText("ai-token-status", "已保存")
	f.App.Press("ai-models-fetch")
	f.WaitText("ai-models-status", "已获取 2 个可用模型。")
	f.Saved("ai_assistant.model", "deepseek-chat")
	sent := k.last(&k.models)
	if sent["token"] != "sk-a" || sent["provider"] != "deepseek" || sent["endpoint"] != ai.DeepSeekEndpoint {
		t.Fatalf("models request %v", sent)
	}
	f.App.Press("ai-model-select")
	f.App.WaitFor(`role:option "deepseek-reasoner"`, 5*time.Second)
}

func TestLinuxKeepsTheTokenInTheProviderFile(t *testing.T) {
	k := &core_{}
	var mu sync.Mutex
	var saves []json.RawMessage
	setup := aitest.Setup{Platform: hostenv.PlatformLinux, Doc: doc(""), HostOptions: "/run/options.json", Core: func(c *rusttest.Core) {
		k.serve(c)
		c.Handle(aitest.Void(providers.MethodLinuxStatus), func(json.RawMessage) (any, error) {
			return map[string]any{"ai": []any{map[string]any{"provider": "deepseek", "endpoint": "https://old.example/v1", "model": "old"}}, "aiInvalid": false}, nil
		})
		c.Handle(aitest.Ext(providers.MethodLinuxSaveAI, rust.JobNever), func(params json.RawMessage) (any, error) {
			mu.Lock()
			saves = append(saves, params)
			mu.Unlock()
			return map[string]any{"ai": []any{map[string]any{"provider": "deepseek", "endpoint": ai.DeepSeekEndpoint, "model": "deepseek-v4-flash"}}}, nil
		})
	}}
	f := aitest.Start(t, setup, ai.Assistance)
	f.WaitText("ai-token-status", "已保存的凭据绑定 https://old.example/v1（old）")
	// Rebinding needs no token: the stored one stays. Saving waits for the endpoint's origin, which the core checks after the provider file's status has shown.
	f.App.WaitUntil(5*time.Second, func() bool { return f.App.Enabled("ai-credential-save") })
	f.App.Press("ai-credential-save")
	f.WaitText("ai-credential-message", "凭据已保存")
	f.WaitText("ai-token-status", "已保存，留空则保留原凭据")
	mu.Lock()
	var sent map[string]any
	_ = json.Unmarshal(saves[len(saves)-1], &sent)
	mu.Unlock()
	if _, ok := sent["token"]; ok || sent["endpoint"] != ai.DeepSeekEndpoint {
		t.Fatalf("save sent %v", sent)
	}
	f.App.Type("ai-token-input", "sk-typed")
	f.App.Press("ai-credential-save")
	f.App.WaitUntil(5*time.Second, func() bool { mu.Lock(); defer mu.Unlock(); return len(saves) == 2 })
	f.App.WaitUntil(5*time.Second, func() bool { return f.App.Find("ai-token-input").Text == "" })
	mu.Lock()
	_ = json.Unmarshal(saves[1], &sent)
	mu.Unlock()
	if sent["token"] != "sk-typed" {
		t.Fatalf("save sent %v", sent)
	}
	// Models and checks go through the provider, without a token.
	f.App.Press("ai-models-fetch")
	f.WaitText("ai-models-status", "已获取 2 个可用模型。")
	if m := k.last(&k.models); m["token"] != nil || m["options"] != "/run/options.json" {
		t.Fatalf("models request %v", m)
	}
	f.App.Press("ai-test-button")
	f.WaitText("ai-test-status", "配置可用")
	if c, _ := k.last(&k.tests)["config"].(map[string]any); c["token"] != nil {
		t.Fatalf("Linux check sent a token: %v", c)
	}
}

func TestTheProxyAddressIsCheckedBeforeItIsSaved(t *testing.T) {
	k := &core_{}
	f := aitest.Start(t, aitest.Setup{Doc: doc(""), Core: k.serve}, ai.Assistance)
	f.Choose("proxy-mode-select", "使用自定义 HTTP 代理")
	f.Saved("network.proxy_mode", "custom")
	f.App.Type("proxy-server-input", "user@127.0.0.1:7890\n")
	f.WaitText("proxy-server-problem", "代理地址不能带用户名或密码。")
	f.App.Clear("proxy-server-input")
	f.App.Type("proxy-server-input", "127.0.0.1:7890\n")
	f.Saved("network.proxy_server", "127.0.0.1:7890")
}

func TestPhonesPolishAndHaveNoProxy(t *testing.T) {
	k := &core_{}
	f := aitest.Start(t, aitest.Setup{Platform: hostenv.PlatformAndroid, Doc: doc("sk-a"), Core: k.serve}, ai.Assistance)
	if f.App.Exists("network-group") || f.App.Exists("ai-test") {
		t.Fatal("a phone shows the proxy or the desktop check")
	}
	f.WaitText("ai-token-status", "已保存")
	f.App.Type("polish-input-input", "原文")
	f.App.Press("polish-send")
	f.WaitText("polish-output", "润色后的文字")
	if p := k.last(&k.polish); p["prompt"] != ai.PolishTestPrompt || p["text"] != "原文" || p["token"] != "sk-a" {
		t.Fatalf("polish sent %v", p)
	}
	f.App.Press("polish-copy")
	if f.App.Clipboard != "润色后的文字" {
		t.Fatalf("copied %q", f.App.Clipboard)
	}
}

func TestDesktopPageOpensTheConnectionOnTheMCPRoute(t *testing.T) {
	k := &core_{}
	route, _ := hostenv.ParseRoute("settings:mcp")
	f := aitest.Start(t, aitest.Setup{Doc: doc(""), Route: route, Core: func(c *rusttest.Core) {
		k.serve(c)
		c.Handle(aitest.JSONMethod(mcp.MethodStatus, rust.JobNever), func(json.RawMessage) (any, error) {
			config := `{"mcpServers": {"msime": {"command": "/Applications/MSIME.app/Contents/MacOS/msime-mcp", "args": ["--options", "/state/runtime-options.json"]}}}`
			return map[string]any{"command": "/Applications/MSIME.app/Contents/MacOS/msime-mcp", "installed": true, "options": "/state/runtime-options.json",
				"config": config, "clients": []any{}}, nil
		})
	}}, ai.New)
	f.App.WaitFor("tab-"+ai.TabConnection, 5*time.Second)
	f.WaitText("mcp-command", "claude mcp add --scope user msime -- /Applications/MSIME.app/Contents/MacOS/msime-mcp --options /state/runtime-options.json --allow-write --allow-dictionary-read")
	f.App.Press("tab-" + ai.TabAssistance)
	f.App.WaitFor("ai-enabled", 5*time.Second)
}

func TestTheProvidersDocumentationOpensInTheBrowser(t *testing.T) {
	k := &core_{}
	sh := &aitest.Shell{CanURL: true}
	f := aitest.Start(t, aitest.Setup{Doc: doc(""), Shell: sh, Core: k.serve}, ai.Assistance)
	f.App.WaitFor("ai-documentation-open", 5*time.Second)
	f.App.Press("ai-documentation-open")
	f.App.WaitUntil(5*time.Second, func() bool { return len(sh.URLs()) == 1 })
	if got := sh.URLs()[0]; got != "https://api-docs.deepseek.com/" {
		t.Fatalf("opened %q", got)
	}
}
