package account

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"unicode/utf8"
	"uuid"

	"msime/core/base/serde"
	"msime/core/base/text"
)

const (
	CommunityReportPath = "/v1/community/reports"
	communityBlocksPath = "/v1/community/blocks"
)

var communityReportReasons = [...]string{"侵权/抄袭", "色情低俗", "违法违规", "垃圾广告", "恶意插件", "其他"}

func CommunityReportReasons() []string { return slices.Clone(communityReportReasons[:]) }

type CommunityReport struct {
	Detail string `json:"detail,omitzero"`
	ItemID string `json:"item_id"`
	Kind   string `json:"kind"`
	Reason string `json:"reason"`
}

func validCommunityItemKind(kind string) bool {
	switch kind {
	case "skins", "candidate-skins", "plugins", "dictionaries", "replies", "phrases":
		return true
	default:
		return false
	}
}

// NewCommunityReport 是桌面举报描述和社区网络请求共用的校验入口。
func NewCommunityReport(kind, itemID, reason, detail string) (CommunityReport, error) {
	id, err := uuid.Parse(itemID)
	detail = strings.TrimSpace(detail)
	if err != nil || id == uuid.Nil() || !validCommunityItemKind(kind) ||
		!slices.Contains(communityReportReasons[:], reason) || utf8.RuneCountInString(detail) > 1000 ||
		text.HasDisallowedControlWithAllowed(detail, []rune{'\n', '\t'}) {
		return CommunityReport{}, Invalid
	}
	return CommunityReport{Detail: detail, ItemID: id.String(), Kind: kind, Reason: reason}, nil
}

func (s *Session) ReportCommunityItem(ctx context.Context, anonymous *Session, kind, itemID, reason, detail string) error {
	report, err := NewCommunityReport(kind, itemID, reason, detail)
	if err != nil {
		return err
	}
	type reportResult struct {
		_        serde.Serde `serde:"CommunityReportResponse,deny_unknown_fields"`
		Reported bool        `serde:"reported"`
	}
	_, _, err = WithSharedAccessToken(ctx, s, anonymous, nil, func(api *BackendClient, token string) (reportResult, error) {
		result, err := requestJSON[reportResult](ctx, api, http.MethodPost, CommunityReportPath, &token, report, jsonPolicy(), true)
		if err == nil && !result.Reported {
			err = Failure{Err: Unavailable}
		}
		return result, err
	})
	if failure, ok := err.(Failure); ok {
		return failure.Err
	}
	return err
}

// ReportCommunityItemWithToken 为宿主注入会话的 Go dispatcher 保留同一举报校验和响应契约。
func (c *BackendClient) ReportCommunityItemWithToken(ctx context.Context, report CommunityReport, token string) error {
	return reportCommunityItemRequest(ctx, c, report, token)
}

func reportCommunityItemRequest(ctx context.Context, api *BackendClient, report CommunityReport, token string) error {
	type reportResult struct {
		_        serde.Serde `serde:"CommunityReportResponse,deny_unknown_fields"`
		Reported bool        `serde:"reported"`
	}
	result, err := requestJSON[reportResult](ctx, api, http.MethodPost, CommunityReportPath, &token, report, jsonPolicy(), true)
	if err == nil && !result.Reported {
		err = Failure{Err: Unavailable}
	}
	if failure, ok := err.(Failure); ok {
		return failure.Err
	}
	return err
}

type CommunityBlock struct {
	_         serde.Serde `serde:"CommunityBlock,deny_unknown_fields"`
	CreatedAt string      `serde:"created_at" json:"created_at"`
	ID        string      `serde:"id" json:"id"`
	Name      string      `serde:"name" json:"name"`
}

func (block *CommunityBlock) validate() error {
	id, err := uuid.Parse(block.ID)
	if err != nil || id == uuid.Nil() || block.Name == "" || !text.IsBoundedChars(block.Name, 128) ||
		block.CreatedAt == "" || !text.IsBoundedChars(block.CreatedAt, 64) {
		return Unavailable
	}
	block.ID = id.String()
	return nil
}

func (s *Session) BlockCommunityAuthor(ctx context.Context, kind, itemID string) (CommunityBlock, error) {
	id, err := uuid.Parse(itemID)
	if err != nil || id == uuid.Nil() || !validCommunityItemKind(kind) {
		return CommunityBlock{}, Invalid
	}
	type blockResult struct {
		_     serde.Serde    `serde:"BlockResponse,deny_unknown_fields"`
		Block CommunityBlock `serde:"block"`
	}
	body := map[string]string{"kind": kind, "item_id": id.String()}
	_, block, _, err := authenticatedWithUserAt(ctx, s, nil, false, func(api *BackendClient, token string) (CommunityBlock, error) {
		result, err := requestJSON[blockResult](ctx, api, http.MethodPost, communityBlocksPath, &token, body, jsonPolicy(), false)
		if err == nil {
			err = result.Block.validate()
		}
		return result.Block, err
	})
	return block, err
}

func (s *Session) CommunityBlocks(ctx context.Context) ([]CommunityBlock, error) {
	type blocksResult struct {
		_     serde.Serde      `serde:"BlocksResponse,deny_unknown_fields"`
		Items []CommunityBlock `serde:"items"`
	}
	_, blocks, _, err := authenticatedWithUserAt(ctx, s, nil, false, func(api *BackendClient, token string) ([]CommunityBlock, error) {
		result, err := requestJSON[blocksResult](ctx, api, http.MethodGet, communityBlocksPath, &token, nil, jsonPolicy(), false)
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
	})
	return blocks, err
}

func (s *Session) UnblockCommunityAuthor(ctx context.Context, blockID string) error {
	id, err := uuid.Parse(blockID)
	if err != nil || id == uuid.Nil() {
		return Invalid
	}
	type unblockResult struct {
		_       serde.Serde `serde:"UnblockResponse,deny_unknown_fields"`
		Blocked bool        `serde:"blocked"`
	}
	_, _, _, err = authenticatedWithUserAt(ctx, s, nil, false, func(api *BackendClient, token string) (unblockResult, error) {
		result, err := requestJSON[unblockResult](ctx, api, http.MethodDelete, communityBlocksPath+"/"+id.String(), &token, nil, jsonPolicy(), false)
		if err == nil && result.Blocked {
			err = Unavailable
		}
		return result, err
	})
	return err
}
