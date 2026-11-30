package translation

import (
	"encoding/json"
	"testing"

	"msime/core/prefs"
)

func TestBuildAliyunDescriptorKeepsACS3SignatureAndFormBytes(t *testing.T) {
	config := prefs.AliyunTranslationPreferences{
		Enabled:         true,
		AccessKeyID:     "synthetic-id",
		AccessKeySecret: "synthetic-secret",
		Region:          "cn-hangzhou",
		Edition:         "general",
		Scene:           "social",
	}
	value, ok := BuildAliyunDescriptor(config, "合成 &+测试", "zh", "en", 1704067200, "synthetic-nonce")
	if !ok {
		t.Fatal("descriptor was rejected")
	}
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	var descriptor struct {
		URL     string            `json:"url"`
		Headers map[string]string `json:"headers"`
		Body    string            `json:"body_utf8"`
	}
	if err := json.Unmarshal(raw, &descriptor); err != nil {
		t.Fatal(err)
	}
	if descriptor.URL != "https://mt.cn-hangzhou.aliyuncs.com/" {
		t.Fatalf("url = %q", descriptor.URL)
	}
	if descriptor.Body != "FormatType=text&Scene=general&SourceLanguage=zh&SourceText=%E5%90%88%E6%88%90+%26%2B%E6%B5%8B%E8%AF%95&TargetLanguage=en" {
		t.Fatalf("body = %q", descriptor.Body)
	}
	if descriptor.Headers["x-acs-date"] != "2024-01-01T00:00:00Z" {
		t.Fatalf("date = %q", descriptor.Headers["x-acs-date"])
	}
	if got := descriptor.Headers["Authorization"]; got != "ACS3-HMAC-SHA256 Credential=synthetic-id,SignedHeaders=content-type;host;x-acs-action;x-acs-content-sha256;x-acs-date;x-acs-signature-nonce;x-acs-version,Signature=64be86f887987f5025bf13b70be2ee308a3a148e7583c7129360b9d8830c2471" {
		t.Fatalf("authorization = %q", got)
	}
}

func TestBuildAliyunDescriptorUsesProfessionalRegionAndScene(t *testing.T) {
	config := prefs.AliyunTranslationPreferences{
		Enabled:         true,
		AccessKeyID:     "synthetic-id",
		AccessKeySecret: "synthetic-secret",
		Region:          "cn-hongkong",
		Edition:         "professional",
		Scene:           "medical",
	}
	value, ok := BuildAliyunDescriptor(config, "合成", "zh", "en", 1704067200, "nonce")
	if !ok {
		t.Fatal("descriptor was rejected")
	}
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	var descriptor struct {
		URL     string            `json:"url"`
		Headers map[string]string `json:"headers"`
		Body    string            `json:"body_utf8"`
	}
	if err := json.Unmarshal(raw, &descriptor); err != nil {
		t.Fatal(err)
	}
	if descriptor.URL != "https://mt.aliyuncs.com/" || descriptor.Headers["x-acs-action"] != "Translate" {
		t.Fatalf("descriptor endpoint = %#v", descriptor)
	}
	if descriptor.Body != "FormatType=text&Scene=medical&SourceLanguage=zh&SourceText=%E5%90%88%E6%88%90&TargetLanguage=en" {
		t.Fatalf("body = %q", descriptor.Body)
	}
	config.Region = "evil.invalid"
	if _, ok := BuildAliyunDescriptor(config, "合成", "zh", "en", 1704067200, "nonce"); ok {
		t.Fatal("invalid region was accepted")
	}
}

func TestParseAliyunResponseKeepsEmptyAndRejectsInvalidAnswers(t *testing.T) {
	if got, valid := ParseAliyunResponse([]byte(`{"Code":200,"Data":{"Translated":""}}`)); !valid || got != "" {
		t.Fatalf("empty = %q, valid=%v", got, valid)
	}
	if got, valid := ParseAliyunResponse([]byte(`{"Code":200,"Data":{"Translated":"synthetic\nanswer"}}`)); !valid || got != "synthetic answer" {
		t.Fatalf("formatted = %q, valid=%v", got, valid)
	}
	for _, body := range []string{
		`{"Code":10013,"Data":{"Translated":"stale"}}`,
		`{"Code":"200","Data":{"Translated":"wrong"}}`,
		`{"Code":200,"Data":{}}`,
		`{"Code":200,"Data":{"Translated":null}}`,
		`{"Code":200,"Data":{"Translated":"invalid\u0000answer"}}`,
		`not json`,
	} {
		if _, valid := ParseAliyunResponse([]byte(body)); valid {
			t.Fatalf("invalid body accepted: %s", body)
		}
	}
}
