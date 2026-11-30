package svc

import (
	"context"
	"encoding/base64"
	"errors"
	"uuid"

	"msime/core/account"
	"msime/core/base/serde"
	"msime/core/plugins"
)

type communityPluginListAction struct {
	_         serde.Serde   `serde:"PluginList,deny_unknown_fields"`
	Operation string        `serde:"operation"`
	Offset    uint64        `serde:"offset"`
	Search    string        `serde:"search"`
	Kind      *plugins.Kind `serde:"kind"`
	Mine      *bool         `serde:"mine"`
}

func isCommunityPluginOperation(operation string) bool {
	switch operation {
	case "plugin_list", "plugin_detail", "plugin_rate", "plugin_delete", "plugin_publish", "plugin_install":
		return true
	default:
		return false
	}
}

func callCommunityPlugin(ctx context.Context, session *account.Session, raw []byte, operation string, packed *plugins.PackedPlugin) (any, error) {
	switch operation {
	case "plugin_publish":
		var action communityPluginPublishAction
		if serde.Parse(raw, &action) != nil || packed == nil {
			return nil, account.Invalid
		}
		item, err := session.PublishCommunityPlugin(ctx, account.CommunityPluginPublishRequest{ID: action.ID, Name: action.Name, Description: action.Description, Kind: packed.Kind, PluginID: packed.PluginID, Version: packed.Preview.Version, Archive: base64.StdEncoding.EncodeToString(packed.Archive)})
		if packed.Kind == plugins.Script && errors.Is(err, account.Invalid) {
			return nil, &plugins.Error{Code: "plugin_community_script_unsupported"}
		}
		return item, err
	case "plugin_list":
		var action communityPluginListAction
		if serde.Parse(raw, &action) != nil {
			return nil, account.Invalid
		}
		return session.CommunityPlugins(ctx, action.Offset, action.Search, action.Kind, action.Mine != nil && *action.Mine)
	case "plugin_detail", "plugin_delete":
		var action communityIDAction
		if serde.Parse(raw, &action) != nil {
			return nil, account.Invalid
		}
		id, err := uuid.Parse(action.ID)
		if err != nil {
			return nil, account.Invalid
		}
		if operation == "plugin_detail" {
			return session.CommunityPluginDetail(ctx, id)
		}
		return map[string]bool{"deleted": true}, session.DeleteCommunityPlugin(ctx, id)
	case "plugin_rate":
		var action communityRateAction
		if serde.Parse(raw, &action) != nil {
			return nil, account.Invalid
		}
		id, err := uuid.Parse(action.ID)
		if err != nil {
			return nil, account.Invalid
		}
		return map[string]uint8{"stars": action.Stars}, session.RateCommunityPlugin(ctx, id, action.Stars)
	default:
		return nil, account.Invalid
	}
}
