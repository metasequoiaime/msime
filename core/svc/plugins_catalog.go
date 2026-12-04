package svc

import (
	"errors"
	"os"

	"msime/core/base/pathtrust"
	"msime/core/plugins"
)

type pluginsCatalog struct {
	_         Serde  `serde:"PluginAction"`
	Operation string `serde:"operation"`
}

func pluginsCatalogGo(request *pluginsRequest, validator ScriptModuleValidator) ([]byte, bool) {
	if request.ScriptPage && validator == nil {
		return Err("engine_unavailable", nil), true
	}
	sounds := ""
	if request.SoundPacks != nil {
		sounds = *request.SoundPacks
	}
	catalog, err := (plugins.Reader{ScriptValidator: validator}).Scan(pathtrust.Join(request.StateRoot, "plugins"), sounds, pluginsBuiltinPacks(request), request.ScriptPage)
	if errors.Is(err, plugins.ErrNeedsNative) {
		return Err("engine_unavailable", nil), true
	}
	if err != nil {
		return pluginsError(err), true
	}
	return OK(catalog), true
}

func pluginsBuiltinPacks(request *pluginsRequest) string {
	official := ""
	if request.PluginPacks != nil {
		official = *request.PluginPacks
	} else if request.SoundPacks != nil && *request.SoundPacks != "" {
		if parent, ok := pathtrust.Parent(*request.SoundPacks); ok {
			candidate := pathtrust.Join(parent, "plugin-packs")
			if info, err := os.Stat(candidate); err == nil && info.IsDir() {
				official = candidate
			}
		}
	}
	return official
}
