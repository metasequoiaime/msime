package translation

import (
	"encoding/json"
	"testing"

	"msime/core/prefs"
)

func TestBuildCustomDescriptorMatchesDeepLAndDeepLXShapes(t *testing.T) {
	deepl := prefs.CustomTranslationPreferences{Enabled: true, Endpoint: "https://api.deepl.com/v2/translate", APIKey: "synthetic-key"}
	value, failure := BuildCustomDescriptor(deepl, "测试", "zh", "en")
	if failure != "" {
		t.Fatalf("DeepL failure = %q", failure)
	}
	raw, _ := json.Marshal(value)
	var descriptor map[string]any
	_ = json.Unmarshal(raw, &descriptor)
	if descriptor["url"] != "https://api.deepl.com/v2/translate" || descriptor["headers"].(map[string]any)["Authorization"] != "DeepL-Auth-Key synthetic-key" {
		t.Fatalf("DeepL descriptor = %#v", descriptor)
	}
	custom := prefs.CustomTranslationPreferences{Enabled: true, Endpoint: "https://translate.synthetic.test/translate", APIKey: "synthetic-key"}
	value, failure = BuildCustomDescriptor(custom, "测试", "zh", "en")
	if failure != "" {
		t.Fatalf("DeepLX failure = %q", failure)
	}
	raw, _ = json.Marshal(value)
	_ = json.Unmarshal(raw, &descriptor)
	if descriptor["headers"].(map[string]any)["Authorization"] != "Bearer synthetic-key" {
		t.Fatalf("DeepLX descriptor = %#v", descriptor)
	}
	if _, failure = BuildCustomDescriptor(custom, "", "zh", "en"); failure != "invalid custom translation parameters" {
		t.Fatalf("invalid text failure = %q", failure)
	}
}
