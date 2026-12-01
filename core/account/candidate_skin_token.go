package account

import (
	"context"
	"net/http"
	"strconv"
	"uuid"

	"msime/core/base/serde"
	"msime/core/base/text"
)

// CandidateSkinsWithToken 读取候选皮肤列表，不读取本地会话。
func (c *BackendClient) CandidateSkinsWithToken(ctx context.Context, token string, offset uint64, search string, mine bool, category *string) (CandidateSkinPage, error) {
	if offset > 1_000_000 || !text.IsBoundedChars(search, 128) {
		return CandidateSkinPage{}, Invalid
	}
	target := candidateSkinPath + "?offset=" + strconv.FormatUint(offset, 10) + "&q=" + accountPercentEncode(search)
	if mine {
		target += "&scope=mine&fields=sync&fields=moderation"
	} else {
		target += "&fields=sync"
	}
	if category != nil {
		target += "&category=" + CandidateSkinCategory(*category)
	}
	target += "&" + candidateSkinFields
	page, err := requestJSON[CandidateSkinPage](ctx, c, http.MethodGet, target, &token, nil, jsonPolicy(), false)
	if err != nil {
		return CandidateSkinPage{}, err
	}
	if len(page.Skins) > 20 || page.HasMore && len(page.Skins) == 0 {
		return CandidateSkinPage{}, Unavailable
	}
	seen := make(map[string]struct{}, len(page.Skins))
	for i := range page.Skins {
		if err := page.Skins[i].validate(); err != nil {
			return CandidateSkinPage{}, err
		}
		if _, duplicate := seen[page.Skins[i].ID]; duplicate {
			return CandidateSkinPage{}, Unavailable
		}
		seen[page.Skins[i].ID] = struct{}{}
	}
	return page, nil
}

func (c *BackendClient) CandidateSkinDetailWithToken(ctx context.Context, token string, id uuid.UUID) (CandidateSkinItem, error) {
	if id == uuid.Nil() {
		return CandidateSkinItem{}, Invalid
	}
	return requestCandidateSkinItem(ctx, c, http.MethodGet, id, candidateSkinDetailFields, &token, nil, jsonPolicy())
}

func (c *BackendClient) CandidateSkinPreviewWithToken(ctx context.Context, token string, id uuid.UUID) (string, error) {
	if id == uuid.Nil() {
		return "", Invalid
	}
	type preview struct {
		_           serde.Serde `serde:"CandidateSkinPreview,deny_unknown_fields"`
		Path        string      `serde:"path"`
		ContentType string      `serde:"content_type"`
		Data        string      `serde:"data"`
	}
	policy := jsonPolicy()
	policy.responseLimit = 512 << 10
	image, err := requestJSON[preview](ctx, c, http.MethodGet, candidateSkinPath+"/"+id.String()+"/preview", &token, nil, policy, false)
	if err != nil {
		return "", err
	}
	return candidatePreviewDataURL(image.Path, image.ContentType, image.Data)
}
