package credentials

import (
	"os"
	"strings"
	"testing"

	"msime/core/base/sjson"
)

// TestTranslationEndpointIssueReportsTheHintAndWhatTheStoreSaves ports translation_endpoint_issue_export_reports_the_hint_and_what_the_store_saves (crates/host-api/src/tests.rs:23582-23619).
func TestTranslationEndpointIssueReportsTheHintAndWhatTheStoreSaves(t *testing.T) {
	for _, c := range []struct {
		endpoint string
		want     TranslationEndpointResult
	}{
		{"", TranslationEndpointResult{Issue: "请填写完整的接口地址。", Accepted: true}},
		{"https://translate.example/api", TranslationEndpointResult{Issue: "", Accepted: true}},
		{"http://translate.example/api", TranslationEndpointResult{Issue: "远程翻译服务必须使用 HTTPS；HTTP 仅支持本机回环地址。", Accepted: false}},
		// The page's parser takes https:///api as host api; the store still refuses it.
		{"https:///api", TranslationEndpointResult{Issue: "", Accepted: false}},
	} {
		got, err := TranslationEndpointIssue(c.endpoint)
		if err != nil || got != c.want {
			t.Errorf("TranslationEndpointIssue(%q) = %+v, %v; want %+v", c.endpoint, got, err, c.want)
		}
	}
	for _, refused := range []string{"\xff", strings.Repeat("x", 64*1024+1)} {
		if _, err := TranslationEndpointIssue(refused); err != ErrEndpointRequest {
			t.Errorf("TranslationEndpointIssue(%d bytes) error = %v, want %v", len(refused), err, ErrEndpointRequest)
		}
	}
	// The json! map serde_json writes has sorted keys.
	encoded, err := sjson.Marshal(TranslationEndpointResult{Issue: "", Accepted: true})
	if err != nil || string(encoded) != `{"accepted":true,"issue":""}` {
		t.Errorf("encoded = %s, %v", encoded, err)
	}
}

// TestVoiceEndpointIssueFollowsTheRuntimeURLPolicyForBothTransports ports settings_follow_the_runtime_url_policy_for_both_transports (crates/client-providers/tests/voice_endpoint_settings.rs:5-27).
func TestVoiceEndpointIssueFollowsTheRuntimeURLPolicyForBothTransports(t *testing.T) {
	for _, c := range []struct {
		endpoint  string
		websocket bool
		accepted  bool
	}{
		{"https://example.invalid/v1", false, true},
		{"https://例子.invalid/合成🍃", false, true},
		{"https://[::1]:443/v1", false, true},
		{"wss://example.invalid/stream", true, true},
		{"https://example.invalid:bad/v1", false, false},
		{"https://[broken/v1", false, false},
		{"https://bad host/v1", false, false},
		{"https:///v1", false, false},
		{"https://user:synthetic@example.invalid/v1", false, false},
		{"https://example.invalid/v1#fragment", false, false},
		{"https://example.invalid/\x00", false, false},
		{"http://example.invalid/v1", false, false},
		{"wss://example.invalid/v1", false, false},
		{"https://example.invalid/stream", true, false},
		{"ws://example.invalid/stream", true, false},
	} {
		if _, issue := voiceEndpointIssue(c.endpoint, c.websocket); issue == c.accepted {
			t.Errorf("voiceEndpointIssue(%q, %v) has issue %v, want accepted %v", c.endpoint, c.websocket, issue, c.accepted)
		}
		if got := validMobileVoiceEndpoint(c.endpoint, c.websocket); got != c.accepted {
			t.Errorf("validMobileVoiceEndpoint(%q, %v) = %v, want %v", c.endpoint, c.websocket, got, c.accepted)
		}
	}
}

// TestVoiceEndpointIssuePreservesTheMobileHostsCaseAndAtSignRestrictions ports settings_preserve_the_mobile_hosts_case_and_at_sign_restrictions (voice_endpoint_settings.rs:29-38).
func TestVoiceEndpointIssuePreservesTheMobileHostsCaseAndAtSignRestrictions(t *testing.T) {
	for _, endpoint := range []string{"HTTPS://example.invalid/v1", "https://example.invalid/path@synthetic"} {
		if !validMobileVoiceEndpoint(endpoint, false) {
			t.Errorf("validMobileVoiceEndpoint(%q) = false", endpoint)
		}
		if _, issue := voiceEndpointIssue(endpoint, false); !issue {
			t.Errorf("voiceEndpointIssue(%q) has no issue", endpoint)
		}
	}
}

// TestVoiceEndpointIssueAllowsDefaultsAndTrims ports settings_allow_defaults_and_trim_like_runtime_configuration_resolution (voice_endpoint_settings.rs:40-56).
func TestVoiceEndpointIssueAllowsDefaultsAndTrims(t *testing.T) {
	for _, websocket := range []bool{false, true} {
		endpoint := "https://example.invalid/v1"
		if websocket {
			endpoint = "wss://example.invalid/stream"
		}
		for _, value := range []string{"", " \t\n", " \t" + endpoint + "\n"} {
			if issue, ok := voiceEndpointIssue(value, websocket); ok {
				t.Errorf("voiceEndpointIssue(%q, %v) = %q", value, websocket, issue)
			}
		}
	}
	if issue, ok := voiceEndpointIssue("\x00", false); !ok || issue != "接口地址要以 https:// 开头，且不能带用户名或密码" {
		t.Errorf("voiceEndpointIssue(NUL) = %q, %v", issue, ok)
	}
}

// TestVoiceEndpointIssueKeepsTheUTF8BoundAndProtocolHints ports settings_keep_the_runtime_utf8_bound_and_existing_protocol_hints (voice_endpoint_settings.rs:58-72).
func TestVoiceEndpointIssueKeepsTheUTF8BoundAndProtocolHints(t *testing.T) {
	prefix := "https://example.invalid/"
	exact := prefix + strings.Repeat("x", 2048-len(prefix))
	if issue, ok := voiceEndpointIssue(exact, false); ok {
		t.Errorf("2048 bytes: %q", issue)
	}
	if _, ok := voiceEndpointIssue(exact+"x", false); !ok {
		t.Error("2049 bytes has no issue")
	}
	if _, ok := voiceEndpointIssue(prefix+strings.Repeat("合", 800), false); !ok {
		t.Error("2424 bytes of CJK has no issue")
	}
	if issue, _ := voiceEndpointIssue("invalid", true); issue != "豆包的接口地址要以 wss:// 开头" {
		t.Errorf("websocket hint = %q", issue)
	}
	if issue, _ := voiceEndpointIssue("invalid", false); issue != "接口地址要以 https:// 开头，且不能带用户名或密码" {
		t.Errorf("https hint = %q", issue)
	}
}

// TestVoiceEndpointIssueUsesSharedValidationWithoutEchoingInput ports voice_endpoint_issue_export_uses_shared_validation_without_echoing_input (crates/host-api/src/tests.rs:24648-24682). A null pointer has no Go counterpart.
func TestVoiceEndpointIssueUsesSharedValidationWithoutEchoingInput(t *testing.T) {
	for _, c := range []struct {
		endpoint  string
		websocket bool
		accepted  bool
	}{
		{"", false, true},
		{" https://例子.invalid/合成🍃 ", false, true},
		{"https://example.invalid:bad/v1", false, false},
		{"https://[broken/v1", false, false},
		{"wss://example.invalid/stream", true, true},
		{"https://example.invalid/stream", true, false},
	} {
		got, err := VoiceEndpointIssue(c.endpoint, c.websocket)
		if err != nil || got.Accepted != c.accepted || (got.Issue == nil) != c.accepted {
			t.Errorf("VoiceEndpointIssue(%q, %v) = %+v, %v; want accepted %v", c.endpoint, c.websocket, got, err, c.accepted)
		}
	}
	for _, refused := range []string{strings.Repeat("x", 65_537), "\xff"} {
		if _, err := VoiceEndpointIssue(refused, false); err != ErrVoiceEndpointRequest || err.Error() != "invalid voice endpoint" {
			t.Errorf("VoiceEndpointIssue(%d bytes) error = %v", len(refused), err)
		}
	}
	got, err := VoiceEndpointIssue(strings.Repeat("x", 65_536), false)
	if err != nil || got.Accepted {
		t.Errorf("65536 bytes = %+v, %v; want refused without an error", got, err)
	}
	encoded, err := sjson.Marshal(VoiceEndpointResult{Accepted: true})
	if err != nil || string(encoded) != `{"accepted":true,"issue":null}` {
		t.Errorf("encoded = %s, %v", encoded, err)
	}
	issue := "豆包的接口地址要以 wss:// 开头"
	encoded, err = sjson.Marshal(VoiceEndpointResult{Issue: &issue})
	if err != nil || string(encoded) != `{"accepted":false,"issue":"豆包的接口地址要以 wss:// 开头"}` {
		t.Errorf("encoded = %s, %v", encoded, err)
	}
}

// TestVoiceCredentialIssueUsesSharedValidationWithoutEchoingInput ports voice_credential_issue_export_uses_shared_validation_without_echoing_input (crates/host-api/src/tests.rs:24685-24707).
func TestVoiceCredentialIssueUsesSharedValidationWithoutEchoingInput(t *testing.T) {
	for _, c := range []struct {
		provider, value string
		accepted        bool
	}{
		{"openai", "", true},
		{"openai", "密钥", true},
		{"openai", "key\nvalue", false},
		{"doubao", "ascii-key", true},
		{"doubao", "密钥", false},
		{"openai", "  synthetic-secret \n", true},
	} {
		got, err := VoiceCredentialIssue(c.provider, c.value)
		if err != nil || got.Accepted != c.accepted {
			t.Errorf("VoiceCredentialIssue(%q, %q) = %+v, %v; want %v", c.provider, c.value, got, err, c.accepted)
		}
	}
	for _, c := range [][2]string{{"openai", strings.Repeat("x", 16*1024+1)}, {strings.Repeat("p", 257), ""}, {"openai", "\xff"}, {"\xff", ""}} {
		if _, err := VoiceCredentialIssue(c[0], c[1]); err != ErrVoiceCredentialRequest {
			t.Errorf("VoiceCredentialIssue(%d, %d bytes) error = %v", len(c[0]), len(c[1]), err)
		}
	}
	encoded, err := sjson.Marshal(VoiceCredentialResult{Accepted: true})
	if err != nil || string(encoded) != `{"accepted":true}` || strings.Contains(string(encoded), "synthetic-secret") {
		t.Errorf("encoded = %s, %v", encoded, err)
	}
}

// TestAIEndpointSharedContractCases runs shared/contracts/ai-endpoint/cases.json through validateAIEndpoint, as shared_contract_cases does for ai::endpoint::validate (crates/client-providers/src/ai/endpoint.rs:144-167).
func TestAIEndpointSharedContractCases(t *testing.T) {
	data, err := os.ReadFile("../../../shared/contracts/ai-endpoint/cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var contract struct {
		Description string `json:"description"`
		Cases       []struct {
			Endpoint string  `json:"endpoint"`
			Result   string  `json:"result"`
			Origin   *string `json:"origin"`
		} `json:"cases"`
	}
	if err := sjson.Unmarshal(data, &contract); err != nil {
		t.Fatal(err)
	}
	if len(contract.Cases) <= 40 {
		t.Fatalf("%d cases", len(contract.Cases))
	}
	names := map[aiEndpointProblem]string{aiEndpointAllowed: "allowed", aiEndpointInvalid: "invalid", aiEndpointCleartextPublic: "cleartext_public"}
	for _, c := range contract.Cases {
		if got := names[validateAIEndpoint(c.Endpoint)]; got != c.Result {
			t.Errorf("validateAIEndpoint(%q) = %s, want %s", c.Endpoint, got, c.Result)
		}
	}
}

func TestAIEndpointCheckMatchesHostExportShape(t *testing.T) {
	allowed, err := AIEndpointCheck("https://API.example.test/v1/chat/completions")
	if err != nil || allowed.Origin == nil || *allowed.Origin != "https://api.example.test:443" || allowed.Problem != nil || allowed.Hint != "" {
		t.Fatalf("allowed = %+v, err=%v", allowed, err)
	}
	public, err := AIEndpointCheck("http://api.example.test/v1")
	if err != nil || public.Origin != nil || public.Problem == nil || *public.Problem != "cleartext_public" || public.Hint == "" {
		t.Fatalf("public = %+v, err=%v", public, err)
	}
	empty, err := AIEndpointCheck("")
	if err != nil || empty.Problem == nil || *empty.Problem != "invalid" || empty.Hint == "" {
		t.Fatalf("empty = %+v, err=%v", empty, err)
	}
}

func TestVoiceWebSocketEndpointDescriptorMatchesTransportShape(t *testing.T) {
	got, err := VoiceWebSocketEndpointDescriptor("wss://例子.invalid:8443/合成🍃/%2F?lang=zh+cn&empty=")
	if err != nil || got.SocketHost != "xn--fsqu00a.invalid" || got.Port != 8443 || got.HostHeader != "xn--fsqu00a.invalid:8443" || got.RequestTarget != "/%E5%90%88%E6%88%90%F0%9F%8D%83/%2F?lang=zh+cn&empty=" {
		t.Fatalf("descriptor = %+v, err=%v", got, err)
	}
	if _, err := VoiceWebSocketEndpointDescriptor("wss://fixture.invalid:65536/stream"); err == nil {
		t.Fatal("invalid port accepted")
	}
}
