package svc

import (
	"os"

	"msime/core/base/pathtrust"
	"msime/core/base/storage"
	"msime/core/plugins"
	"msime/core/prefs"
)

type pluginsScriptReorder struct {
	_         Serde    `serde:"PluginAction,deny_unknown_fields"`
	Operation string   `serde:"operation"`
	IDs       []string `serde:"ids"`
}

type pluginsScriptGrants struct {
	_         Serde  `serde:"PluginAction"`
	Operation string `serde:"operation"`
}

func pluginsScriptGrantsCall(request *pluginsRequest, operation string) []byte {
	if !plugins.Script.Supported() {
		return Err("invalid", nil)
	}
	root := pathtrust.Join(request.StateRoot, "plugins")
	var document plugins.ScriptGrantsDocument
	if operation == "script_grants" {
		var action pluginsScriptGrants
		if Parse(request.Action, &action) != nil {
			return Err("invalid", nil)
		}
		document = plugins.ReadScriptGrants(root)
	} else {
		var action pluginsScriptReorder
		if Parse(request.Action, &action) != nil {
			return Err("invalid", nil)
		}
		if storage.RejectSymlink(root) != nil {
			return Err("plugin_storage", nil)
		}
		if info, err := os.Lstat(root); err != nil || !info.IsDir() {
			return Err("plugin_script_missing", map[string]string{"detail": "插件文件夹不存在"})
		}
		err := pluginsWithExistingRootWrite(root, func(directory *storage.Directory) error {
			var reorderErr error
			document, reorderErr = plugins.ReorderScriptGrants(directory, action.IDs)
			return reorderErr
		})
		if err != nil {
			return pluginsError(err)
		}
	}
	return pluginsScriptGrantsView(request, document)
}

func pluginsScriptGrantsView(request *pluginsRequest, document plugins.ScriptGrantsDocument) []byte {
	root := pathtrust.Join(request.StateRoot, "plugins")
	userData := ""
	if request.UserData != nil {
		userData = *request.UserData
	}
	var triggers []string
	if snapshot, err := prefs.NewPreferencesStore(request.StateRoot).Load(); err == nil {
		triggers = plugins.EnabledCommandTriggers(root, snapshot.Preferences.Plugins.CommandTables)
	}
	return OK(plugins.ViewScriptGrants(root, pluginsBuiltinPacks(request), userData, document, triggers))
}
