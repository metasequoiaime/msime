package account

import (
	"context"
	"net/http"
	"strconv"
	"uuid"

	"msime/core/base/text"
	"msime/core/community/resource"
)

func (c *BackendClient) CommunityResourcesWithToken(ctx context.Context, token string, kind resource.Kind, scope, search string, offset uint64) (CommunityResourcePage, error) {
	switch kind {
	case resource.KindDictionary, resource.KindReply, resource.KindPhrase:
	default:
		return CommunityResourcePage{}, Invalid
	}
	switch scope {
	case "", "saved", "mine":
	default:
		return CommunityResourcePage{}, Invalid
	}
	if offset > 1_000_000 || !text.IsBoundedChars(search, 128) {
		return CommunityResourcePage{}, Invalid
	}
	path := communityResourcePath + "?kind=" + string(kind) + "&scope=" + scope + "&q=" + accountPercentEncode(search) + "&offset=" + strconv.FormatUint(offset, 10)
	if scope == "mine" {
		path += "&fields=moderation"
	}
	policy := jsonPolicy()
	policy.responseLimit = 48 << 20
	page, err := requestJSON[CommunityResourcePage](ctx, c, http.MethodGet, path, &token, nil, policy, false)
	if err != nil {
		return CommunityResourcePage{}, err
	}
	if len(page.Items) > 20 || page.HasMore && len(page.Items) == 0 {
		return CommunityResourcePage{}, Unavailable
	}
	seen := make(map[string]struct{}, len(page.Items))
	for i := range page.Items {
		if page.Items[i].Kind != kind || !page.Items[i].Validate() {
			return CommunityResourcePage{}, Unavailable
		}
		if _, ok := seen[page.Items[i].ID]; ok {
			return CommunityResourcePage{}, Unavailable
		}
		seen[page.Items[i].ID] = struct{}{}
	}
	return page, nil
}

func (c *BackendClient) CommunityResourceDetailWithToken(ctx context.Context, token string, id uuid.UUID) (resource.Resource, error) {
	if id == uuid.Nil() {
		return resource.Resource{}, Invalid
	}
	policy := jsonPolicy()
	policy.responseLimit = 3 << 20
	item, err := requestJSON[resource.Resource](ctx, c, http.MethodGet, communityResourcePath+"/"+id.String()+"?fields=moderation", &token, nil, policy, false)
	if err != nil {
		return resource.Resource{}, err
	}
	if !item.Validate() || item.ID != id.String() {
		return resource.Resource{}, Unavailable
	}
	return item, nil
}
