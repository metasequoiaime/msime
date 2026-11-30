package account

import (
	"context"
	"net/http"
	"strings"
	"time"

	"msime/core/base/sjson"
	"msime/core/base/text"
)

const (
	TranslatePath             = "/v1/translate"
	MaxTranslateTexts         = 32
	MaxTranslateTextBytes     = 8192
	MaxTranslateRequestBytes  = 65536
	MaxTranslationBytes       = 65536
	MaxUsableTranslationBytes = 4096
	maxTranslateResponseBytes = 2*MaxTranslateTexts*MaxTranslationBytes + 4096
)

type TranslateRequest struct {
	Texts      []string `json:"texts"`
	SourceLang string   `json:"source_lang"`
	TargetLang string   `json:"target_lang"`
}

// AccountTranslations 与请求文本逐项对应，无法安全交给宿主的一项为 nil。
type AccountTranslations struct {
	Translations []*string `json:"translations"`
}

func (c *BackendClient) Translate(ctx context.Context, request TranslateRequest, timeout time.Duration, token string) (AccountTranslations, error) {
	if !text.IsLowerHex(token, 64) {
		return AccountTranslations{}, Failure{Err: Invalid}
	}
	body, failure := TranslateRequestBody(request)
	if failure.Err != "" {
		return AccountTranslations{}, failure
	}
	policy := requestPolicy{
		requestLimit: MaxTranslateRequestBytes, responseLimit: maxTranslateResponseBytes,
		timeout: timeout, accept: "application/json",
	}
	data, err := c.requestDetailed(ctx, http.MethodPost, TranslatePath, &token, body, policy)
	if err != nil {
		return AccountTranslations{}, err
	}
	translated, failure := TranslateResponse(request.Texts, http.StatusOK, data, nil)
	if failure.Err != "" {
		return AccountTranslations{}, failure
	}
	return translated, nil
}

func TranslateRequestBody(request TranslateRequest) ([]byte, Failure) {
	if len(request.Texts) == 0 || len(request.Texts) > MaxTranslateTexts || !validTranslateLanguage(request.SourceLang) || !validTranslateLanguage(request.TargetLang) {
		return nil, Failure{Err: Invalid}
	}
	for _, value := range request.Texts {
		if strings.TrimSpace(value) == "" || len(value) > MaxTranslateTextBytes {
			return nil, Failure{Err: Invalid}
		}
	}
	body, err := sjson.Marshal(struct {
		Texts      []string `json:"texts"`
		SourceLang string   `json:"source_lang"`
		TargetLang string   `json:"target_lang"`
	}{request.Texts, strings.ToUpper(request.SourceLang), strings.ToUpper(request.TargetLang)})
	if err != nil {
		return nil, Failure{Err: Invalid}
	}
	if len(body) > MaxTranslateRequestBytes {
		return nil, TooLarge()
	}
	return body, Failure{}
}

func TranslateResponse(texts []string, status uint16, body []byte, retryAfter *string) (AccountTranslations, Failure) {
	if status < 200 || status >= 300 {
		return AccountTranslations{}, FailureFromHTTPResponse(status, body, retryAfter)
	}
	var response struct {
		Code uint64   `json:"code"`
		Data []string `json:"data"`
	}
	if sjson.Unmarshal(body, &response) != nil || response.Code != 200 || len(response.Data) != len(texts) {
		return AccountTranslations{}, Failure{Err: Unavailable}
	}
	for _, value := range response.Data {
		if len(value) > MaxTranslationBytes {
			return AccountTranslations{}, Failure{Err: Unavailable}
		}
	}
	translations := make([]*string, len(texts))
	for index, value := range response.Data {
		translations[index] = normalizeTranslation(value, texts[index])
	}
	return AccountTranslations{Translations: translations}, Failure{}
}

func validTranslateLanguage(value string) bool {
	if len(value) < 2 || len(value) > 16 {
		return false
	}
	for index := 0; index < len(value); index++ {
		if !((value[index] >= 'a' && value[index] <= 'z') || (value[index] >= 'A' && value[index] <= 'Z') || value[index] == '-') {
			return false
		}
	}
	return true
}

func normalizeTranslation(value, source string) *string {
	value = strings.NewReplacer("\t", " ", "\n", " ", "\r", " ").Replace(value)
	value = strings.TrimSpace(value)
	if value == "" || len(value) > MaxUsableTranslationBytes || text.HasDisallowedControlWithOptions(value, false) || value == strings.TrimSpace(source) {
		return nil
	}
	return &value
}
