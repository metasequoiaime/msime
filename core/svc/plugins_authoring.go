package svc

import (
	"errors"
	"path/filepath"

	"msime/core/plugins"
)

func pluginsAuthoringLoadCall(stateRoot, kind, id string) []byte {
	pack, err := plugins.LoadAuthored(filepath.Join(stateRoot, "plugins"), kind, id)
	if err != nil {
		var failure *plugins.Error
		if errors.As(err, &failure) {
			return Err("plugin_not_editable", map[string]string{"detail": failure.Detail})
		}
		return Err("storage", nil)
	}
	return OK(pack)
}
