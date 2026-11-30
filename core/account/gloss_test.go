package account

import (
	"strings"
	"testing"
)

func TestTranslateRequestBodyFollowsAccountContract(t *testing.T) {
	body, failure := TranslateRequestBody(TranslateRequest{Texts: []string{"水杉", "输入法"}, SourceLang: "zh", TargetLang: "en-us"})
	if failure.Err != "" || string(body) != `{"texts":["水杉","输入法"],"source_lang":"ZH","target_lang":"EN-US"}` {
		t.Fatalf("body=%s failure=%v", body, failure)
	}
	if _, failure := TranslateRequestBody(TranslateRequest{Texts: []string{strings.Repeat("a", MaxTranslateTextBytes+1)}, SourceLang: "zh", TargetLang: "en"}); failure.Code() != "account_invalid" {
		t.Fatalf("oversize failure=%v", failure)
	}
}

func TestTranslateResponseNullsOnlyUnusableItems(t *testing.T) {
	texts := []string{"苹果", "香蕉", "梨", "桃", "杏"}
	body := []byte(`{"code":200,"data":[" apple\n","香蕉","bad\u0007value","\t","peach\tblossom"]}`)
	got, failure := TranslateResponse(texts, 200, body, nil)
	if failure.Err != "" || len(got.Translations) != len(texts) || got.Translations[0] == nil || *got.Translations[0] != "apple" || got.Translations[1] != nil || got.Translations[2] != nil || got.Translations[3] != nil || got.Translations[4] == nil || *got.Translations[4] != "peach blossom" {
		t.Fatalf("got=%+v failure=%v", got, failure)
	}
}
