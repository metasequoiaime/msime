// SPDX-License-Identifier: MPL-2.0

package msimeengine

import "testing"

func TestEnglishCanonicalCorrectionUsesGoWithoutEngine(t *testing.T) {
	got, handled, err := englishCanonicalCorrection([]byte(`{"prefix":"im","limit":3,"correction":true}`), "/synthetic/resources")
	if err != nil || !handled || string(got) != `{"prefix":"im","items":["im","I'm"]}` {
		t.Fatalf("result=%s handled=%v err=%v", got, handled, err)
	}
	got, handled, err = englishCanonicalCorrection([]byte(`{"prefix":"im","limit":3,"correction":true,"completions":true}`), "/synthetic/resources")
	if err != nil || !handled || string(got) != `{"prefix":"im","items":["im","I'm"],"corrected":true}` {
		t.Fatalf("display=%s handled=%v err=%v", got, handled, err)
	}
}

func TestEnglishProtectedWordKeepsOriginal(t *testing.T) {
	got, handled, err := englishCanonicalCorrection([]byte(`{"prefix":"LOL","limit":3,"correction":true}`), "/synthetic/resources")
	if err != nil || !handled || string(got) != `{"prefix":"LOL","items":["LOL"]}` {
		t.Fatalf("result=%s handled=%v err=%v", got, handled, err)
	}
}

func TestEnglishCanonicalCorrectionDefersDatabaseCases(t *testing.T) {
	got, handled, err := englishCanonicalCorrection([]byte(`{"prefix":"teh","limit":3,"correction":true}`), "/synthetic/resources")
	if err != nil || handled || got != nil {
		t.Fatalf("result=%s handled=%v err=%v", got, handled, err)
	}
}
