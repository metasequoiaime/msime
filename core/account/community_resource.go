package account

import (
	"context"
	"net/http"
	"strconv"
	"uuid"

	"msime/core/base/serde"
	"msime/core/base/text"
	"msime/core/community/resource"
)

const communityResourcePath = "/v1/community/resources"

type CommunityResourcePage struct {
	_       serde.Serde         `serde:"CommunityResourcePage,deny_unknown_fields"`
	Items   []resource.Resource `serde:"items" json:"items"`
	HasMore bool                `serde:"has_more" json:"has_more"`
}

func (s *Session) CommunityResources(ctx context.Context, kind resource.Kind, scope, search string, offset uint64) (CommunityResourcePage, error) {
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
	return withOptionalAccount(ctx, s, scope != "", func(api *BackendClient, token *string) (CommunityResourcePage, error) {
		if offset > 1_000_000 || !text.IsBoundedChars(search, 128) {
			return CommunityResourcePage{}, Invalid
		}
		path := communityResourcePath + "?kind=" + string(kind) + "&scope=" + scope + "&q=" + accountPercentEncode(search) + "&offset=" + strconv.FormatUint(offset, 10)
		if scope == "mine" {
			path += "&fields=moderation"
		}
		policy := jsonPolicy()
		policy.responseLimit = 48 << 20
		page, err := requestJSON[CommunityResourcePage](ctx, api, http.MethodGet, path, token, nil, policy, false)
		if err != nil {
			return CommunityResourcePage{}, err
		}
		if len(page.Items) > 20 || page.HasMore && len(page.Items) == 0 {
			return CommunityResourcePage{}, Unavailable
		}
		seen := make(map[string]struct{}, len(page.Items))
		for i := range page.Items {
			item := &page.Items[i]
			if item.Kind != kind || !item.Validate() {
				return CommunityResourcePage{}, Unavailable
			}
			if _, duplicate := seen[item.ID]; duplicate {
				return CommunityResourcePage{}, Unavailable
			}
			seen[item.ID] = struct{}{}
		}
		return page, nil
	})
}

func (s *Session) CommunityResourceDetail(ctx context.Context, id uuid.UUID) (resource.Resource, error) {
	if id == uuid.Nil() {
		return resource.Resource{}, Invalid
	}
	return withOptionalAccount(ctx, s, false, func(api *BackendClient, token *string) (resource.Resource, error) {
		policy := jsonPolicy()
		policy.responseLimit = 3 << 20
		item, err := requestJSON[resource.Resource](ctx, api, http.MethodGet, communityResourcePath+"/"+id.String()+"?fields=moderation", token, nil, policy, false)
		if err != nil {
			return resource.Resource{}, err
		}
		if !item.Validate() || item.ID != id.String() {
			return resource.Resource{}, Unavailable
		}
		return item, nil
	})
}

type CommunityResourcePublication struct {
	_        serde.Serde `serde:"CommunityResourcePublication,deny_unknown_fields"`
	ID       string      `serde:"id" json:"id"`
	Revision uint32      `serde:"revision" json:"revision"`
}

type CommunityResourcePublishRequest struct {
	ID          string           `json:"id"`
	Kind        resource.Kind    `json:"kind"`
	Name        string           `json:"name"`
	Description string           `json:"description"`
	Content     resource.Content `json:"content"`
	Revision    uint32           `json:"revision"`
}

func (s *Session) PublishCommunityResource(ctx context.Context, id uuid.UUID, request CommunityResourcePublishRequest) (CommunityResourcePublication, error) {
	request.ID = id.String()
	_, result, _, err := authenticatedWithUserAt(ctx, s, nil, false, func(api *BackendClient, token string) (CommunityResourcePublication, error) {
		if id == uuid.Nil() || !resource.ValidPublication(request.Kind, request.Name, request.Description, request.Content, request.Revision) {
			return CommunityResourcePublication{}, Invalid
		}
		reply, err := requestJSON[CommunityResourcePublication](ctx, api, http.MethodPost, communityResourcePath, &token, request, jsonPolicy(), false)
		if err != nil {
			return CommunityResourcePublication{}, err
		}
		actual, err := uuid.Parse(reply.ID)
		if err != nil || actual != id || reply.Revision == 0 {
			return CommunityResourcePublication{}, Unavailable
		}
		reply.ID = actual.String()
		return reply, nil
	})
	return result, err
}

type CommunityResourceApplication struct {
	_                serde.Serde `serde:"CommunityResourceApplication,deny_unknown_fields"`
	Revision         int64       `serde:"revision" json:"revision"`
	Imported         uint32      `serde:"imported" json:"imported"`
	ResourceRevision uint32      `serde:"resource_revision" json:"resource_revision"`
}

func (s *Session) ApplyCommunityResource(ctx context.Context, id uuid.UUID, resourceRevision uint32) (CommunityResourceApplication, error) {
	type catalogRevision struct {
		_        serde.Serde `serde:"Catalog"`
		Revision int64       `serde:"revision"`
	}
	type applyRequest struct {
		ResourceRevision   uint32 `json:"resource_revision"`
		DictionaryRevision int64  `json:"dictionary_revision"`
	}
	_, result, _, err := authenticatedWithUserAt(ctx, s, nil, false, func(api *BackendClient, token string) (CommunityResourceApplication, error) {
		path := "/v1/users/me/dictionaries/quick/catalog?q=&offset=0&limit=100&scheme=pinyin&profile=xiaohe"
		catalog, err := requestJSON[catalogRevision](ctx, api, http.MethodGet, path, &token, nil, jsonPolicy(), false)
		if err != nil {
			return CommunityResourceApplication{}, err
		}
		if catalog.Revision < 0 {
			return CommunityResourceApplication{}, Unavailable
		}
		if id == uuid.Nil() || resourceRevision == 0 {
			return CommunityResourceApplication{}, Invalid
		}
		body := applyRequest{ResourceRevision: resourceRevision, DictionaryRevision: catalog.Revision}
		path = communityResourcePath + "/" + id.String() + "/apply"
		result, err := requestJSON[CommunityResourceApplication](ctx, api, http.MethodPost, path, &token, body, jsonPolicy(), false)
		if err != nil {
			return CommunityResourceApplication{}, err
		}
		if result.ResourceRevision != resourceRevision || result.Imported > 128 ||
			result.Revision < catalog.Revision || result.Revision-catalog.Revision != int64(result.Imported) {
			return CommunityResourceApplication{}, Unavailable
		}
		return result, nil
	})
	return result, err
}

func (s *Session) SaveCommunityResource(ctx context.Context, id uuid.UUID, saved bool) error {
	if id == uuid.Nil() {
		return Invalid
	}
	type saveResult struct {
		_     serde.Serde `serde:"ResultBody,deny_unknown_fields"`
		Saved bool        `serde:"saved" json:"saved"`
	}
	_, _, _, err := authenticatedWithUserAt(ctx, s, nil, false, func(api *BackendClient, token string) (saveResult, error) {
		result, err := requestJSON[saveResult](ctx, api, http.MethodPut, communityResourcePath+"/"+id.String()+"/save", &token, saveResult{Saved: saved}, jsonPolicy(), false)
		if err == nil && result.Saved != saved {
			err = Unavailable
		}
		return result, err
	})
	return err
}

func (s *Session) RateCommunityResource(ctx context.Context, id uuid.UUID, stars uint8) error {
	return s.rateCommunityItem(ctx, communityResourcePath, id, stars)
}

func (s *Session) UnpublishCommunityResource(ctx context.Context, id uuid.UUID) error {
	return s.deleteCommunityItem(ctx, nil, communityResourcePath, id)
}
