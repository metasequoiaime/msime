package svc

import (
	"msime/core/base/pathtrust"
	"msime/core/base/storage"
	"msime/core/base/text"
	"msime/core/plugins"
)

// ScriptModuleValidator 是插件管理的窄 Engine 接口，不提供执行或文件访问能力。
type ScriptModuleValidator = plugins.ScriptModuleValidator

type pluginsScriptGrantSet struct {
	_         Serde    `serde:"PluginAction,deny_unknown_fields"`
	Operation string   `serde:"operation"`
	ID        string   `serde:"id"`
	Hash      string   `serde:"hash"`
	Enabled   bool     `serde:"enabled"`
	Granted   []string `serde:"granted"`
}

func pluginsSetScriptGrantCall(r *Request, request *pluginsRequest, d *Deps) []byte {
	if !plugins.Script.Supported() {
		return Err("invalid", nil)
	}
	var action pluginsScriptGrantSet
	if Parse(request.Action, &action) != nil {
		return Err("invalid", nil)
	}
	if d.ScriptModuleValidator == nil {
		return Err("engine_unavailable", nil)
	}
	granted, err := plugins.ScriptGrantCapabilities(action.Granted)
	if err != nil {
		return pluginsError(err)
	}
	if !text.SafeID(action.ID) {
		return Err("plugin_script_grant_invalid", map[string]string{"detail": "插件 id 无效"})
	}
	root := pathtrust.Join(request.StateRoot, "plugins")
	if created, err := storage.CreateDirectoryAndCheck(root); err != nil || !created {
		return Err("plugin_storage", nil)
	}
	var document plugins.ScriptGrantsDocument
	err = pluginsWithExistingRootWrite(root, func(directory *storage.Directory) error {
		var setErr error
		document, setErr = plugins.SetScriptGrant(directory, pluginsBuiltinPacks(request), action.ID, action.Hash, action.Enabled, granted, d.ScriptModuleValidator)
		return setErr
	})
	if err != nil {
		return pluginsError(err)
	}
	return pluginsScriptGrantsView(request, document)
}
