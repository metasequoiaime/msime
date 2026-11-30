package translation

import (
	"encoding/json"
	"testing"

	"msime/core/prefs"
)

func TestBuildTencentDescriptorKeepsSignedPayloadAndBounds(t *testing.T) {
	config := prefs.TencentTmtPreferences{Enabled: true, SecretID: "AKIDsynthetic", SecretKey: "synthetic"}
	value, failure := BuildTencentDescriptor(config, []string{"测试"}, "zh", "en", 1704067200)
	if failure != "" {
		t.Fatalf("failure = %q", failure)
	}
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	var descriptor map[string]any
	if err := json.Unmarshal(raw, &descriptor); err != nil {
		t.Fatal(err)
	}
	if descriptor["body_utf8"] != `{"ProjectId":0,"Source":"zh","SourceTextList":["测试"],"Target":"en"}` || descriptor["expected_count"] != float64(1) {
		t.Fatalf("descriptor = %#v", descriptor)
	}
	headers := descriptor["headers"].(map[string]any)
	if headers["X-TC-Region"] != "ap-guangzhou" || headers["X-TC-Version"] != "2018-03-21" || headers["Authorization"] == "" {
		t.Fatalf("headers = %#v", headers)
	}
	if _, failure := BuildTencentDescriptor(config, []string{""}, "zh", "en", 1704067200); failure != "invalid Tencent parameters" {
		t.Fatalf("invalid text failure = %q", failure)
	}
	if _, failure := BuildTencentDescriptor(config, []string{"测试"}, "zh", "en", -1); failure != "invalid Tencent parameters" {
		t.Fatalf("negative timestamp failure = %q", failure)
	}
}
