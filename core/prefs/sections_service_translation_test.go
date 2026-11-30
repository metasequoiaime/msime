package prefs

import (
	"strings"
	"testing"

	"msime/core/base/sjson"
)

// The tests of crates/engine-runtime/src/endpoint.rs, of crates/client-core/src/translation.rs about is_supported_endpoint, endpoint_issue and usable_credential, and of local_translation.rs, each naming the Rust test it ports.

// Port of endpoint.rs::secure_endpoints_require_explicit_hosts_and_no_embedded_credentials.
func TestSectionsServiceEndpointShape(t *testing.T) {
	for _, row := range []struct {
		endpoint, scheme string
		expected         bool
	}{
		{"https://api.example.invalid/v1", "https", true},
		{"wss://asr.example.invalid/stream", "wss", true},
		{"https:///v1", "https", false},
		{"https://user:secret@api.example.invalid/v1", "https", false},
		{"https://api.example.invalid/v1#secret", "https", false},
		{"http://api.example.invalid/v1", "https", false},
		{"https://api.example.invalid/v1", "wss", false},
	} {
		if got := ValidEndpointShape(row.endpoint, sectionsServiceTestURL(t, row.endpoint), row.scheme); got != row.expected {
			t.Errorf("%s: %t", row.endpoint, got)
		}
	}
}

// Port of translation.rs::accepts_supported_endpoints_only.
func TestSectionsServiceTranslationAcceptsSupportedEndpointsOnly(t *testing.T) {
	for _, endpoint := range []string{"https://translate.example/api", "http://localhost:8080/translate", "http://127.0.0.1:8080/translate", "http://[::1]:8080/translate"} {
		if !IsSupportedEndpoint(endpoint) {
			t.Errorf("%s rejected", endpoint)
		}
	}
	for _, endpoint := range []string{"http://translate.example/api", "http://localhost.example/api", "http://127.0.0.2/api", "http://user:secret@localhost/api", "http://localhost/api#fragment", "ftp://translate.example", "https://bad\n.example", "https:///api"} {
		if IsSupportedEndpoint(endpoint) {
			t.Errorf("%q accepted", endpoint)
		}
	}
}

// Port of translation.rs::endpoint_issue_matches_the_settings_page.
func TestSectionsServiceTranslationEndpointIssueMatchesTheSettingsPage(t *testing.T) {
	if got := EndpointIssue(""); got != "请填写完整的接口地址。" {
		t.Errorf("empty: %s", got)
	}
	if got := EndpointIssue("https://a.example/" + strings.Repeat("x", 2048)); got != "接口地址过长。" {
		t.Errorf("long: %s", got)
	}
	if got := EndpointIssue("https://a.example/\u007f"); got != "接口地址不能包含控制字符。" {
		t.Errorf("control: %s", got)
	}
	for _, invalid := range []string{"translate.example", "https://", "ftp://translate.example/api"} {
		if got := EndpointIssue(invalid); got != "请填写以 http:// 或 https:// 开头的完整接口地址。" {
			t.Errorf("%s: %s", invalid, got)
		}
	}
	for _, leaky := range []string{"https://user@translate.example/api", "https://user:secret@translate.example/api", "https://translate.example/api#part", "mailto:someone@example.com"} {
		if got := EndpointIssue(leaky); got != "接口地址不能包含凭据或片段。" {
			t.Errorf("%s: %s", leaky, got)
		}
	}
	for _, fine := range []string{"https://translate.example/api", "https://translate.example/api#", "http://localhost:1188/translate", "http://127.0.0.1/translate", "http://[::1]:1188/translate", "HTTP://LOCALHOST/translate"} {
		if got := EndpointIssue(fine); got != "" {
			t.Errorf("%s: %s", fine, got)
		}
	}
	if got := EndpointIssue("http://translate.example/api"); got != "远程翻译服务必须使用 HTTPS；HTTP 仅支持本机回环地址。" {
		t.Errorf("remote http: %s", got)
	}
}

// Port of the usable_credential assertions of translation.rs::niutrans_auth_string_is_sorted_md5_and_credentials_filter_placeholders; its NiuTrans signature is the translation client's, not a preference rule.
func TestSectionsServiceTranslationCredentialsFilterPlaceholders(t *testing.T) {
	if !UsableCredential("real-value") {
		t.Error("real value rejected")
	}
	for _, placeholder := range []string{"<YOUR_NIUTRANS_APP_ID>", "FAKESECRET_test", " \n\t"} {
		if UsableCredential(placeholder) {
			t.Errorf("%q accepted", placeholder)
		}
	}
}

// Port of translation.rs::rejects_placeholder_tencent_secrets.
func TestSectionsServiceTranslationRejectsPlaceholderTencentSecrets(t *testing.T) {
	if !UsableCredential(" real-secret ") {
		t.Error("real secret rejected")
	}
	for _, placeholder := range []string{"<YOUR_TENCENT_SECRET_ID>", "FAKESECRET_test", " \n\t"} {
		if UsableCredential(placeholder) {
			t.Errorf("%q accepted", placeholder)
		}
	}
}

// TestSectionsServiceTranslationSections checks the Tencent, NiuTrans, custom and Aliyun checks that Preferences::validate applies (preferences.rs:3906-3936) and Aliyun's issue order (aliyun.rs:43-66).
func TestSectionsServiceTranslationSections(t *testing.T) {
	if !DefaultTencentTmtPreferences().Validate() {
		t.Error("default Tencent invalid")
	}
	for _, p := range []TencentTmtPreferences{
		{SecretID: "id with space", Region: "ap-guangzhou"},
		{SecretID: "id", SecretKey: "k\x01", Region: "ap-guangzhou"},
		{SecretID: "id", Region: "ap_guangzhou"},
		{SecretID: "id", Region: strings.Repeat("a", 65)},
		{SecretID: strings.Repeat("a", 4097), Region: "ap-guangzhou"},
	} {
		if p.Validate() {
			t.Errorf("Tencent %+v accepted", p)
		}
	}
	for _, row := range []struct {
		p     NiuTransPreferences
		valid bool
	}{
		{NiuTransPreferences{}, true},
		{NiuTransPreferences{AppID: "app", APIKey: "key"}, true},
		{NiuTransPreferences{AppID: "<YOUR_NIUTRANS_APP_ID>"}, false},
		{NiuTransPreferences{APIKey: "FAKESECRET_x"}, false},
		{NiuTransPreferences{APIKey: "k\n"}, false},
	} {
		if row.p.Validate() != row.valid {
			t.Errorf("NiuTrans %+v", row.p)
		}
	}
	for _, row := range []struct {
		p     CustomTranslationPreferences
		valid bool
	}{
		{CustomTranslationPreferences{}, true},
		{CustomTranslationPreferences{Endpoint: "https://api.deepl.com/v2/translate", APIKey: "k"}, true},
		{CustomTranslationPreferences{Endpoint: "http://translate.example/api"}, false},
		{CustomTranslationPreferences{APIKey: strings.Repeat("k", 4097)}, false},
	} {
		if row.p.Validate() != row.valid {
			t.Errorf("custom %+v", row.p)
		}
	}
	aliyun := DefaultAliyunTranslationPreferences()
	aliyun.AccessKeyID, aliyun.Region = "***", "nowhere"
	if message, ok := aliyun.Issue(); !ok || !strings.HasPrefix(message, "AccessKey ID") {
		t.Errorf("first issue %q", message)
	}
	aliyun.AccessKeyID = "LTAI"
	if message, ok := aliyun.Issue(); !ok || message != "请选择杭州或香港地域" {
		t.Errorf("region issue %q", message)
	}
	aliyun.Region, aliyun.AccessKeySecret = "cn-hongkong", "secret"
	if _, ok := aliyun.Issue(); ok || !aliyun.Ready() || aliyun.IsZero() {
		t.Errorf("ready %+v", aliyun)
	}
}

// ---- local_translation.rs ----

// Port of local_translation.rs::explicit_selection_preserves_credentials_and_never_restores_cloud, the part about the section. apply_selection changes the whole Preferences document (candidate_translations, translation_account, tencent_tmt, niutrans, custom_translation, translation_ai), so the rest moves with the document.
func TestSectionsServiceLocalTranslationExplicitSelection(t *testing.T) {
	if !(LocalTranslationPreferences{Enabled: true, TargetLanguage: "ja"}).Validate() {
		t.Error("ja rejected")
	}
	if !DefaultLocalTranslationPreferences().Validate() {
		t.Error("default rejected")
	}
	// apply_selection refuses to enable a target without a catalogue name.
	if _, ok := LocalTranslationLanguageName("xx"); ok {
		t.Error("xx named")
	}
}

// Port of local_translation.rs::stale_window_cannot_overwrite_other_preferences, the part about the section: the selection survives a round trip. The stale revision is the store's.
func TestSectionsServiceLocalTranslationStaleWindow(t *testing.T) {
	selection := LocalTranslationPreferences{Enabled: true, TargetLanguage: "fr"}
	if got := sectionsInputTestDecode[LocalTranslationPreferences](t, sectionsInputTestJSON(t, selection)); got != selection {
		t.Fatalf("round trip %+v", got)
	}
}

// Port of local_translation.rs::old_documents_remain_offline_translation_disabled, the part about the section: a document without local_translation reads the default, off. The other sections it compares keep their own defaults.
func TestSectionsServiceLocalTranslationOldDocuments(t *testing.T) {
	type document struct {
		Local   LocalTranslationPreferences `json:"local_translation"`
		Tencent TencentTmtPreferences       `json:"tencent_tmt"`
	}
	// The document starts from its defaults, as the Preferences document's reader does.
	read := document{Local: DefaultLocalTranslationPreferences(), Tencent: DefaultTencentTmtPreferences()}
	if err := sjson.Unmarshal([]byte(`{"tencent_tmt":{}}`), &read); err != nil {
		t.Fatal(err)
	}
	if read.Local != DefaultLocalTranslationPreferences() || read.Tencent != DefaultTencentTmtPreferences() {
		t.Fatalf("read %+v", read)
	}
	if got := sectionsInputTestDecode[LocalTranslationPreferences](t, `{}`); got != DefaultLocalTranslationPreferences() || got.Enabled {
		t.Fatalf("empty section %+v", got)
	}
}

// Port of local_translation.rs::explicit_selection_round_trips_and_rejects_unsupported_targets, the part about the section.
func TestSectionsServiceLocalTranslationRoundTripsAndRejectsUnsupportedTargets(t *testing.T) {
	selection := LocalTranslationPreferences{Enabled: true, TargetLanguage: "yue"}
	if !selection.Validate() {
		t.Fatal("yue rejected")
	}
	if got := sectionsInputTestDecode[LocalTranslationPreferences](t, sectionsInputTestJSON(t, selection)); got != selection {
		t.Fatalf("round trip %+v", got)
	}
	for _, language := range []string{"", "xx", "en\nignore", "english"} {
		if (LocalTranslationPreferences{Enabled: true, TargetLanguage: language}).Validate() {
			t.Errorf("%q accepted", language)
		}
	}
}

// Port of local_translation.rs::retired_targets_remain_readable_but_cannot_be_enabled, the part about the section: the retired draft targets validate but have no catalogue name, which apply_selection requires to enable one.
func TestSectionsServiceLocalTranslationRetiredTargets(t *testing.T) {
	for _, target := range []string{"pt", "tr", "cs", "uk", "bo", "mn", "ug", "yue"} {
		for _, enabled := range []bool{true, false} {
			if !(LocalTranslationPreferences{Enabled: enabled, TargetLanguage: target}).Validate() {
				t.Errorf("%s rejected", target)
			}
		}
		if _, ok := LocalTranslationLanguageName(target); ok {
			t.Errorf("%s named", target)
		}
	}
	if len(LocalTranslationLanguages) != 53 {
		t.Errorf("%d languages", len(LocalTranslationLanguages))
	}
	if _, ok := LocalTranslationLanguageName("sw"); !ok {
		t.Error("sw unnamed")
	}
}
