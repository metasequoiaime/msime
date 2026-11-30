//go:build bridge

package ai_test

// The AI, MCP, chat and expression pages' methods against the real Rust core through crates/host-bridge (see internal/rust/bridge_test.go for how to build it): their contracts as dispatch.describe reports them, and the answers that need no network.

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"msime/settings-nsgo/internal/hostenv"
	"msime/settings-nsgo/internal/pages/ai"
	"msime/settings-nsgo/internal/pages/ai/providers"
	"msime/settings-nsgo/internal/pages/chat"
	"msime/settings-nsgo/internal/pages/expression"
	"msime/settings-nsgo/internal/pages/mcp"
	"msime/settings-nsgo/internal/rust"
)

func bridge(t *testing.T) rust.Transport {
	t.Helper()
	p := os.Getenv(hostenv.EnvBridge)
	if p == "" || !filepath.IsAbs(p) {
		t.Fatalf("%s must be the absolute path of msime-host-bridge", hostenv.EnvBridge)
	}
	// The first TempDir of a test registers the removal of all of them. Made before the bridge, that removal runs after the bridge is closed, which keeps writing into them until it exits.
	t.TempDir()
	tr, err := rust.OpenBridge(p)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = tr.Close() })
	return tr
}

// call calls method and decodes the envelope's value into out, returning the error code of a failed one.
func call(t *testing.T, tr rust.Transport, method string, params any, out any) string {
	t.Helper()
	raw, err := json.Marshal(params)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	reply, err := tr.Call(ctx, method, raw)
	if err != nil {
		t.Fatal(err)
	}
	var env struct {
		OK    bool            `json:"ok"`
		Value json.RawMessage `json:"value"`
		Error string          `json:"error"`
	}
	if err := json.Unmarshal(reply, &env); err != nil {
		t.Fatalf("%s: %s", method, reply)
	}
	if !env.OK {
		return env.Error
	}
	if out != nil {
		if err := json.Unmarshal(env.Value, out); err != nil {
			t.Fatalf("%s value %s: %v", method, env.Value, err)
		}
	}
	return ""
}

func TestBridgeMethodsMatchTheirDescription(t *testing.T) {
	tr := bridge(t)
	var d rust.Describe
	if code := call(t, tr, "dispatch.describe", nil, &d); code != "" {
		t.Fatal(code)
	}
	request := []rust.Arg{{Name: "request", Enc: rust.EncJSON}}
	specs := append(providers.Specs(runtime.GOOS == "linux"),
		rust.Spec{Name: ai.MethodCatalog, Args: []rust.Arg{}, Job: rust.JobNever},
		rust.Spec{Name: ai.MethodProviderPatch, Args: request, Job: rust.JobNever},
		rust.Spec{Name: ai.MethodEndpointCheck, Args: []rust.Arg{{Name: "endpoint", Enc: rust.EncText}}, Job: rust.JobNever},
		rust.Spec{Name: expression.MethodEndpointIssue, Args: []rust.Arg{{Name: "endpoint", Enc: rust.EncText}}, Job: rust.JobNever},
		rust.Spec{Name: mcp.MethodStatus, Args: request, Job: rust.JobNever},
		rust.Spec{Name: mcp.MethodInstall, Args: request, Job: rust.JobAllowed},
		rust.Spec{Name: chat.MethodStream, Args: request, Job: rust.JobRequired},
		rust.Spec{Name: "account_chat_cancel", Args: request, Job: rust.JobNever},
		rust.Spec{Name: chat.MethodAccount, Args: request, Job: rust.JobAllowed},
		rust.Spec{Name: expression.MethodLocalCatalog, Args: []rust.Arg{}, Job: rust.JobNever},
		rust.Spec{Name: expression.MethodLocalSettings, Args: request, Job: rust.JobNever},
		rust.Spec{Name: expression.MethodLocalTranslate, Args: request, Job: rust.JobRequired},
		rust.Spec{Name: expression.MethodResourcePackInstall, Args: request, Job: rust.JobRequired},
	)
	if runtime.GOOS == "darwin" {
		specs = append(specs,
			rust.Spec{Name: expression.MethodOnDeviceLanguages, Args: []rust.Arg{}, Job: rust.JobNever},
			rust.Spec{Name: expression.MethodOpenLanguages, Args: []rust.Arg{}, Job: rust.JobNever})
	}
	if err := rust.CheckMethods(d, specs...); err != nil {
		t.Fatal(err)
	}
}

func TestBridgeAnswersWithoutTheNetwork(t *testing.T) {
	tr := bridge(t)
	var catalog ai.Catalog
	if code := call(t, tr, ai.MethodCatalog, nil, &catalog); code != "" {
		t.Fatal(code)
	}
	deepseek, ok := catalog.Lookup("deepseek")
	if !ok || deepseek.Endpoint != ai.DeepSeekEndpoint || !deepseek.UsesToken || catalog.UsesToken("ollama") {
		t.Fatalf("catalog %+v", catalog)
	}

	var check ai.EndpointCheck
	if code := call(t, tr, ai.MethodEndpointCheck, ai.DeepSeekEndpoint, &check); code != "" || check.Origin == nil || *check.Origin != "https://api.deepseek.com:443" {
		t.Fatalf("endpoint check %q %+v", code, check)
	}
	if code := call(t, tr, ai.MethodEndpointCheck, "http://203.0.113.5/v1", &check); code != "" || check.Origin != nil || check.Hint == "" {
		t.Fatalf("public cleartext check %q %+v", code, check)
	}

	// The switch patch is what the page writes, and the page's slot rule agrees with the core's.
	a := ai.AssistantOf(map[string]any{"enabled": true, "provider": "deepseek", "endpoint": "https://proxy.example/v1/chat/completions", "model": "deepseek-v4-pro"})
	var patch map[string]any
	if code := call(t, tr, ai.MethodProviderPatch, map[string]any{"provider": "openai", "current": a.ProviderFields()}, &patch); code != "" {
		t.Fatal(code)
	}
	endpoints, _ := patch["endpoints"].(map[string]any)
	if patch["provider"] != "openai" || endpoints["deepseek"] != "https://proxy.example/v1/chat/completions" {
		t.Fatalf("patch %v", patch)
	}

	var issue struct {
		Issue string `json:"issue"`
	}
	if code := call(t, tr, expression.MethodEndpointIssue, "", &issue); code != "" || issue.Issue != "请填写完整的接口地址。" {
		t.Fatalf("empty endpoint %q %+v", code, issue)
	}

	// An incomplete configuration is answered before any request, directly or as a job.
	var result providers.Result
	params := map[string]any{"service": providers.ServiceCustom, "config": map[string]any{"endpoint": "", "api_key": ""}}
	if runtime.GOOS != "linux" {
		if code := call(t, tr, providers.MethodTest, params, &result); code != "" || result.OK || result.Message == "" {
			t.Fatalf("direct check %q %+v", code, result)
		}
	}
	var started struct {
		Job uint64 `json:"job"`
	}
	if code := call(t, tr, "job.start", map[string]any{"method": providers.MethodTest, "params": params}, &started); code != "" {
		t.Fatal(code)
	}
	deadline := time.Now().Add(10 * time.Second)
	for {
		var envelope map[string]any
		code := call(t, tr, "job.result", map[string]any{"job": started.Job}, &envelope)
		if code == "" {
			if runtime.GOOS != "linux" && (envelope["ok"] != true) {
				t.Fatalf("job result %v", envelope)
			}
			break
		}
		if code != rust.CodeJobPending || time.Now().After(deadline) {
			t.Fatalf("job result %q", code)
		}
		time.Sleep(20 * time.Millisecond)
	}
	if code := call(t, tr, providers.MethodModels, map[string]any{"provider": "deepseek", "endpoint": "https://a.example/v1", "options": "relative"}, nil); code != rust.CodeInvalidParams {
		t.Fatalf("relative options answered %q", code)
	}

	var local expression.LocalCatalog
	if code := call(t, tr, expression.MethodLocalCatalog, nil, &local); code != "" || local.Pack != "local-translation" || len(local.Languages) == 0 {
		t.Fatalf("local catalog %q %+v", code, local)
	}
	if !strings.HasPrefix(local.Source, "https://") {
		t.Fatalf("local source %q", local.Source)
	}
}
