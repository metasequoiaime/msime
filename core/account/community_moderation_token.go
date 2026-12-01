package account

import (
	"context"
	"net/http"
	"uuid"

	"msime/core/base/serde"
)

// BlockCommunityAuthorWithToken 是注入会话的 Go dispatcher 使用的无状态屏蔽请求。
func (c *BackendClient) BlockCommunityAuthorWithToken(ctx context.Context, token, kind, itemID string) (CommunityBlock, error) {
	id, err := uuid.Parse(itemID)
	if err != nil || id == uuid.Nil() || !validCommunityItemKind(kind) {
		return CommunityBlock{}, Invalid
	}
	type response struct {
		_     serde.Serde    `serde:"BlockResponse,deny_unknown_fields"`
		Block CommunityBlock `serde:"block"`
	}
	result, err := requestJSON[response](ctx, c, http.MethodPost, communityBlocksPath, &token, map[string]string{"kind": kind, "item_id": id.String()}, jsonPolicy(), false)
	if err == nil {
		err = result.Block.validate()
	}
	return result.Block, err
}

// CommunityBlocksWithToken 读取注入会话对应的作者屏蔽列表。
func (c *BackendClient) CommunityBlocksWithToken(ctx context.Context, token string) ([]CommunityBlock, error) {
	type response struct {
		_     serde.Serde      `serde:"BlocksResponse,deny_unknown_fields"`
		Items []CommunityBlock `serde:"items"`
	}
	result, err := requestJSON[response](ctx, c, http.MethodGet, communityBlocksPath, &token, nil, jsonPolicy(), false)
	if err != nil {
		return nil, err
	}
	if len(result.Items) > 500 {
		return nil, Unavailable
	}
	for i := range result.Items {
		if err := result.Items[i].validate(); err != nil {
			return nil, err
		}
	}
	return result.Items, nil
}

// UnblockCommunityAuthorWithToken 解除注入会话对应的作者屏蔽。
func (c *BackendClient) UnblockCommunityAuthorWithToken(ctx context.Context, token, blockID string) error {
	id, err := uuid.Parse(blockID)
	if err != nil || id == uuid.Nil() {
		return Invalid
	}
	type response struct {
		_       serde.Serde `serde:"UnblockResponse,deny_unknown_fields"`
		Blocked bool        `serde:"blocked"`
	}
	result, err := requestJSON[response](ctx, c, http.MethodDelete, communityBlocksPath+"/"+id.String(), &token, nil, jsonPolicy(), false)
	if err == nil && result.Blocked {
		return Unavailable
	}
	return err
}
