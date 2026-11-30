package translation

import (
	"crypto/md5"
	"encoding/hex"
	"fmt"
	"strings"
	"unicode"

	"msime/core/base/sjson"
	"msime/core/base/text"
	"msime/core/base/weburl"
	"msime/core/prefs"
)

const translationResponseLimit = 1 << 20

// BuildCustomDescriptor 构造 DeepL 或 DeepLX 兼容服务的请求描述符，不访问网络。
func BuildCustomDescriptor(config prefs.CustomTranslationPreferences, value, source, target string) (any, string) {
	endpoint := strings.TrimSpace(config.Endpoint)
	apiKey := strings.TrimSpace(config.APIKey)
	if !config.Enabled {
		return nil, ""
	}
	if !prefs.IsSupportedEndpoint(endpoint) || !text.IsBoundedText(apiKey, 4096) || value == "" || !text.IsBoundedText(value, 160) || !ValidTranslationSourceText(value) || !validCustomLanguage(source) || !validCustomLanguage(target) {
		return nil, "invalid custom translation parameters"
	}
	deepl := isDeepLEndpoint(endpoint)
	if deepl && apiKey == "" {
		return nil, "invalid custom translation parameters"
	}
	headers := map[string]string{"Content-Type": "application/json"}
	var url string
	var body any
	if deepl {
		host := "api.deepl.com"
		if strings.HasSuffix(apiKey, ":fx") {
			host = "api-free.deepl.com"
		}
		headers["Authorization"] = "DeepL-Auth-Key " + apiKey
		url = "https://" + host + "/v2/translate"
		body = map[string]any{"source_lang": strings.ToUpper(source), "target_lang": deeplTargetLanguage(target), "text": []string{value}}
	} else {
		if apiKey != "" {
			headers["Authorization"] = "Bearer " + apiKey
		}
		url = endpoint
		body = map[string]any{"source_lang": strings.ToUpper(source), "target_lang": strings.ToUpper(target), "text": value}
	}
	return map[string]any{"url": url, "method": "POST", "headers": headers, "body": body, "timeout_ms": 2500, "max_response_bytes": 1 << 20}, ""
}

func validCustomLanguage(value string) bool {
	if value == "" || len(value) > 16 {
		return false
	}
	for _, b := range []byte(value) {
		if !(b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' || b == '-') {
			return false
		}
	}
	return true
}

func isDeepLEndpoint(endpoint string) bool {
	parsed, err := weburl.Parse(endpoint)
	if err != nil || parsed.Scheme() != "https" {
		return false
	}
	host, ok := parsed.Host()
	if !ok {
		return false
	}
	host = strings.ToLower(host)
	return host == "api.deepl.com" || host == "api-free.deepl.com"
}

func deeplTargetLanguage(value string) string {
	switch strings.ToLower(value) {
	case "zh":
		return "ZH-HANS"
	case "en":
		return "EN-US"
	default:
		return strings.ToUpper(value)
	}
}

// BuildNiuTransDescriptor 构造小牛翻译 v2 的表单请求描述符，不访问网络。
func BuildNiuTransDescriptor(config prefs.NiuTransPreferences, value, source, target, timestamp string) (any, string) {
	if !config.Enabled {
		return nil, ""
	}
	appID := strings.TrimSpace(config.AppID)
	apiKey := strings.TrimSpace(config.APIKey)
	if !prefs.UsableCredential(appID) || !prefs.UsableCredential(apiKey) || !ValidTranslationSourceText(value) || timestamp == "" || len(timestamp) > 20 || !text.IsASCIIDigits(timestamp) || !SupportedTranslationPair(source, target) {
		return nil, "invalid NiuTrans parameters"
	}
	canonical := "apikey=" + apiKey + "&appId=" + appID + "&from=" + source + "&srcText=" + value + "&timestamp=" + timestamp + "&to=" + target
	digest := md5.Sum([]byte(canonical))
	auth := hex.EncodeToString(digest[:])
	body := "from=" + percentEncode(source) + "&to=" + percentEncode(target) + "&appId=" + percentEncode(appID) + "&timestamp=" + percentEncode(timestamp) + "&srcText=" + percentEncode(value) + "&authStr=" + auth
	return map[string]any{
		"url":                "https://api.niutrans.com/v2/text/translate",
		"method":             "POST",
		"headers":            map[string]string{"Content-Type": "application/x-www-form-urlencoded; charset=utf-8"},
		"body_utf8":          body,
		"timeout_ms":         2500,
		"max_response_bytes": 1 << 20,
	}, ""
}

func percentEncode(value string) string {
	const hexDigits = "0123456789ABCDEF"
	var out strings.Builder
	for i := 0; i < len(value); i++ {
		b := value[i]
		if b >= 'A' && b <= 'Z' || b >= 'a' && b <= 'z' || b >= '0' && b <= '9' || strings.ContainsRune("-_.~", rune(b)) {
			out.WriteByte(b)
			continue
		}
		out.WriteByte('%')
		out.WriteByte(hexDigits[b>>4])
		out.WriteByte(hexDigits[b&15])
	}
	return out.String()
}

func errResponseBuffer(name string) error {
	return fmt.Errorf("invalid %s response buffer", name)
}

// ParseAIResponse 解析 Chat Completions 的 JSON 翻译响应。
func ParseAIResponse(body []byte) (string, bool, error) {
	if len(body) > translationResponseLimit {
		return "", false, errResponseBuffer("AI translation")
	}
	var outer map[string]any
	if err := sjson.Unmarshal(body, &outer); err != nil {
		return "", true, nil
	}
	if value, exists := outer["error"]; exists && value != nil {
		return "", true, nil
	}
	choices, ok := outer["choices"].([]any)
	if !ok || len(choices) == 0 {
		return "", true, nil
	}
	choice, ok := choices[0].(map[string]any)
	if !ok {
		return "", true, nil
	}
	message, ok := choice["message"].(map[string]any)
	if !ok {
		return "", true, nil
	}
	content, ok := message["content"].(string)
	if !ok {
		return "", true, nil
	}
	inner, ok := stripCodeFence(content)
	if !ok {
		return "", true, nil
	}
	var document map[string]any
	if err := sjson.Unmarshal([]byte(inner), &document); err != nil {
		return "", true, nil
	}
	text, ok := document["translation"].(string)
	if !ok {
		return "", true, nil
	}
	text = strings.TrimSpace(text)
	if text == "" || len([]rune(text)) > 4096 || strings.IndexFunc(text, unicode.IsControl) >= 0 {
		return "", true, nil
	}
	return text, true, nil
}

// ParseNiuTransResponse 解析 NiuTrans v2 的 JSON 响应。
func ParseNiuTransResponse(body []byte) (string, bool, error) {
	if len(body) > translationResponseLimit {
		return "", false, errResponseBuffer("NiuTrans")
	}
	var root map[string]any
	if err := sjson.Unmarshal(body, &root); err != nil {
		return "", true, nil
	}
	if _, exists := root["errorCode"]; exists {
		return "", true, nil
	}
	if _, exists := root["errorMsg"]; exists {
		return "", true, nil
	}
	text, ok := root["tgtText"].(string)
	if !ok {
		return "", true, nil
	}
	text, ok = FormatGloss(text)
	if !ok {
		return "", true, nil
	}
	return text, true, nil
}

// ParseCustomResponse 解析自定义翻译服务支持的多种 JSON 响应形状。
func ParseCustomResponse(body []byte) (string, bool, error) {
	if len(body) > translationResponseLimit {
		return "", false, errResponseBuffer("custom translation")
	}
	var root any
	if err := sjson.Unmarshal(body, &root); err != nil {
		return "", true, nil
	}
	value, ok := root.(map[string]any)
	if !ok || translationResponseHasError(value) {
		return "", true, nil
	}
	if code, exists := value["code"]; exists && !translationResponseCodeOK(code) {
		return "", true, nil
	}
	for _, key := range []string{"data", "translation", "result"} {
		if text, found := translationResponseValueText(value[key]); found {
			if formatted, valid := FormatGloss(text); valid {
				return formatted, true, nil
			}
			return "", true, nil
		}
		if values, isArray := value[key].([]any); isArray && len(values) > 0 {
			if text, found := translationResponseValueText(values[0]); found {
				if formatted, valid := FormatGloss(text); valid {
					return formatted, true, nil
				}
				return "", true, nil
			}
		}
	}
	if values, ok := value["translations"].([]any); ok && len(values) > 0 {
		if text, found := translationResponseValueText(values[0]); found {
			if formatted, valid := FormatGloss(text); valid {
				return formatted, true, nil
			}
		}
	}
	return "", true, nil
}

func translationResponseHasError(value map[string]any) bool {
	errorValue, exists := value["error"]
	if !exists || errorValue == nil {
		return false
	}
	if flag, ok := errorValue.(bool); ok && !flag {
		return false
	}
	if message, ok := errorValue.(string); ok && message == "" {
		return false
	}
	return true
}

func translationResponseCodeOK(value any) bool {
	switch code := value.(type) {
	case uint64:
		return code == 200
	case int64:
		return code == 200
	case string:
		return code == "200"
	default:
		return false
	}
}

func translationResponseValueText(value any) (string, bool) {
	if text, ok := value.(string); ok {
		return text, text != ""
	}
	object, ok := value.(map[string]any)
	if !ok {
		return "", false
	}
	for _, key := range []string{"text", "translation", "data"} {
		if text, ok := object[key].(string); ok && text != "" {
			return text, true
		}
	}
	return "", false
}

func stripCodeFence(content string) (string, bool) {
	trimmed := strings.TrimSpace(content)
	if !strings.HasPrefix(trimmed, "```") || !strings.HasSuffix(trimmed, "```") {
		return trimmed, true
	}
	fenced := strings.TrimSuffix(strings.TrimPrefix(trimmed, "```"), "```")
	if newline := strings.IndexByte(fenced, '\n'); newline >= 0 {
		return fenced[newline+1:], true
	}
	return fenced, true
}
