package voice

import "testing"

func TestProviderCatalogMatchesSharedVoiceTables(t *testing.T) {
	asr, polish, endpoints := ProviderCatalog()
	if len(asr) != 10 || len(polish) != 11 || len(endpoints) != 2 {
		t.Fatalf("catalog sizes = %d/%d/%d", len(asr), len(polish), len(endpoints))
	}
	if asr[0].ID != "doubao" || asr[0].Endpoint != endpoints[1].Endpoint || endpoints[1].ID != "async" {
		t.Fatalf("doubao catalog = %+v/%+v", asr[0], endpoints)
	}
	asr[0].Models = append(asr[0].Models, "synthetic")
	if len(asrProviderPresets[0].Models) != 0 {
		t.Fatal("catalog returned shared model slice")
	}
	if polish[len(polish)-1].ID != "custom" {
		t.Fatal("polish custom preset missing")
	}
}
