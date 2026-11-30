package translation

import (
	"encoding/json"
	"testing"

	"msime/core/prefs"
)

func TestBuildNiuTransDescriptorKeepsMD5AndPercentEncoding(t *testing.T) {
	config := prefs.NiuTransPreferences{Enabled: true, AppID: "app-id", APIKey: "api-key"}
	value, failure := BuildNiuTransDescriptor(config, "hello", "en", "zh", "1704067200000")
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
	if descriptor["body_utf8"] != "from=en&to=zh&appId=app-id&timestamp=1704067200000&srcText=hello&authStr=6da3515e010ef871b66e4e31ff5ba580" {
		t.Fatalf("body = %#v", descriptor["body_utf8"])
	}
	if _, failure := BuildNiuTransDescriptor(config, "", "en", "zh", "1704067200000"); failure != "invalid NiuTrans parameters" {
		t.Fatalf("invalid text failure = %q", failure)
	}
}
