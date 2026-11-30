package ai

import (
	"encoding/json"
	"testing"
)

func TestProviderCatalogMatchesSharedPresetShape(t *testing.T) {
	got := ProviderCatalog()
	if len(got) != 15 || got[0].ID != "everyapi" || got[len(got)-1].ID != "custom" {
		t.Fatalf("catalog ids = %+v", got)
	}
	for _, preset := range got {
		if preset.ID == "ollama" && preset.UsesToken {
			t.Fatal("ollama unexpectedly requires a token")
		}
		if preset.ID != "ollama" && !preset.UsesToken {
			t.Fatalf("%s unexpectedly omits token", preset.ID)
		}
	}
	got[0].Models[0] = "synthetic"
	if ProviderCatalog()[0].Models[0] == "synthetic" {
		t.Fatal("catalog returned shared model slice")
	}
}

func TestParseResponseFiltersCandidatesLikeRust(t *testing.T) {
	inner := `{"candidates":[{"text":"first"},{"text":"first"},{"text":" "},{"text":"second"}]}`
	outer, err := json.Marshal(map[string]any{"choices": []any{map[string]any{"message": map[string]string{"content": "```json\n" + inner + "\n```"}}}})
	if err != nil {
		t.Fatal(err)
	}
	got, valid, err := ParseResponse(outer, 2)
	if err != nil || !valid || len(got) != 2 || got[0] != "first" || got[1] != "second" {
		t.Fatalf("got %#v/%v, err=%v", got, valid, err)
	}
}
