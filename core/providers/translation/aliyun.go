package translation

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"sort"
	"strings"
	"time"

	"msime/core/base/sjson"
	"msime/core/base/text"
	"msime/core/prefs"
)

const aliyunTranslationResponseLimit = 262144

// BuildAliyunDescriptor 构造阿里云机器翻译 ACS3 请求描述符，不访问网络。
func BuildAliyunDescriptor(config prefs.AliyunTranslationPreferences, value, source, target string, timestamp int64, nonce string) (any, bool) {
	if !config.Enabled || !config.Ready() || !ValidTranslationSourceText(value) || !SupportedTranslationPair(source, target) || !text.IsBoundedASCIIIdentifier(nonce, 128) || nonce == "" || timestamp < 0 {
		return nil, false
	}
	utc := time.Unix(timestamp, 0).UTC()
	if year := utc.Year(); year < 1970 || year > 9999 {
		return nil, false
	}
	host, ok := aliyunHost(config.Region)
	if !ok {
		return nil, false
	}
	action := "TranslateGeneral"
	scene := "general"
	if config.Edition == "professional" {
		action = "Translate"
		scene = config.Scene
	}
	body := formEncodePairs([][2]string{
		{"FormatType", "text"},
		{"Scene", scene},
		{"SourceLanguage", source},
		{"SourceText", value},
		{"TargetLanguage", target},
	})
	payloadHash := sha256Hex([]byte(body))
	headers := map[string]string{
		"content-type":          "application/x-www-form-urlencoded; charset=utf-8",
		"host":                  host,
		"x-acs-action":          action,
		"x-acs-content-sha256":  payloadHash,
		"x-acs-date":            utc.Format("2006-01-02T15:04:05Z"),
		"x-acs-signature-nonce": nonce,
		"x-acs-version":         "2018-10-12",
	}
	signedHeaders := sortedHeaderNames(headers)
	canonicalHeaders := strings.Builder{}
	for _, key := range signedHeaders {
		canonicalHeaders.WriteString(key)
		canonicalHeaders.WriteByte(':')
		canonicalHeaders.WriteString(headers[key])
		canonicalHeaders.WriteByte('\n')
	}
	canonical := "POST\n/\n\n" + canonicalHeaders.String() + "\n" + strings.Join(signedHeaders, ";") + "\n" + payloadHash
	toSign := "ACS3-HMAC-SHA256\n" + sha256Hex([]byte(canonical))
	mac := hmac.New(sha256.New, []byte(config.AccessKeySecret))
	_, _ = mac.Write([]byte(toSign))
	signature := hex.EncodeToString(mac.Sum(nil))
	headers["Authorization"] = "ACS3-HMAC-SHA256 Credential=" + config.AccessKeyID + ",SignedHeaders=" + strings.Join(signedHeaders, ";") + ",Signature=" + signature
	headers["Accept"] = "application/json"
	return map[string]any{
		"url":                "https://" + host + "/",
		"method":             "POST",
		"headers":            headers,
		"body_utf8":          body,
		"timeout_ms":         2500,
		"max_response_bytes": aliyunTranslationResponseLimit,
	}, true
}

func aliyunHost(region string) (string, bool) {
	switch region {
	case "cn-hangzhou":
		return "mt.cn-hangzhou.aliyuncs.com", true
	case "cn-hongkong":
		return "mt.aliyuncs.com", true
	default:
		return "", false
	}
}

func sortedHeaderNames(headers map[string]string) []string {
	keys := make([]string, 0, len(headers))
	for key := range headers {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

func formEncodePairs(pairs [][2]string) string {
	var out strings.Builder
	for i, pair := range pairs {
		if i > 0 {
			out.WriteByte('&')
		}
		out.WriteString(formEncode(pair[0]))
		out.WriteByte('=')
		out.WriteString(formEncode(pair[1]))
	}
	return out.String()
}

func formEncode(value string) string {
	const hexDigits = "0123456789ABCDEF"
	var out strings.Builder
	for i := 0; i < len(value); i++ {
		b := value[i]
		if b >= 'A' && b <= 'Z' || b >= 'a' && b <= 'z' || b >= '0' && b <= '9' || strings.ContainsRune("*-._", rune(b)) {
			out.WriteByte(b)
		} else if b == ' ' {
			out.WriteByte('+')
		} else {
			out.WriteByte('%')
			out.WriteByte(hexDigits[b>>4])
			out.WriteByte(hexDigits[b&15])
		}
	}
	return out.String()
}

// ParseAliyunResponse 解析阿里云翻译响应。合法空回答返回 valid=true 且 translation 为空。
func ParseAliyunResponse(body []byte) (translation string, valid bool) {
	if len(body) > aliyunTranslationResponseLimit {
		return "", false
	}
	var root map[string]json.RawMessage
	if sjson.Unmarshal(body, &root) != nil {
		return "", false
	}
	var code uint64
	if raw := root["Code"]; len(raw) == 0 || json.Unmarshal(raw, &code) != nil || code != 200 {
		return "", false
	}
	var data map[string]json.RawMessage
	if raw := root["Data"]; len(raw) == 0 || sjson.Unmarshal(raw, &data) != nil {
		return "", false
	}
	raw := bytes.TrimSpace(data["Translated"])
	if len(raw) == 0 || raw[0] != '"' || json.Unmarshal(raw, &translation) != nil || len(translation) > 4096 {
		return "", false
	}
	if strings.Trim(translation, " \t\r\n") == "" {
		return "", true
	}
	formatted, ok := FormatGloss(translation)
	if !ok {
		return "", false
	}
	return formatted, true
}
