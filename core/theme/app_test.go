package theme

import (
	"testing"

	"msime/core/base/sjson"
)

func TestAppThemeCatalogMatchesRustShape(t *testing.T) {
	entries := AppThemeCatalog()
	if len(entries) != 5 {
		t.Fatalf("catalog has %d entries", len(entries))
	}
	if entries[0].ID.ID() != "siji" || entries[0].Season != nil || !entries[0].Seasonal {
		t.Fatalf("seasonal entry = %+v", entries[0])
	}
	if entries[1].ID.ID() != "chunya" || entries[1].Season == nil || entries[1].Season.ID() != "spring" || entries[1].Seasonal {
		t.Fatalf("fixed entry = %+v", entries[1])
	}
	if entries[0].Dark.OnAccent != "#3D3014" || entries[0].Dark.Accent != "#F3C14F" {
		t.Fatalf("seasonal autumn preview = %+v", entries[0].Dark)
	}
	if entries[1].Light.CandidateAccent != "#267308" || entries[1].Light.OnAccent != "#FFFFFF" {
		t.Fatalf("spring light = %+v", entries[1].Light)
	}
	if _, err := sjson.Marshal(entries); err != nil {
		t.Fatal(err)
	}
}

func TestResolveAppThemeMatchesRustColours(t *testing.T) {
	request := []byte(`{"app_theme":"siji","month":10,"dark":true}`)
	got, err := ResolveAppThemeJSON(request)
	if err != nil {
		t.Fatal(err)
	}
	if got.ID.ID() != "siji" || got.Season.ID() != "autumn" || got.Accent != "#F3C14F" || got.AccentSoft != "#F3C14F40" || got.OnAccent != "#3D3014" || got.Background != "#1C1910" || got.Card != "#28241A" || got.Hair != "#2A2F2A" || got.CandidateAccent != "#F3C14F" {
		t.Fatalf("autumn dark = %+v", got)
	}
	fixed, err := ResolveAppThemeJSON([]byte(`{"app_theme":"chunya","month":10,"dark":false}`))
	if err != nil || fixed.Season.ID() != "spring" || fixed.Accent != "#4E9A3A" || fixed.OnAccent != "#FFFFFF" || fixed.CandidateAccent != "#267308" {
		t.Fatalf("fixed spring = %+v, err=%v", fixed, err)
	}
	if _, err := ResolveAppThemeJSON([]byte(`{"app_theme":"unknown","month":10,"dark":false}`)); err == nil {
		t.Fatal("unknown app theme accepted")
	}
}
