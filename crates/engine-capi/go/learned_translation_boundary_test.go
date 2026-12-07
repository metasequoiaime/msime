// SPDX-License-Identifier: MPL-2.0

package msimeengine

import "testing"

func TestLearnedTranslationNonEnglishReturnsEmptyResult(t *testing.T) {
	got, handled, err := learnedTranslationNonEnglish([]byte(`{"directory":"/synthetic/user","target_language":"fr","generation":7,"action":"lookup","items":[]}`))
	if err != nil || !handled || string(got) != `{"generation":7,"translations":[],"saved":0}` {
		t.Fatalf("result=%s handled=%v err=%v", got, handled, err)
	}
}

func TestLearnedTranslationEnglishDefersToEngine(t *testing.T) {
	got, handled, err := learnedTranslationNonEnglish([]byte(`{"directory":"/synthetic/user","target_language":"en","generation":7,"action":"lookup","items":[]}`))
	if err != nil || handled || got != nil {
		t.Fatalf("result=%s handled=%v err=%v", got, handled, err)
	}
}
