package account

import (
	"context"
	"net/http"
	"uuid"

	"msime/core/base/serde"
	"msime/core/community/resource"
)

func (c *BackendClient) PublishCommunityResourceWithToken(ctx context.Context, token string, id uuid.UUID, request CommunityResourcePublishRequest) (CommunityResourcePublication, error) {
	request.ID = id.String()
	if id == uuid.Nil() || !resource.ValidPublication(request.Kind, request.Name, request.Description, request.Content, request.Revision) {
		return CommunityResourcePublication{}, Invalid
	}
	reply, err := requestJSON[CommunityResourcePublication](ctx, c, http.MethodPost, communityResourcePath, &token, request, jsonPolicy(), false)
	if err != nil {
		return CommunityResourcePublication{}, err
	}
	actual, err := uuid.Parse(reply.ID)
	if err != nil || actual != id || reply.Revision == 0 {
		return CommunityResourcePublication{}, Unavailable
	}
	reply.ID = actual.String()
	return reply, nil
}

func (c *BackendClient) ApplyCommunityResourceWithToken(ctx context.Context, token string, id uuid.UUID, resourceRevision uint32) (CommunityResourceApplication, error) {
	type catalogRevision struct {
		_        serde.Serde `serde:"Catalog"`
		Revision int64       `serde:"revision"`
	}
	type applyRequest struct {
		ResourceRevision   uint32 `json:"resource_revision"`
		DictionaryRevision int64  `json:"dictionary_revision"`
	}
	catalog, err := requestJSON[catalogRevision](ctx, c, http.MethodGet, "/v1/users/me/dictionaries/quick/catalog?q=&offset=0&limit=100&scheme=pinyin&profile=xiaohe", &token, nil, jsonPolicy(), false)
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
	result, err := requestJSON[CommunityResourceApplication](ctx, c, http.MethodPost, communityResourcePath+"/"+id.String()+"/apply", &token, body, jsonPolicy(), false)
	if err != nil {
		return CommunityResourceApplication{}, err
	}
	if result.ResourceRevision != resourceRevision || result.Imported > 128 ||
		result.Revision < catalog.Revision || result.Revision-catalog.Revision != int64(result.Imported) {
		return CommunityResourceApplication{}, Unavailable
	}
	return result, nil
}

func (c *BackendClient) SaveCommunityResourceWithToken(ctx context.Context, token string, id uuid.UUID, saved bool) error {
	if id == uuid.Nil() {
		return Invalid
	}
	type saveResult struct {
		_     serde.Serde `serde:"ResultBody,deny_unknown_fields"`
		Saved bool        `serde:"saved" json:"saved"`
	}
	result, err := requestJSON[saveResult](ctx, c, http.MethodPut, communityResourcePath+"/"+id.String()+"/save", &token, saveResult{Saved: saved}, jsonPolicy(), false)
	if err == nil && result.Saved != saved {
		err = Unavailable
	}
	return err
}

func (c *BackendClient) RateCommunityResourceWithToken(ctx context.Context, token string, id uuid.UUID, stars uint8) error {
	return rateCommunityItemWithToken(ctx, c, communityResourcePath, token, id, stars)
}

func (c *BackendClient) UnpublishCommunityResourceWithToken(ctx context.Context, token string, id uuid.UUID) error {
	return deleteCommunityItemWithToken(ctx, c, communityResourcePath, token, id)
}
