package account

import (
	"context"
	"net/http"
	"time"

	"msime/core/base/text"
)

const typingStatisticsUploadRequestLimit = 1024 * 1024

// PutTypingStatistics 上传已经由统计模块裁剪和序列化的打字统计请求体。
func (c *BackendClient) PutTypingStatistics(ctx context.Context, body []byte, accessToken string) error {
	if len(body) == 0 || len(body) > typingStatisticsUploadRequestLimit || !text.IsLowerHex(accessToken, 64) {
		return Invalid
	}
	_, err := c.requestDetailed(ctx, http.MethodPut, "/v1/users/me/typing-statistics", &accessToken, body, requestPolicy{
		requestLimit:  typingStatisticsUploadRequestLimit,
		responseLimit: maxJSONBytes,
		timeout:       30 * time.Second,
		accept:        "application/json",
	})
	return err
}

// DeleteTypingStatistics 删除账号在云端保存的打字统计。
func (c *BackendClient) DeleteTypingStatistics(ctx context.Context, accessToken string) error {
	if !text.IsLowerHex(accessToken, 64) {
		return Invalid
	}
	_, err := c.requestDetailed(ctx, http.MethodDelete, "/v1/users/me/typing-statistics", &accessToken, nil, jsonPolicy())
	return err
}

func (s *Session) PutTypingStatistics(ctx context.Context, body []byte) error {
	_, _, _, err := authenticatedWithUserAt(ctx, s, nil, false, func(api *BackendClient, token string) (struct{}, error) {
		return struct{}{}, api.PutTypingStatistics(ctx, body, token)
	})
	return err
}

func (s *Session) DeleteTypingStatistics(ctx context.Context) error {
	_, _, _, err := authenticatedWithUserAt(ctx, s, nil, false, func(api *BackendClient, token string) (struct{}, error) {
		return struct{}{}, api.DeleteTypingStatistics(ctx, token)
	})
	return err
}
