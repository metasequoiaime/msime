package prefs

import (
	"fmt"
	"strconv"
	"strings"
	"testing"

	"msime/core/base/sjson"
	"msime/core/base/weburl"
)

func sectionsServiceTestBool(value bool) string { return strconv.FormatBool(value) }

func sectionsServiceTestOption(value string, ok bool) string {
	if !ok {
		return "None"
	}
	return "Some(" + value + ")"
}

// sectionsServiceTestSplit splits a golden input of the form a|b.
func sectionsServiceTestSplit(t *testing.T, input string) (string, string) {
	t.Helper()
	first, rest, ok := strings.Cut(input, "|")
	if !ok {
		t.Fatalf("golden input %q has no |", input)
	}
	return first, rest
}

// sectionsServiceTestAnswer is the Go answer for one golden row, in the form the recorder printed the Rust answer.
func sectionsServiceTestAnswer(t *testing.T, kind, input string) (string, string) {
	t.Helper()
	switch kind {
	case "Voice":
		return sectionsInputTestRoundTrip[VoiceInputPreferences](input)
	case "Ai":
		return sectionsInputTestRoundTrip[AiAssistantPreferences](input)
	case "CustomTranslation":
		return sectionsInputTestRoundTrip[CustomTranslationPreferences](input)
	case "Tencent":
		return sectionsInputTestRoundTrip[TencentTmtPreferences](input)
	case "NiuTrans":
		return sectionsInputTestRoundTrip[NiuTransPreferences](input)
	case "Aliyun":
		return sectionsInputTestRoundTrip[AliyunTranslationPreferences](input)
	case "LocalTranslation":
		return sectionsInputTestRoundTrip[LocalTranslationPreferences](input)
	case "Network":
		return sectionsInputTestRoundTrip[NetworkPreferences](input)
	case "Relay":
		return sectionsInputTestRoundTrip[CloudClipboardRelayPreferences](input)
	case "WebDav":
		return sectionsInputTestRoundTrip[CloudClipboardWebDavPreferences](input)
	case "DictionarySync":
		return sectionsInputTestRoundTrip[DictionarySyncWebDavPreferences](input)
	case "DiagnosticLog":
		return sectionsInputTestRoundTrip[DiagnosticLogPreferences](input)
	case "CloudCandidate":
		return sectionsInputTestRoundTrip[CloudCandidatePreferences](input)
	case "RelayURL":
		url, ok := ParseRelayURL(input)
		if !ok {
			return "OK", "None"
		}
		return "OK", sectionsServiceTestOption(url.String(), true)
	case "ModelMirror":
		return "OK", sectionsServiceTestBool(ValidModelMirror(input))
	case "SupportedEndpoint":
		return "OK", sectionsServiceTestBool(IsSupportedEndpoint(input))
	case "EndpointIssue":
		return "OK", EndpointIssue(input)
	case "CloudEndpoint":
		return "OK", sectionsServiceTestBool(CloudCandidateValidEndpoint(input))
	case "ProxyServer":
		return "OK", sectionsServiceTestOption(NormalizedProxyURL(input))
	case "ValidProxyServer":
		return "OK", sectionsServiceTestBool(ValidProxyServer(input))
	case "EndpointShape":
		scheme, endpoint := sectionsServiceTestSplit(t, input)
		url, err := weburl.Parse(endpoint)
		if err != nil {
			return "ERR", "weburl.Parse: " + err.Error()
		}
		return "OK", sectionsServiceTestBool(ValidEndpointShape(endpoint, url, scheme))
	case "ShouldUseProxy":
		modeName, rest := sectionsServiceTestSplit(t, input)
		local, endpoint := sectionsServiceTestSplit(t, rest)
		mode, ok := ParseProxyMode(modeName)
		if !ok {
			t.Fatalf("golden proxy mode %q", modeName)
		}
		url, err := weburl.Parse(endpoint)
		if err != nil {
			return "ERR", "weburl.Parse: " + err.Error()
		}
		return "OK", sectionsServiceTestBool(ShouldUseProxy(url, mode, local == "true"))
	case "LocalHost":
		return "OK", sectionsServiceTestBool(IsLocalHost(input))
	case "Volcengine":
		endpoint, model := sectionsServiceTestSplit(t, input)
		return "OK", sectionsServiceTestOption(VolcengineSuccessorModel(endpoint, model))
	case "RelayToken":
		return "OK", sectionsServiceTestBool(ValidRelayToken(input))
	case "WebDavUsername":
		return "OK", sectionsServiceTestBool(ValidWebDavUsername(input))
	case "WebDavPassword":
		return "OK", sectionsServiceTestBool(ValidWebDavPassword(input))
	case "AbsoluteModelPath":
		return "OK", sectionsServiceTestBool(IsAbsoluteModelPath(input))
	case "ModelPath":
		return "OK", sectionsServiceTestBool(ValidModelPath(input))
	case "UsableCredential":
		return "OK", sectionsServiceTestBool(UsableCredential(input))
	case "ValidCredential":
		return "OK", sectionsServiceTestBool(IsValidCredential(input))
	case "CloudValidate":
		config := sectionsInputTestDecode[CloudCandidatePreferences](t, input)
		return "OK", sectionsServiceTestBool(config.Validate())
	case "AliyunIssue":
		p := sectionsInputTestDecode[AliyunTranslationPreferences](t, input)
		issue := "None"
		if message, ok := p.Issue(); ok {
			issue = `Some("` + message + `")`
		}
		return "OK", fmt.Sprintf("%s|%t|%t", issue, p.Ready(), p.IsZero())
	case "LocalValidate":
		p := LocalTranslationPreferences{Enabled: true, TargetLanguage: input}
		_, named := LocalTranslationLanguageName(input)
		return "OK", fmt.Sprintf("%t|%t", p.Validate(), named)
	case "NetworkEffective":
		p := sectionsInputTestDecode[NetworkPreferences](t, input)
		return "OK", fmt.Sprintf("%s|%t", sectionsInputTestJSON(t, p.EffectiveMode()), p.IsZero())
	}
	t.Fatalf("unknown golden kind %s", kind)
	return "", ""
}

// sectionsServiceTestSourceMembers are the members whose missing value follows the source default (source_voice_default, source_ai_default); the golden rows are recorded on Linux, where it is off.
var sectionsServiceTestSourceMembers = map[string][]string{
	"Voice": {"mute_system_audio", "polish_text", "doubao_enable_ddc"},
	"Ai":    {"enabled"},
}

// sectionsServiceTestExpected adapts a Linux recording to this platform: where the source default is on, a member the input leaves out reads as true.
func sectionsServiceTestExpected(kind, input, status, output string) string {
	if status != "OK" || !sectionsServiceSourceDefault() {
		return output
	}
	for _, member := range sectionsServiceTestSourceMembers[kind] {
		if !strings.Contains(input, `"`+member+`"`) {
			output = strings.Replace(output, `"`+member+`":false`, `"`+member+`":true`, 1)
		}
	}
	return output
}

// sectionsServiceTestSameFailure is sectionsInputTestSameFailure, with serde's duplicate field error standing for the json package's duplicate member error of the same name.
func sectionsServiceTestSameFailure(rust, golang string) bool {
	if name, ok := strings.CutPrefix(rust, "duplicate field `"); ok {
		return strings.Contains(golang, `duplicate object member name "`+strings.TrimSuffix(name, "`")+`"`)
	}
	return sectionsInputTestSameFailure(rust, golang)
}

// TestSectionsServiceRustGolden checks every recorded Rust answer: the same success or failure, the same bytes written back or the same answer, and the same failure (sectionsServiceTestSameFailure).
func TestSectionsServiceRustGolden(t *testing.T) {
	failures := 0
	for _, row := range sectionsServiceGolden {
		status, output := sectionsServiceTestAnswer(t, row.kind, row.input)
		expected := sectionsServiceTestExpected(row.kind, row.input, row.status, row.output)
		same := status == row.status && output == expected
		if status == "ERR" && row.status == "ERR" {
			same = sectionsServiceTestSameFailure(row.output, output)
		}
		if !same {
			failures++
			t.Errorf("%s %q:\n  rust %s %q\n  go   %s %q", row.kind, row.input, row.status, expected, status, output)
		}
	}
	if failures == 0 && len(sectionsServiceGolden) < 1500 {
		t.Fatalf("only %d golden rows", len(sectionsServiceGolden))
	}
}

// TestSectionsServiceDefaults checks each section's Default against what Rust writes for it: for a #[serde(default)] section that is the recorded answer to {}, for the others the Default impl read off the Rust source.
func TestSectionsServiceDefaults(t *testing.T) {
	golden := func(kind, input string) string {
		for _, row := range sectionsServiceGolden {
			if row.kind == kind && row.input == input {
				return sectionsServiceTestExpected(kind, input, row.status, row.output)
			}
		}
		t.Fatalf("no golden %s %s", kind, input)
		return ""
	}
	for _, row := range []struct {
		kind  string
		value any
	}{
		{"CustomTranslation", CustomTranslationPreferences{}},
		{"Tencent", DefaultTencentTmtPreferences()},
		{"NiuTrans", NiuTransPreferences{}},
		{"Aliyun", DefaultAliyunTranslationPreferences()},
		{"LocalTranslation", DefaultLocalTranslationPreferences()},
		{"Network", NetworkPreferences{}},
		{"Relay", CloudClipboardRelayPreferences{}},
		{"WebDav", CloudClipboardWebDavPreferences{}},
		{"DictionarySync", DictionarySyncWebDavPreferences{}},
		{"DiagnosticLog", DiagnosticLogPreferences{}},
		{"CloudCandidate", DefaultCloudCandidatePreferences()},
	} {
		if got, want := sectionsInputTestJSON(t, row.value), golden(row.kind, "{}"); got != want {
			t.Errorf("%s default:\n  rust %s\n  go   %s", row.kind, want, got)
		}
	}

	// VoiceInputPreferences::default (preferences.rs:1878-1929): the recorder wrote the Linux default as the last voice row's input.
	voice := sectionsInputTestJSON(t, DefaultVoiceInputPreferences())
	var linuxVoice string
	for _, row := range sectionsServiceGolden {
		if row.kind == "Voice" && strings.Contains(row.input, `"commit_mode":"tsf","asr_provider":"local"`) {
			linuxVoice = row.input
		}
	}
	if linuxVoice == "" {
		t.Fatal("no golden voice default")
	}
	if sectionsServiceSourceDefault() {
		linuxVoice = strings.NewReplacer(
			`"mute_system_audio":false`, `"mute_system_audio":true`,
			`"polish_text":false`, `"polish_text":true`,
			`"doubao_enable_ddc":false`, `"doubao_enable_ddc":true`,
			`"polish_provider":"siliconflow"`, `"polish_provider":"deepseek"`,
			`"polish_endpoint":"https://api.siliconflow.cn/v1/chat/completions"`, `"polish_endpoint":"`+SourceDeepSeekEndpoint+`"`,
			`"polish_model":"Qwen/Qwen3-8B"`, `"polish_model":"`+SourceDeepSeekModel+`"`,
		).Replace(linuxVoice)
	}
	if voice != linuxVoice {
		t.Errorf("voice default:\n  rust %s\n  go   %s", linuxVoice, voice)
	}

	// AiAssistantPreferences::default (engine-runtime prefs/types.rs:648-671).
	ai := `{"enabled":false,"provider":"deepseek","model":"","token":"","tokens":{},"endpoint":"","endpoints":{},"models":{},"thinking":"disabled","candidate_limit":3,"prompt_id":"custom_1","prompt_custom_1":"","prompt_custom_2":"","prompt_custom_3":""}`
	if sectionsServiceSourceDefault() {
		ai = strings.NewReplacer(`"enabled":false`, `"enabled":true`, `"model":""`, `"model":"`+SourceDeepSeekModel+`"`, `"endpoint":""`, `"endpoint":"`+SourceDeepSeekEndpoint+`"`).Replace(ai)
	}
	if got := sectionsInputTestJSON(t, DefaultAiAssistantPreferences()); got != ai {
		t.Errorf("ai default:\n  rust %s\n  go   %s", ai, got)
	}
	// A missing section reads as the default; a present one without prompt_id has the field default, empty.
	if p := sectionsInputTestDecode[AiAssistantPreferences](t, `{}`); p.PromptID != "" || p.Provider != DefaultAIProvider || p.CandidateLimit != 3 {
		t.Errorf("ai field defaults: %+v", p)
	}
}

// TestSectionsServiceDecodeResetsTheReceiver checks that reading into a value that already holds data gives what serde gives: missing members take their defaults, not what the Go value held.
func TestSectionsServiceDecodeResetsTheReceiver(t *testing.T) {
	voice := DefaultVoiceInputPreferences()
	voice.ASRTokens = map[string]string{"old": "x"}
	voice.Language = "ja"
	if err := sjson.Unmarshal([]byte(`{"asr_tokens":{"new":"y"}}`), &voice); err != nil {
		t.Fatal(err)
	}
	if voice.Language != "" || len(voice.ASRTokens) != 1 || voice.ASRTokens["new"] != "y" {
		t.Fatalf("voice: %+v", voice)
	}
	network := NetworkPreferences{ProxyMode: ProxyModeCustom, ProxyServer: "127.0.0.1:1"}
	if err := sjson.Unmarshal([]byte(`{}`), &network); err != nil || !network.IsZero() {
		t.Fatalf("network: %+v %v", network, err)
	}
	cloud := CloudCandidatePreferences{}
	if err := sjson.Unmarshal([]byte(`{"source":"custom"}`), &cloud); err != nil || cloud.TimeoutMS != 2000 || cloud.HeadersJSON != "{}" || !cloud.CacheEnabled {
		t.Fatalf("cloud: %+v %v", cloud, err)
	}
}

// TestSectionsServiceEqual checks the derived PartialEq of the sections with maps: nil and empty maps are equal, and every other member counts.
func TestSectionsServiceEqual(t *testing.T) {
	a, b := DefaultVoiceInputPreferences(), DefaultVoiceInputPreferences()
	b.ASRTokens = map[string]string{}
	if !a.Equal(b) {
		t.Fatal("nil and empty asr_tokens differ")
	}
	b.PolishTokens = map[string]string{"x": "y"}
	if a.Equal(b) {
		t.Fatal("polish_tokens ignored")
	}
	b = DefaultVoiceInputPreferences()
	b.PauseMillis = 2000
	if a.Equal(b) {
		t.Fatal("pause_millis ignored")
	}
	c, d := DefaultAiAssistantPreferences(), DefaultAiAssistantPreferences()
	d.Models = map[string]string{}
	if !c.Equal(d) {
		t.Fatal("nil and empty models differ")
	}
	d.Endpoints = map[string]string{"volcengine": ""}
	if c.Equal(d) {
		t.Fatal("endpoints ignored")
	}
	d = DefaultAiAssistantPreferences()
	d.PromptCustom3 = "x"
	if c.Equal(d) {
		t.Fatal("prompt_custom_3 ignored")
	}
}

// TestSectionsServiceRetireUnavailableASRModel covers retire_unavailable_asr_model (preferences.rs:1845-1852), which is private in Rust and so has no recorded answers: only the retired EveryAPI default, trimmed, under EveryAPI, is cleared.
func TestSectionsServiceRetireUnavailableASRModel(t *testing.T) {
	for _, row := range []struct {
		provider, model, expected string
	}{
		{"everyapi", "openai/whisper-large-v3-turbo", ""},
		{"everyapi", "  openai/whisper-large-v3-turbo\n", ""},
		{"everyapi", "openai/whisper-large-v3", "openai/whisper-large-v3"},
		{"everyapi", "OpenAI/whisper-large-v3-turbo", "OpenAI/whisper-large-v3-turbo"},
		{"openai", "openai/whisper-large-v3-turbo", "openai/whisper-large-v3-turbo"},
		{"EveryAPI", "openai/whisper-large-v3-turbo", "openai/whisper-large-v3-turbo"},
	} {
		p := DefaultVoiceInputPreferences()
		p.ASRProvider, p.ASRModel = row.provider, row.model
		p.RetireUnavailableASRModel()
		if p.ASRModel != row.expected {
			t.Errorf("%s %q: %q", row.provider, row.model, p.ASRModel)
		}
	}
}

// TestSectionsServiceVolcengineSuccessor ports the volcengine_successor_model assertions of engine-runtime prefs/migrations.rs::retired_volcengine_models_are_replaced_on_its_own_hosts_only and the endpoint and model pairs of preferences/tests.rs::retired_volcengine_models_read_as_their_ark_successors (the store round trip of that test is the store's).
func TestSectionsServiceVolcengineSuccessor(t *testing.T) {
	for _, row := range []struct {
		endpoint, model, successor string
	}{
		{"https://ark.cn-beijing.volces.com/api/v3", "doubao-seed-1.6-flash", "doubao-seed-2-0-mini-260428"},
		{"", "doubao-pro", ""},
		{"https://ark.cn-beijing.volces.com/api/v3/chat/completions", "doubao-seed-1.6-flash", "doubao-seed-2-0-mini-260428"},
		{"", " doubao-seed-1.6 ", "doubao-seed-2-0-lite-260428"},
		{"https://ARK.cn-shanghai.volces.com/api/v3/chat/completions", "doubao-seed-1.6-flash", "doubao-seed-2-0-mini-260428"},
		{"https://example.com/v1", "doubao-seed-1.6-flash", ""},
	} {
		got, ok := VolcengineSuccessorModel(row.endpoint, row.model)
		if got != row.successor || ok != (row.successor != "") {
			t.Errorf("%q %q: %q %t", row.endpoint, row.model, got, ok)
		}
	}
}

// TestSectionsServiceVoiceValidators checks the voice parts of Preferences::validate with the literals of preferences/tests.rs::local_recognition_stores_an_absolute_model_path_and_refuses_anything_else and local_model_mirror_is_empty_or_an_https_prefix; those tests themselves validate whole documents and are ported with the document.
func TestSectionsServiceVoiceValidators(t *testing.T) {
	for _, accepted := range []string{
		"",
		"/Users/someone/Library/Application Support/msime/voice-models/x-asr-zh-en-streaming",
		`C:\Users\someone\AppData\Roaming\msime\voice-models\sense-voice-small`,
		"D:/models/sense-voice-small",
		`\\?\C:\models\x-asr-zh-en-streaming`,
		`\\fileserver\share\models\fun-asr-nano`,
	} {
		p := DefaultVoiceInputPreferences()
		p.ASRProvider, p.ASRModelPath = "local", accepted
		if !p.ValidProviders() {
			t.Errorf("model path %q rejected", accepted)
		}
	}
	for _, rejected := range []string{
		"models/x-asr-zh-en-streaming",
		"~/models/x-asr-zh-en-streaming",
		"/models/x-asr\nzh-en-streaming",
		`C:models\x-asr-zh-en-streaming`,
		`\models\x-asr-zh-en-streaming`,
		"C:\\models\\x-asr\tzh-en-streaming",
		strings.Repeat("/", 4097),
	} {
		p := DefaultVoiceInputPreferences()
		p.ASRProvider, p.ASRModelPath = "local", rejected
		if p.ValidProviders() {
			t.Errorf("model path %q accepted", rejected)
		}
	}
	if DefaultVoiceInputPreferences().ASRModelMirror != "" {
		t.Error("default mirror set")
	}
	for _, accepted := range []string{"", "https://ghproxy.example.test", "https://mirror.example.test/gh/"} {
		p := DefaultVoiceInputPreferences()
		p.ASRModelMirror = accepted
		if !p.ValidProviders() {
			t.Errorf("mirror %q rejected", accepted)
		}
	}
	for _, rejected := range []string{
		"http://ghproxy.example.test",
		"https://",
		"https:///path",
		"https://user:pass@mirror.example.test",
		"https://mirror.example.test?query=unexpected",
		"https://mirror.example.test/#fragment",
		"ghproxy.example.test",
		"https://mirror.example.test/\n",
		"https://mirror example.test",
		"https://" + strings.Repeat("a", 2048),
	} {
		p := DefaultVoiceInputPreferences()
		p.ASRModelMirror = rejected
		if p.ValidProviders() {
			t.Errorf("mirror %q accepted", rejected)
		}
	}
	// Older documents without the field still load, with no mirror.
	if p := sectionsInputTestDecode[VoiceInputPreferences](t, `{"asr_provider":"local"}`); p.ASRModelMirror != "" {
		t.Errorf("legacy mirror %q", p.ASRModelMirror)
	}
	for _, provider := range []string{"x", "", "Local"} {
		p := DefaultVoiceInputPreferences()
		p.ASRProvider = provider
		if p.ValidProviders() {
			t.Errorf("asr provider %q accepted", provider)
		}
		p = DefaultVoiceInputPreferences()
		p.PolishProvider = provider
		if p.ValidProviders() {
			t.Errorf("polish provider %q accepted", provider)
		}
	}
	for _, row := range []struct {
		pause       uint16
		sensitivity uint8
		valid       bool
	}{
		{1500, 50, true}, {500, 10, true}, {5000, 90, true}, {400, 50, false}, {5100, 50, false}, {1550, 50, false}, {1500, 9, false}, {1500, 91, false}, {0, 50, false},
	} {
		p := DefaultVoiceInputPreferences()
		p.PauseMillis, p.StopSensitivity = row.pause, row.sensitivity
		if p.ValidPause() != row.valid {
			t.Errorf("pause %d sensitivity %d: %t", row.pause, row.sensitivity, !row.valid)
		}
	}
	if !DefaultAiAssistantPreferences().Validate() {
		t.Error("default AI assistant invalid")
	}
	for _, row := range []struct {
		provider string
		limit    uint8
	}{{"unknown", 3}, {"deepseek", 0}, {"deepseek", 11}} {
		p := DefaultAiAssistantPreferences()
		p.Provider, p.CandidateLimit = row.provider, row.limit
		if p.Validate() {
			t.Errorf("AI %+v accepted", row)
		}
	}
}

// TestSectionsServiceCloudClipboardAndDictionarySync checks the all-or-nothing rules of the relay and WebDAV sections (preferences.rs:2582-2655) and that each is left out of the document while it is the default.
func TestSectionsServiceCloudClipboardAndDictionarySync(t *testing.T) {
	token := strings.Repeat("t", 16)
	for _, row := range []struct {
		value CloudClipboardRelayPreferences
		valid bool
	}{
		{CloudClipboardRelayPreferences{}, true},
		{CloudClipboardRelayPreferences{URL: "https://relay.example.com/msime", Token: token}, true},
		{CloudClipboardRelayPreferences{URL: "https://relay.example.com/msime"}, false},
		{CloudClipboardRelayPreferences{Token: token}, false},
		{CloudClipboardRelayPreferences{URL: "http://relay.example.com/", Token: token}, false},
		{CloudClipboardRelayPreferences{URL: "http://localhost:8080/", Token: token}, true},
	} {
		if row.value.Validate() != row.valid {
			t.Errorf("relay %+v", row.value)
		}
	}
	if !(CloudClipboardRelayPreferences{URL: "x"}).IsConfigured() || (CloudClipboardRelayPreferences{Token: token}).IsConfigured() {
		t.Error("relay IsConfigured")
	}
	for _, row := range []struct {
		url, username, password string
		valid                   bool
	}{
		{"", "", "", true},
		{"https://dav.jianguoyun.com/dav/", "someone@example.com", "app-password", true},
		{"https://dav.jianguoyun.com/dav/", "", "app-password", false},
		{"https://dav.jianguoyun.com/dav/", "a:b", "app-password", false},
		{"https://dav.jianguoyun.com/dav/", "someone", "", false},
		{"", "someone", "app-password", false},
		{"https://dav.jianguoyun.com/dav/?x", "someone", "pw", false},
	} {
		clipboard := CloudClipboardWebDavPreferences{URL: row.url, Username: row.username, Password: row.password}
		dictionary := DictionarySyncWebDavPreferences{URL: row.url, Username: row.username, Password: row.password}
		if clipboard.Validate() != row.valid || dictionary.Validate() != row.valid {
			t.Errorf("webdav %+v", row)
		}
		if clipboard.IsConfigured() != (row.url != "") || dictionary.IsConfigured() != (row.url != "") {
			t.Errorf("webdav IsConfigured %+v", row)
		}
	}
	type document struct {
		Relay      CloudClipboardRelayPreferences  `json:"cloud_clipboard_relay,omitzero"`
		WebDav     CloudClipboardWebDavPreferences `json:"cloud_clipboard_webdav,omitzero"`
		Dictionary DictionarySyncWebDavPreferences `json:"dictionary_sync_webdav,omitzero"`
		Network    NetworkPreferences              `json:"network,omitzero"`
		Local      LocalTranslationPreferences     `json:"local_translation,omitzero"`
		Aliyun     AliyunTranslationPreferences    `json:"aliyun_translation,omitzero"`
	}
	if got := sectionsInputTestJSON(t, document{Local: DefaultLocalTranslationPreferences(), Aliyun: DefaultAliyunTranslationPreferences()}); got != "{}" {
		t.Errorf("default sections written: %s", got)
	}
	if got := sectionsInputTestJSON(t, document{Local: DefaultLocalTranslationPreferences(), Aliyun: DefaultAliyunTranslationPreferences(), Network: NetworkPreferences{ProxyMode: ProxyModeNone}}); got != `{"network":{"proxy_mode":"none","proxy_server":""}}` {
		t.Errorf("network section: %s", got)
	}
}

// TestSectionsServiceCloudCandidateConfiguration ports cloud_candidates/provider.rs::configuration_rejects_unsafe_urls_headers_templates_and_limits; the fixture is cloud.rs's custom("valid").
func TestSectionsServiceCloudCandidateConfiguration(t *testing.T) {
	valid := DefaultCloudCandidatePreferences()
	valid.Source, valid.Endpoint, valid.CacheEnabled = CloudCandidateSourceCustom, "https://valid.example.invalid/candidates?q={query}", false
	if !valid.Validate() {
		t.Fatal("valid configuration rejected")
	}
	for _, endpoint := range []string{
		"http://public.example/api?q={query}",
		"https://u:p@example.invalid/?q={query}",
		"https://example.invalid/?q={query}#fragment",
		"file:///tmp/{query}",
		`https://127.0.0.1\@example.invalid/?q={query}`,
		"https://{query}.example.invalid/",
		"http://127.1/?q={query}",
		"https://example.invalid/api",
	} {
		config := valid
		config.Endpoint = endpoint
		if config.Validate() {
			t.Errorf("endpoint %s accepted", endpoint)
		}
	}
	for _, headers := range []string{
		`{"Authorization":"synthetic\r\nInjected: x"}`,
		`{"Host":"another.invalid"}`,
		`{"Cookie":"synthetic"}`,
		`{"Content-Length":"20"}`,
		`{"X-Test":"a","x-test":"b"}`,
		`{"X-Test":42}`,
	} {
		config := valid
		config.HeadersJSON = headers
		if config.Validate() {
			t.Errorf("headers %s accepted", headers)
		}
	}
	for _, timeout := range []uint64{0, 99, 10001, ^uint64(0)} {
		config := valid
		config.TimeoutMS = timeout
		if config.Validate() {
			t.Errorf("timeout %d accepted", timeout)
		}
	}
	for _, body := range []string{"not json", "[]", "{}"} {
		config := valid
		config.Method, config.Endpoint, config.BodyTemplate = CloudHTTPMethodPost, "https://example.invalid/api", body
		if config.Validate() {
			t.Errorf("body %s accepted", body)
		}
	}
	// serde_json keeps the last of duplicate keys in the headers map and the body value.
	config := valid
	config.HeadersJSON = `{"X-Test":"a","X-Test":"b"}`
	if !config.Validate() {
		t.Error("duplicate header name rejected")
	}
	config = valid
	config.Method, config.Endpoint, config.BodyTemplate = CloudHTTPMethodPost, "https://example.invalid/api", `{"q":"{query}","q":"x"}`
	if config.Validate() {
		t.Error("overwritten {query} counted")
	}
}
