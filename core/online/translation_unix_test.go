//go:build unix

package online

import "testing"

func TestTranslationQueryRejectsInvalidProviderBeforeSocket(t *testing.T) {
	query := []byte(`{"generation":1,"candidates":["合成"],"provider":"unknown"}`)
	if got := ValidateTranslationQuery(query); got != "invalid translation query document" {
		t.Fatalf("validation = %q", got)
	}
}

func TestParseTranslationResponseKeepsOnlyRequestedCandidates(t *testing.T) {
	query := translationQuery{Candidates: []string{"合成"}, Sentence: false}
	data := []byte(`{"translations":[{"text":"合成","translation":"synthetic"}]}`)
	translations, ok := parseTranslationResponse(data, query)
	if !ok || len(translations) != 1 || translations[0].Translation != "synthetic" {
		t.Fatalf("translations=%+v ok=%v", translations, ok)
	}
	data = []byte(`{"translations":[{"text":"其他","translation":"synthetic"}]}`)
	if _, ok := parseTranslationResponse(data, query); ok {
		t.Fatal("unexpected translation for an unrequested candidate")
	}
}

func TestTranslationOffDoesNotNeedSocket(t *testing.T) {
	query := []byte(`{"generation":1,"candidates":["合成"],"provider":"none"}`)
	translations, ok := Translate(query, "/missing/provider.sock")
	if !ok || translations == nil || len(translations) != 0 {
		t.Fatalf("translations=%v ok=%v", translations, ok)
	}
}
