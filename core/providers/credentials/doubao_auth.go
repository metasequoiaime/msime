package credentials

import (
	"strings"
	"uuid"

	"msime/core/base/text"
)

// DoubaoAuthHeaders 生成豆包语音请求的敏感认证头。调用方只能把结果交给当前请求，不得记录或持久化。
func DoubaoAuthHeaders(mode, appID, token, resourceID string) ([][2]string, bool) {
	appID, token, resourceID = strings.TrimSpace(appID), strings.TrimSpace(token), strings.TrimSpace(resourceID)
	legacy := false
	switch strings.TrimSpace(mode) {
	case "", "api_key":
	case "legacy":
		legacy = true
	default:
		return nil, false
	}
	if !doubaoUsableToken(token) || !doubaoUsableToken(resourceID) || legacy && !doubaoUsableToken(appID) || !doubaoASCII(token) || !doubaoASCII(resourceID) || legacy && !doubaoASCII(appID) {
		return nil, false
	}
	headers := [][2]string{
		{"x-api-resource-id", resourceID},
		{"x-api-request-id", uuid.NewV4().String()},
	}
	if legacy {
		headers = append(headers, [2]string{"x-api-app-key", appID}, [2]string{"x-api-access-key", token})
	} else {
		headers = append(headers, [2]string{"x-api-key", token})
	}
	return headers, true
}

func doubaoUsableToken(value string) bool {
	if value == "" || len(value) > 8192 || strings.HasPrefix(value, "<") || strings.Trim(value, "*") == "" {
		return false
	}
	return text.IsBoundedText(value, 8192)
}

func doubaoASCII(value string) bool {
	for index := range len(value) {
		if value[index] >= 128 {
			return false
		}
	}
	return true
}
