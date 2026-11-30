package svc

import (
	"context"
	"uuid"

	"msime/core/account"
	"msime/core/base/serde"
	"msime/core/community/resource"
)

type communityResourceListAction struct {
	_         serde.Serde   `serde:"ResourceList,deny_unknown_fields"`
	Operation string        `serde:"operation"`
	Kind      resource.Kind `serde:"kind"`
	Scope     string        `serde:"scope"`
	Search    string        `serde:"search"`
	Offset    uint64        `serde:"offset"`
}

type communityResourcePublishAction struct {
	_           serde.Serde      `serde:"ResourcePublish,deny_unknown_fields"`
	Operation   string           `serde:"operation"`
	ID          string           `serde:"id"`
	Kind        resource.Kind    `serde:"kind"`
	Name        string           `serde:"name"`
	Description string           `serde:"description"`
	Content     resource.Content `serde:"content"`
	Revision    uint32           `serde:"revision"`
}

type communityResourceApplyAction struct {
	_                serde.Serde `serde:"ResourceApply,deny_unknown_fields"`
	Operation        string      `serde:"operation"`
	ID               string      `serde:"id"`
	ResourceRevision uint32      `serde:"resource_revision"`
}

type communityResourceSaveAction struct {
	_         serde.Serde `serde:"ResourceSave,deny_unknown_fields"`
	Operation string      `serde:"operation"`
	ID        string      `serde:"id"`
	Saved     bool        `serde:"saved"`
}

func isCommunityResourceOperation(operation string) bool {
	switch operation {
	case "resource_list", "resource_detail", "resource_publish", "resource_apply", "resource_save", "resource_rate", "resource_unpublish":
		return true
	default:
		return false
	}
}

func callCommunityResource(ctx context.Context, session *account.Session, raw []byte, operation string) (any, error) {
	switch operation {
	case "resource_list":
		var action communityResourceListAction
		if serde.Parse(raw, &action) != nil {
			return nil, account.Invalid
		}
		return session.CommunityResources(ctx, action.Kind, action.Scope, action.Search, action.Offset)
	case "resource_detail", "resource_unpublish":
		var action communityIDAction
		if serde.Parse(raw, &action) != nil {
			return nil, account.Invalid
		}
		id, err := uuid.Parse(action.ID)
		if err != nil {
			return nil, account.Invalid
		}
		if operation == "resource_detail" {
			return session.CommunityResourceDetail(ctx, id)
		}
		return nil, session.UnpublishCommunityResource(ctx, id)
	case "resource_publish":
		var action communityResourcePublishAction
		if serde.Parse(raw, &action) != nil {
			return nil, account.Invalid
		}
		id, err := uuid.Parse(action.ID)
		if err != nil {
			return nil, account.Invalid
		}
		return session.PublishCommunityResource(ctx, id, account.CommunityResourcePublishRequest{
			Kind: action.Kind, Name: action.Name, Description: action.Description, Content: action.Content, Revision: action.Revision,
		})
	case "resource_apply":
		var action communityResourceApplyAction
		if serde.Parse(raw, &action) != nil {
			return nil, account.Invalid
		}
		id, err := uuid.Parse(action.ID)
		if err != nil {
			return nil, account.Invalid
		}
		return session.ApplyCommunityResource(ctx, id, action.ResourceRevision)
	case "resource_save":
		var action communityResourceSaveAction
		if serde.Parse(raw, &action) != nil {
			return nil, account.Invalid
		}
		id, err := uuid.Parse(action.ID)
		if err != nil {
			return nil, account.Invalid
		}
		return nil, session.SaveCommunityResource(ctx, id, action.Saved)
	case "resource_rate":
		var action communityRateAction
		if serde.Parse(raw, &action) != nil {
			return nil, account.Invalid
		}
		id, err := uuid.Parse(action.ID)
		if err != nil {
			return nil, account.Invalid
		}
		return nil, session.RateCommunityResource(ctx, id, action.Stars)
	default:
		return nil, account.Invalid
	}
}
