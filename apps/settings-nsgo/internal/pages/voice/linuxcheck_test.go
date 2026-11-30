package voice_test

import (
	"encoding/json"
	"strings"
	"sync"
	"testing"

	"msime/settings-nsgo/internal/hostenv"
	"msime/settings-nsgo/internal/pages/ai/providers"
	"msime/settings-nsgo/internal/rust"
	"msime/settings-nsgo/internal/rust/rusttest"
)

// linuxChecks answers providers.test_api_credential as the Linux voice service does over voice.sock, recording each job.start request.
type linuxChecks struct {
	mu       sync.Mutex
	requests []map[string]any
}

func (l *linuxChecks) serve(t *testing.T) func(c *rusttest.Core) {
	return func(c *rusttest.Core) {
		c.HandleJob(rust.Method{Name: providers.MethodTest, Shape: "multi", Ret: "envelope", Job: rust.JobAllowed},
			func(_ *rusttest.Job, raw json.RawMessage) (any, error) {
				req := decode(t, raw)
				l.mu.Lock()
				l.requests = append(l.requests, req)
				l.mu.Unlock()
				if req["service"] == "voice.polish" {
					return map[string]any{"ok": false, "message": "语音服务没有润色凭据"}, nil
				}
				return map[string]any{"ok": true, "message": "语音识别配置可用"}, nil
			})
	}
}

func (l *linuxChecks) last(t *testing.T) map[string]any {
	t.Helper()
	l.mu.Lock()
	defer l.mu.Unlock()
	if len(l.requests) == 0 {
		t.Fatal("no check was started")
	}
	return l.requests[len(l.requests)-1]
}

func (l *linuxChecks) count() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.requests)
}

func TestLinuxChecksGoToTheVoiceService(t *testing.T) {
	checks := &linuxChecks{}
	f := start(t, options{platform: hostenv.PlatformLinux, hostOptions: "/run/msime/options.json", core: checks.serve(t), doc: map[string]any{"voice_input": map[string]any{
		"asr_provider": "doubao", "doubao_auth_mode": "legacy", "asr_resource_id": "volc.bigasr.sauc.duration", "doubao_enable_ddc": true,
		"doubao_enable_punc": false, "asr_token": "never-sent", "polish_text": true, "polish_provider": "deepseek", "polish_model": "deepseek-chat"}}})
	f.openService()
	f.app.WaitFor("asr-linux-test", wait)
	if f.app.Exists("asr-test") {
		t.Error("Linux shows the check of the saved preferences")
	}
	f.app.Press("asr-linux-test-button")
	f.app.WaitUntil(wait, func() bool { return shownText(f.app, "asr-linux-test-status") == "语音识别配置可用" })
	req := checks.last(t)
	config, _ := req["config"].(map[string]any)
	want := map[string]any{"asr_provider": "doubao", "asr_model": "", "asr_resource_id": "volc.bigasr.sauc.duration", "doubao_auth_mode": "legacy",
		"doubao_enable_itn": true, "doubao_enable_punc": false, "doubao_enable_ddc": true}
	if req["service"] != "voice.asr" || req["options"] != "/run/msime/options.json" || !equal(config, want) {
		t.Errorf("recognition check request %v", req)
	}
	if strings.Contains(string(mustJSON(t, req)), "never-sent") {
		t.Error("the check carried a token")
	}

	f.app.Press("polish-linux-test-button")
	f.app.WaitUntil(wait, func() bool { return shownText(f.app, "polish-linux-test-problem") == "语音服务没有润色凭据" })
	req = checks.last(t)
	if req["service"] != "voice.polish" || !equal(req["config"], map[string]any{"polish_provider": "deepseek", "polish_model": "deepseek-chat"}) {
		t.Errorf("polish check request %v", req)
	}
}

func TestLinuxLocalCheckWaitsForAModel(t *testing.T) {
	checks := &linuxChecks{}
	f := start(t, options{platform: hostenv.PlatformLinux, core: checks.serve(t), doc: map[string]any{"voice_input": map[string]any{"asr_provider": "local"}}})
	f.openService()
	f.app.WaitFor("asr-linux-test-button", wait)
	if f.app.Enabled("asr-linux-test-button") {
		t.Fatal("local recognition can be checked without a model")
	}

	path := root + "/sense"
	g := start(t, options{platform: hostenv.PlatformLinux, core: checks.serve(t), doc: map[string]any{"voice_input": map[string]any{
		"asr_provider": "local", "asr_model_path": path}}})
	g.openService()
	g.app.WaitUntil(wait, func() bool { return g.app.Enabled("asr-linux-test-button") })
	g.app.Press("asr-linux-test-button")
	g.app.WaitUntil(wait, func() bool { return checks.count() == 1 })
	req := checks.last(t)
	config, _ := req["config"].(map[string]any)
	if config["asr_provider"] != "local" || config["asr_model_path"] != path {
		t.Errorf("local check request %v", req)
	}
	if _, ok := req["options"]; ok {
		t.Errorf("a check without HostOptions named some: %v", req)
	}

	long := "/" + strings.Repeat("m", 4096)
	h := start(t, options{platform: hostenv.PlatformLinux, core: checks.serve(t), doc: map[string]any{"voice_input": map[string]any{
		"asr_provider": "local", "asr_model_path": long}}})
	h.openService()
	h.app.WaitUntil(wait, func() bool { return h.app.Enabled("asr-linux-test-button") })
	h.app.Press("asr-linux-test-button")
	h.app.WaitUntil(wait, func() bool { return checks.count() == 2 })
	config, _ = checks.last(t)["config"].(map[string]any)
	if _, ok := config["asr_model_path"]; ok {
		t.Error("a model path over the limit was sent")
	}
}

func mustJSON(t *testing.T, v any) []byte {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return b
}
