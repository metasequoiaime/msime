//go:build unix

package online

import "testing"

func TestVoiceQueryRequiresGenerationAndBoundedLanguage(t *testing.T) {
	if got := ValidateVoiceQuery([]byte(`{"language":"zh-CN","generation":0}`)); got != "invalid voice query document" {
		t.Fatalf("validation = %q", got)
	}
	if got := ValidateVoiceQuery([]byte(`{"language":"bad\u0000","generation":1}`)); got != "invalid voice query document" {
		t.Fatalf("validation = %q", got)
	}
}
