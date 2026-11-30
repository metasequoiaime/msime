//go:build unix

package online

import "testing"

func TestCloudDictionaryValidationRejectsUnknownOperation(t *testing.T) {
	if got := ValidateCloudDictionaryRequest([]byte(`{"operation":"unknown"}`)); got != "invalid cloud dictionary request" {
		t.Fatalf("validation = %q", got)
	}
	if got := ValidateCloudDictionaryRequest([]byte(`{"operation":"changes","after":0,"limit":1}`)); got != "" {
		t.Fatalf("changes validation = %q", got)
	}
	if got := ValidateCloudDictionaryRequest([]byte(`{"operation":"add","kind":"wubi","code":"a1","word":"合成","weight":1}`)); got == "" {
		t.Fatal("accepted an invalid Wubi code")
	}
}
