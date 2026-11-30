package svc

import (
	"msime/core/account"
	"msime/core/base/pathtrust"
	"msime/core/base/serde"
	"msime/core/plugins"
	"uuid"
)

type communityPluginPackAction struct {
	_         serde.Serde  `serde:"PluginPackPreview,deny_unknown_fields"`
	Operation string       `serde:"operation"`
	Kind      plugins.Kind `serde:"kind"`
	PluginID  string       `serde:"plugin_id"`
}

type communityPluginPublishAction struct {
	_           serde.Serde  `serde:"PluginPublish,deny_unknown_fields"`
	Operation   string       `serde:"operation"`
	Kind        plugins.Kind `serde:"kind"`
	PluginID    string       `serde:"plugin_id"`
	ID          string       `serde:"id"`
	Name        string       `serde:"name"`
	Description string       `serde:"description"`
}

// 打包和所有回退决定均在账号迁移、联网和发布之前完成。
func communityPreparePlugin(request communityRequest, operation string, reader plugins.Reader) (*plugins.PackedPlugin, error) {
	if request.StateRoot == nil {
		return nil, account.Invalid
	}
	var kind plugins.Kind
	var pluginID string
	switch operation {
	case "plugin_pack_preview":
		var action communityPluginPackAction
		if serde.Parse(request.Action, &action) != nil {
			return nil, account.Invalid
		}
		kind, pluginID = action.Kind, action.PluginID
	case "plugin_publish":
		var action communityPluginPublishAction
		if serde.Parse(request.Action, &action) != nil {
			return nil, account.Invalid
		}
		if _, err := uuid.Parse(action.ID); err != nil {
			return nil, account.Invalid
		}
		kind, pluginID = action.Kind, action.PluginID
	default:
		return nil, account.Invalid
	}
	pack, err := reader.PackCommunity(pathtrust.Join(*request.StateRoot, "plugins"), kind, pluginID)
	return &pack, err
}
