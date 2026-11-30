package account

import (
	"context"
	"net/http"
	"strings"
	"time"

	"msime/core/base/serde"
	"msime/core/base/sjson"
	"msime/core/base/text"
)

const (
	maxChatRequestBytes = 64 * 1024
	maxChatReplyBytes   = 16 * 1024
)

type ChatMessage struct {
	_       serde.Serde `serde:"AccountChatMessage"`
	Role    string      `json:"role" serde:"role"`
	Content string      `json:"content" serde:"content"`
}

type ChatModel struct {
	_  serde.Serde `serde:"AccountChatModel"`
	ID string      `json:"id" serde:"id"`
}

type ChatModels struct {
	_            serde.Serde `serde:"AccountChatModels"`
	Data         []ChatModel `json:"data" serde:"data"`
	DefaultModel string      `json:"default_model" serde:"default_model"`
}

func validateChatModels(value ChatModels) error {
	if value.DefaultModel == "" || !text.IsBoundedText(value.DefaultModel, 200) || len(value.Data) == 0 || len(value.Data) > 33 {
		return Unavailable
	}
	seen := make(map[string]struct{}, len(value.Data))
	for _, model := range value.Data {
		if model.ID == "" || !text.IsBoundedText(model.ID, 200) {
			return Unavailable
		}
		if _, duplicate := seen[model.ID]; duplicate {
			return Unavailable
		}
		seen[model.ID] = struct{}{}
	}
	if _, present := seen[value.DefaultModel]; !present {
		return Unavailable
	}
	return nil
}

func validateChatRequest(messages []ChatMessage, model string) error {
	if model == "" || !text.IsBoundedText(model, 200) || len(messages) == 0 || len(messages) > 16 {
		return Invalid
	}
	for _, message := range messages {
		if message.Role != "user" && message.Role != "assistant" && message.Role != "system" || strings.TrimSpace(message.Content) == "" || len(message.Content) > maxChatReplyBytes || text.HasDisallowedControl(message.Content) {
			return Invalid
		}
	}
	return nil
}

func chatBodyBytes(messages []ChatMessage, model string, stream bool) ([]byte, error) {
	return sjson.Marshal(struct {
		Messages  []ChatMessage `json:"messages"`
		Model     string        `json:"model"`
		MaxTokens uint16        `json:"max_tokens"`
		Stream    bool          `json:"stream"`
	}{messages, model, 2048, stream})
}

func prepareChatBody(messages []ChatMessage, model string) ([]byte, error) {
	if err := validateChatRequest(messages, model); err != nil {
		return nil, Failure{Err: Invalid}
	}
	body, err := chatBodyBytes(messages, model, false)
	if err != nil {
		return nil, Failure{Err: Invalid}
	}
	if len(body) > maxChatRequestBytes {
		return nil, TooLarge()
	}
	return body, nil
}

func PrepareChat(messages []ChatMessage, model string) error {
	_, err := prepareChatBody(messages, model)
	return err
}

func chatReply(data []byte) (string, error) {
	type choice struct {
		_       serde.Serde `serde:"Choice"`
		Message ChatMessage `serde:"message"`
	}
	var response struct {
		_       serde.Serde `serde:"Response"`
		Choices []choice    `serde:"choices"`
	}
	if serde.Parse(data, &response) != nil || len(response.Choices) == 0 {
		return "", Failure{Err: Unavailable}
	}
	reply := response.Choices[0].Message
	if reply.Role != "assistant" || strings.TrimSpace(reply.Content) == "" || len(reply.Content) > maxChatReplyBytes || text.HasDisallowedControl(reply.Content) {
		return "", Failure{Err: Unavailable}
	}
	return reply.Content, nil
}

// 旧接口只交回账号错误分类，详细接口保留服务端码、状态和网络失败信息。
func ordinaryAccountError(err error) error {
	if failure, ok := err.(Failure); ok {
		return failure.Err
	}
	return err
}

func (c *BackendClient) ChatModelsDetailed(ctx context.Context, token string) (ChatModels, error) {
	if !text.IsLowerHex(token, 64) {
		return ChatModels{}, Failure{Err: Invalid}
	}
	value, err := requestJSON[ChatModels](ctx, c, http.MethodGet, "/v1/models", &token, nil, jsonPolicy(), true)
	if err == nil {
		err = accountFailure(validateChatModels(value), true)
	}
	return value, err
}

func (c *BackendClient) ChatModels(ctx context.Context, token string) (ChatModels, error) {
	value, err := c.ChatModelsDetailed(ctx, token)
	return value, ordinaryAccountError(err)
}

func (c *BackendClient) ChatDetailed(ctx context.Context, messages []ChatMessage, model, token string) (string, error) {
	if !text.IsLowerHex(token, 64) {
		return "", Failure{Err: Invalid}
	}
	body, err := prepareChatBody(messages, model)
	if err != nil {
		return "", err
	}
	policy := requestPolicy{requestLimit: maxChatRequestBytes, responseLimit: maxChatReplyBytes, timeout: 125 * time.Second, accept: "application/json"}
	data, err := c.requestDetailed(ctx, http.MethodPost, "/v1/chat/completions", &token, body, policy)
	if err != nil {
		return "", err
	}
	return chatReply(data)
}

func (c *BackendClient) Chat(ctx context.Context, messages []ChatMessage, model, token string) (string, error) {
	value, err := c.ChatDetailed(ctx, messages, model, token)
	return value, ordinaryAccountError(err)
}
