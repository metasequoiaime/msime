package svc

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"msime/core/netx"
	"msime/core/prefs"
)

func TestProvidersTestAPICredentialRejectsInvalidConfigOffline(t *testing.T) {
	network := netx.NewService(netx.Options{})
	defer network.Close()
	for _, test := range []struct {
		service string
		config  string
		message string
	}{
		{service: "translation.custom", config: `{}`, message: "请填写有效的翻译服务凭据和接口地址。"},
		{service: "ai.assistant", config: `{"token":"","endpoint":"https://ai.example/v1","model":"m"}`, message: "请先填写有效的 API Key。"},
		{service: "voice.asr", config: `{"provider":"openai","token":"synthetic","endpoint":"http://asr.example/v1","model":"whisper-1"}`, message: "请填写有效的 HTTPS 转写接口地址和模型名。"},
	} {
		raw := providersTestAPICredential(&Request{
			Ctx:    context.Background(),
			Method: "providers.test_api_credential",
			Params: []byte(`{"service":"` + test.service + `","config":` + test.config + `}`),
		}, &Deps{Network: network})
		if !strings.Contains(string(raw), test.message) {
			t.Fatalf("%s response = %s", test.service, raw)
		}
	}
}

func TestProvidersTestAPICredentialMissingNetworkDoesNotCallRust(t *testing.T) {
	fallback := &remainingRustFake{}
	answer := providersTestAPICredential(&Request{
		Ctx:    context.Background(),
		Method: "providers.test_api_credential",
		Params: []byte(`{"service":"ai.assistant","config":{"provider":"openai","token":"synthetic-key","endpoint":"https://ai.example/v1","model":"fixture-model"}}`),
	}, &Deps{Rust: fallback})
	if string(answer) != `{"error":"credential_test_unavailable","ok":false}` || fallback.called("providers.test_api_credential") {
		t.Fatalf("answer=%s rust=%v", answer, fallback.called("providers.test_api_credential"))
	}
}

func TestProvidersTestAPICredentialDoubaoDoesNotCallRust(t *testing.T) {
	fallback := &remainingRustFake{}
	answer := providersTestAPICredential(&Request{
		Ctx:    context.Background(),
		Method: "providers.test_api_credential",
		Params: []byte(`{"service":"voice.asr","config":{"provider":"doubao","token":"synthetic-key","endpoint":"wss://voice.example.test/stream"}}`),
	}, &Deps{Rust: fallback})
	if string(answer) != `{"error":"credential_test_unavailable","ok":false}` || fallback.called("providers.test_api_credential") {
		t.Fatalf("answer=%s rust=%v", answer, fallback.called("providers.test_api_credential"))
	}
}

func TestProvidersTestAPICredentialUsesGoHTTPProbes(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/chat/completions" {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"OK"}}]}`))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"translation":"合成"}`))
	}))
	defer server.Close()
	network := netx.NewService(netx.Options{})
	defer network.Close()

	chat := providersTestAPICredential(&Request{
		Ctx:    context.Background(),
		Method: "providers.test_api_credential",
		Params: []byte(`{"service":"ai.assistant","config":{"provider":"openai","token":"synthetic-key","endpoint":"` + server.URL + `/chat/completions","model":"fixture-model"}}`),
	}, &Deps{Network: network})
	if !strings.Contains(string(chat), `"ok":true`) {
		t.Fatalf("chat response = %s", chat)
	}

	translation := providersTestAPICredential(&Request{
		Ctx:    context.Background(),
		Method: "providers.test_api_credential",
		Params: []byte(`{"service":"translation.custom","config":{"endpoint":"` + server.URL + `/translate","api_key":""}}`),
	}, &Deps{Network: network})
	if !strings.Contains(string(translation), `"ok":true`) {
		t.Fatalf("translation response = %s", translation)
	}
}

func TestTestVoiceCredentialLoadsSavedPreferences(t *testing.T) {
	directory := t.TempDir()
	store := prefs.NewPreferencesStore(directory)
	snapshot, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	snapshot.Preferences.VoiceInput.ASRProvider = "openai"
	snapshot.Preferences.VoiceInput.ASREndpoint = "http://asr.example/v1"
	snapshot.Preferences.VoiceInput.ASRModel = "whisper-1"
	if _, err := store.Save(snapshot.Revision, snapshot.Preferences); err != nil {
		t.Fatal(err)
	}
	network := netx.NewService(netx.Options{})
	defer network.Close()
	raw := testVoiceCredential(&Request{
		Ctx:    context.Background(),
		Method: "test_voice_credential",
		Params: []byte(`{"preferences_directory":"` + directory + `","service":"voice.asr"}`),
	}, &Deps{Network: network})
	if !strings.Contains(string(raw), "请先填写有效的 API Key。") {
		t.Fatalf("response = %s", raw)
	}
}

func TestTestAPICredentialPreservesBaseRequestBoundary(t *testing.T) {
	network := netx.NewService(netx.Options{})
	defer network.Close()
	raw := testAPICredential(&Request{
		Ctx:    context.Background(),
		Method: "test_api_credential",
		Params: []byte(`{"service":"unknown.service","config":{},"extra":true}`),
	}, &Deps{Network: network})
	if !strings.Contains(string(raw), "此配置测试类型尚未接入。") {
		t.Fatalf("unknown service response = %s", raw)
	}
	invalid := testAPICredential(&Request{
		Ctx:    context.Background(),
		Method: "test_api_credential",
		Params: []byte(`{"service":"unknown.service"}`),
	}, &Deps{Network: network})
	if !strings.Contains(string(invalid), "invalid credential test request") {
		t.Fatalf("invalid request response = %s", invalid)
	}
}
