package svc

import (
	"os"

	"msime/core/base/pathtrust"
	"msime/core/base/storage"
	"msime/core/base/text"
	"msime/core/plugins"
)

type pluginsScriptID struct {
	_         Serde  `serde:"PluginAction,deny_unknown_fields"`
	Operation string `serde:"operation"`
	ID        string `serde:"id"`
}

type pluginsScriptSettings struct {
	_         Serde          `serde:"PluginAction,deny_unknown_fields"`
	Operation string         `serde:"operation"`
	ID        string         `serde:"id"`
	Values    map[string]any `serde:"values"`
}

func pluginsScriptSettingsCall(request *pluginsRequest, operation string) []byte {
	if !plugins.Script.Supported() {
		return Err("invalid", nil)
	}
	var id string
	var values map[string]any
	if operation == "set_script_settings" {
		var action pluginsScriptSettings
		if Parse(request.Action, &action) != nil {
			return Err("invalid", nil)
		}
		id, values = action.ID, action.Values
	} else {
		var action pluginsScriptID
		if Parse(request.Action, &action) != nil {
			return Err("invalid", nil)
		}
		id = action.ID
	}
	if !text.SafeID(id) {
		return Err("plugin_script_grant_invalid", map[string]string{"detail": "插件 id 无效"})
	}
	root := pathtrust.Join(request.StateRoot, "plugins")
	official := pluginsBuiltinPacks(request)
	var view plugins.ScriptPluginStateView
	var err error
	switch operation {
	case "script_plugin_state":
		view, err = plugins.ScriptPluginState(root, official, id)
	case "set_script_settings":
		if created, createErr := storage.CreateDirectoryAndCheck(root); createErr != nil || !created {
			return Err("plugin_storage", nil)
		}
		err = pluginsWithExistingRootWrite(root, func(directory *storage.Directory) error {
			var updateErr error
			view, updateErr = plugins.UpdateScriptSettings(directory, official, id, values)
			return updateErr
		})
	case "clear_script_data":
		if storage.RejectSymlink(root) != nil {
			return Err("plugin_storage", nil)
		}
		if info, statErr := os.Lstat(root); statErr == nil && info.IsDir() {
			err = pluginsWithExistingRootWrite(root, func(directory *storage.Directory) error {
				_, clearErr := plugins.ClearScriptData(directory, id, true)
				return clearErr
			})
		}
		if err == nil {
			view, err = plugins.ScriptPluginState(root, official, id)
		}
	}
	if err != nil {
		return pluginsError(err)
	}
	return OK(view)
}
