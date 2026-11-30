package svc

import (
	"crypto/rand"
	"encoding/hex"
	"path/filepath"

	"msime/core/base/storage"
	"msime/core/plugins"
)

type pluginsAuthoringSave struct {
	_         Serde                `serde:"PluginAction,deny_unknown_fields"`
	Operation string               `serde:"operation"`
	Pack      plugins.AuthoredPack `serde:"pack"`
	Replace   bool                 `serde:"replace"`
}

func pluginsAuthoringSaveGo(stateRoot string, pack *plugins.AuthoredPack, replace bool) []byte {
	if err := plugins.CheckAuthored(pack); err != nil {
		return pluginsError(err)
	}
	var installed *plugins.Package
	err := pluginsWithRootWrite(filepath.Join(stateRoot, "plugins"), func(root *storage.Directory) error {
		return pluginsInstallWithBuilder(root, replace, func() (*plugins.Package, error) {
			id := ""
			if pack.ID != nil {
				id = *pack.ID
			} else {
				generated, err := pluginsGenerateAuthoredID(root, string(pack.Kind), rand.Read)
				if err != nil {
					return nil, err
				}
				id = generated
			}
			files, err := plugins.RenderAuthored(pack, id)
			if err != nil {
				return nil, err
			}
			if replace {
				for name, data := range plugins.ReadAuthoredNotices(root, plugins.Kind(pack.Kind), id) {
					if _, exists := files[name]; exists {
						return nil, &plugins.Error{Code: "plugin_invalid", Detail: name + " 出现了两次"}
					}
					files[name] = data
				}
			}
			installed, err = plugins.CheckAuthoredFiles(files)
			if err != nil {
				return nil, err
			}
			return installed, nil
		})
	})
	if err != nil {
		return pluginsError(err)
	}
	return OK(installed.Summary)
}

// pluginsGenerateAuthoredID 在根目录写锁内选择名称，任何已有目录项都占用这个 id。
func pluginsGenerateAuthoredID(root *storage.Directory, kind string, random func([]byte) (int, error)) (string, error) {
	directory, _ := root.OpenDirectory(kind)
	if directory != nil {
		defer directory.Close()
	}
	for attempt := 0; attempt < 32; attempt++ {
		var bytes [4]byte
		if count, err := random(bytes[:]); err != nil || count != len(bytes) {
			return "", &plugins.Error{Code: "plugin_storage"}
		}
		id := "my-" + hex.EncodeToString(bytes[:])
		if directory == nil {
			return id, nil
		}
		if _, err := directory.StatEntry(id); err != nil {
			return id, nil
		}
	}
	return "", &plugins.Error{Code: "plugin_storage"}
}
