package translation

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
	"time"
	"unicode"

	"msime/core/base/sjson"
	"msime/core/base/text"
	"msime/core/prefs"
)

const (
	// TencentResponseLimit 是 Rust FFI 对响应正文的字节上限。
	TencentResponseLimit = 1 << 20
	// TencentExpectedLimit 是候选页允许的最大翻译数量。
	TencentExpectedLimit uint64 = 10
)

// BuildTencentDescriptor 构造腾讯机器翻译的 TC3 HTTP 描述符，不访问网络。
func BuildTencentDescriptor(config prefs.TencentTmtPreferences, texts []string, source, target string, timestamp int64) (any, string) {
	if !config.Enabled {
		return nil, ""
	}
	id := strings.TrimSpace(config.SecretID)
	key := strings.TrimSpace(config.SecretKey)
	region := strings.TrimSpace(config.Region)
	if !prefs.IsValidCredential(id) || !prefs.IsValidCredential(key) || !text.IsBoundedASCIIIdentifier(id, 4096) || len(region) > 64 || !text.IsASCIIAlphanumericDash(region) || !SupportedTranslationPair(source, target) || len(texts) == 0 || len(texts) > int(TencentExpectedLimit) || timestamp < 0 {
		return nil, "invalid Tencent parameters"
	}
	for _, value := range texts {
		if !ValidTranslationSourceText(value) {
			return nil, "invalid Tencent parameters"
		}
	}
	utc := time.Unix(timestamp, 0).UTC()
	if utc.Year() < 1970 || utc.Year() > 9999 {
		return nil, "invalid Tencent timestamp"
	}
	date := utc.Format("2006-01-02")
	host := "tmt.tencentcloudapi.com"
	payloadValue := struct {
		ProjectID      int      `json:"ProjectId"`
		Source         string   `json:"Source"`
		SourceTextList []string `json:"SourceTextList"`
		Target         string   `json:"Target"`
	}{ProjectID: 0, Source: source, SourceTextList: texts, Target: target}
	payload, err := sjson.Marshal(payloadValue)
	if err != nil {
		return nil, "invalid Tencent batch"
	}
	payloadHash := sha256Hex(payload)
	canonical := "POST\n/\n\ncontent-type:application/json; charset=utf-8\nhost:" + host + "\nx-tc-action:texttranslatebatch\n\ncontent-type;host;x-tc-action\n" + payloadHash
	stringToSign := "TC3-HMAC-SHA256\n" + hex.EncodeToString(sha256Bytes([]byte(canonical)))
	dateKey := hmacSHA256([]byte("TC3"+key), date)
	serviceKey := hmacSHA256(dateKey, "tmt")
	signingKey := hmacSHA256(serviceKey, "tc3_request")
	signature := hex.EncodeToString(hmacSHA256(signingKey, stringToSign))
	scope := date + "/tmt/tc3_request"
	authorization := "TC3-HMAC-SHA256 Credential=" + id + "/" + scope + ", SignedHeaders=content-type;host;x-tc-action, Signature=" + signature
	if region == "" {
		region = "ap-guangzhou"
	}
	headers := map[string]string{
		"Content-Type":   "application/json; charset=utf-8",
		"Host":           "tmt.tencentcloudapi.com",
		"X-TC-Action":    "TextTranslateBatch",
		"X-TC-Region":    region,
		"X-TC-Timestamp": fmt.Sprintf("%d", timestamp),
		"X-TC-Version":   "2018-03-21",
		"Authorization":  authorization,
	}
	return map[string]any{
		"url":                "https://tmt.tencentcloudapi.com",
		"method":             "POST",
		"headers":            headers,
		"body_utf8":          string(payload),
		"timeout_ms":         2500,
		"max_response_bytes": 1 << 20,
		"expected_count":     len(texts),
	}, ""
}

func sha256Bytes(value []byte) []byte {
	digest := sha256.Sum256(value)
	return digest[:]
}

func sha256Hex(value []byte) string { return hex.EncodeToString(sha256Bytes(value)) }

func hmacSHA256(key []byte, value string) []byte {
	mac := hmac.New(sha256.New, key)
	_, _ = mac.Write([]byte(value))
	return mac.Sum(nil)
}

// ParseTencentResponse 解析腾讯翻译响应。正文格式或翻译数量不匹配时返回 nil，
// 每个翻译槽位都会保留，无法显示的翻译写成 nil。
func ParseTencentResponse(body []byte, expected uint64) ([]any, bool, error) {
	if len(body) > TencentResponseLimit || expected == 0 || expected > TencentExpectedLimit {
		return nil, false, fmt.Errorf("invalid Tencent response buffer")
	}
	var root map[string]any
	if err := sjson.Unmarshal(body, &root); err != nil {
		return nil, true, nil
	}
	response, ok := root["Response"].(map[string]any)
	if !ok {
		return nil, true, nil
	}
	if errorValue, exists := response["Error"]; exists && errorValue != nil {
		return nil, true, nil
	}
	values, ok := response["TargetTextList"].([]any)
	if !ok || uint64(len(values)) != expected {
		return nil, true, nil
	}
	out := make([]any, len(values))
	for i, value := range values {
		text, ok := value.(string)
		if !ok {
			return nil, true, nil
		}
		out[i] = formatTencentGloss(text)
	}
	return out, true, nil
}

func formatTencentGloss(text string) any {
	if formatted, ok := FormatGloss(text); ok {
		return formatted
	}
	return nil
}

// FormatGloss 将翻译文本中的空白折叠为一个空格，并拒绝空文本、控制字符和超长结果。
func FormatGloss(text string) (string, bool) {
	var b strings.Builder
	pendingSpace := false
	for _, r := range text {
		if r == ' ' || r == '\t' || r == '\r' || r == '\n' {
			if b.Len() > 0 {
				pendingSpace = true
			}
			continue
		}
		if unicode.IsControl(r) {
			return "", false
		}
		if pendingSpace {
			b.WriteByte(' ')
			pendingSpace = false
		}
		b.WriteRune(r)
	}
	if b.Len() == 0 || b.Len() > 4096 {
		return "", false
	}
	return b.String(), true
}
