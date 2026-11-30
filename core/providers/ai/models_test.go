package ai

import (
	"strings"
	"testing"
)

func TestModelsURLKeepsProviderPathAndClearsQuery(t *testing.T) {
	for endpoint, want := range map[string]string{
		"https://api.example.test/v1/chat/completions?tenant=synthetic": "https://api.example.test/v1/models",
		"https://api.example.test/v1beta/openai/chat/completions":       "https://api.example.test/v1beta/openai/models",
		"https://api.example.test/api/paas/v4/chat/completions/":        "https://api.example.test/api/paas/v4/models",
	} {
		got, err := ModelsURL(endpoint)
		if err != nil || got != want {
			t.Fatalf("ModelsURL(%q) = %q, err=%v", endpoint, got, err)
		}
	}
	if _, err := ModelsURL("http://public.example.test/v1/chat/completions"); err == nil {
		t.Fatal("accepted public cleartext endpoint")
	}
}

func TestParseModelsFiltersInvalidIDsAndCapsCount(t *testing.T) {
	body := `{"data":[{"id":"first"},{"id":""},{"id":"` + strings.Repeat("x", ModelsIDLimit+1) + `"},{"id":"second"}]}`
	models, err := ParseModels([]byte(body))
	if err != nil || len(models) != 2 || models[0] != "first" || models[1] != "second" {
		t.Fatalf("models=%v err=%v", models, err)
	}
	if _, err := ParseModels([]byte(`{"data":[]}`)); err != ErrModelsInvalid {
		t.Fatalf("empty models err=%v", err)
	}
}
