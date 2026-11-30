package ai

import (
	"errors"
	"strings"

	"msime/core/base/sjson"
	"msime/core/base/text"
	"msime/core/providers/credentials"
)

const (
	ModelsRequestLimit  = 256 * 1024
	ModelsResponseLimit = 1 << 20
	ModelsMaxCount      = 128
	ModelsIDLimit       = 256
	ModelsTokenLimit    = 16 * 1024
)

var (
	ErrModelsInvalid      = errors.New("ai_models_invalid")
	ErrModelsUnavailable  = errors.New("ai_models_unavailable")
	ErrModelsInvalidInput = errors.New("ai_invalid")
)

// ModelsURL 返回 AI 设置页获取模型时使用的地址。它保留 endpoint 的路径前缀，去掉查询参数和已知的对话路径后缀。
func ModelsURL(endpoint string) (string, error) {
	if problem, _ := credentials.AIEndpointCheck(endpoint); problem.Problem != nil {
		return "", ErrModelsInvalidInput
	}
	base := strings.SplitN(endpoint, "?", 2)[0]
	path := strings.TrimRight(base, "/")
	for _, suffix := range []string{"/chat/completions", "/audio/transcriptions"} {
		if strings.HasSuffix(path, suffix) {
			path = strings.TrimSuffix(path, suffix)
			break
		}
	}
	return strings.TrimRight(path, "/") + "/models", nil
}

// ValidateModelsToken 校验模型列表请求的 Token，不回显其内容。
func ValidateModelsToken(token string) error {
	if !text.IsBoundedTextWithOptions(token, ModelsTokenLimit, false) {
		return ErrModelsInvalidInput
	}
	return nil
}

// ParseModels 解析 OpenAI 兼容的 {data:[{id}]} 响应，并按服务端顺序筛选模型 ID。
func ParseModels(body []byte) ([]string, error) {
	var document struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if len(body) > ModelsResponseLimit || sjson.Unmarshal(body, &document) != nil {
		return nil, ErrModelsInvalid
	}
	models := make([]string, 0, min(len(document.Data), ModelsMaxCount))
	for _, model := range document.Data {
		if model.ID == "" || !text.IsBoundedText(model.ID, ModelsIDLimit) {
			continue
		}
		models = append(models, model.ID)
		if len(models) == ModelsMaxCount {
			break
		}
	}
	if len(models) == 0 {
		return nil, ErrModelsInvalid
	}
	return models, nil
}
