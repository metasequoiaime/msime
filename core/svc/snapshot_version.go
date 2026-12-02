package svc

import (
	"encoding/json"
	"errors"

	"msime/core/base/pathtrust"
	"msime/core/base/serde"
	"msime/core/base/sjson"
	"msime/core/base/storage"
	"msime/core/dictionary/snapshot"
	"msime/core/prefs"
	"msime/core/wire"
)

const snapshotVersionRequestLimit = 1 << 20

func init() { addArea("snapshot_version", snapshotVersionRegister) }

func snapshotVersionRegister(c *wire.Core, d *Deps) {
	Handle(c, Spec{
		Name:  "snapshot_version",
		Shape: wire.ShapeBuf,
		Args:  []wire.Arg{{Name: "options", Enc: wire.EncJSON}},
	}, func(r *Request) []byte { return snapshotVersion(r, d) })
}

func snapshotVersion(r *Request, d *Deps) []byte {
	if len(r.Params) == 0 || len(r.Params) > snapshotVersionRequestLimit {
		return Err("invalid snapshot buffer", nil)
	}
	var options map[string]any
	if sjson.Unmarshal(r.Params, &options) != nil || options == nil {
		return Err("invalid snapshot buffer", nil)
	}
	var reader SnapshotVersionReader
	if d.SnapshotProcessor != nil {
		reader = d.SnapshotProcessor
	} else {
		reader = d.SnapshotVersionReader
	}
	if reader == nil {
		return Err("snapshot version unavailable", nil)
	}
	version, err := reader.PreviewLocalVersion(r.Params)
	if err != nil {
		return Err("snapshot version unavailable", nil)
	}
	generation, digest, valid := snapshot.SplitLocalVersion(version)
	if !valid {
		return Err("snapshot version unavailable", nil)
	}
	return OK(map[string]string{"version": digest, "generation": generation})
}

// SnapshotVersionPaths 读取宿主选项的四个 Engine 目录。偏好副本可像旧宿主一样被救回，版本计算只使用路径。
func SnapshotVersionPaths(raw []byte) (snapshot.VersionPaths, error) {
	invalid := errors.New("invalid snapshot options")
	if len(raw) == 0 || len(raw) > snapshotVersionRequestLimit {
		return snapshot.VersionPaths{}, invalid
	}
	var options dictionaryHostOptions
	if serde.Parse(raw, &options) != nil || options.Preferences.Validate() != nil {
		var document map[string]json.RawMessage
		if sjson.Unmarshal(raw, &document) != nil || document == nil {
			return snapshot.VersionPaths{}, invalid
		}
		// 版本摘要与偏好内容无关，只要旧宿主能从副本或实时文档恢复，就保留原有的路径校验。
		if _, hasCopy := document["preferences"]; !hasCopy {
			var directory string
			if sjson.Unmarshal(document["preferences_directory"], &directory) != nil || !pathtrust.IsAbs(directory) {
				return snapshot.VersionPaths{}, invalid
			}
			file, err := storage.OpenPrivateFileIn(pathtrust.Join(directory, "preferences.json"))
			if err != nil {
				return snapshot.VersionPaths{}, invalid
			}
			file.Close()
			if _, err := prefs.NewPreferencesStore(directory).LoadForRuntimeWithoutWriting(); err != nil {
				return snapshot.VersionPaths{}, invalid
			}
		}
		defaults, err := sjson.Marshal(prefs.DefaultPreferences())
		if err != nil {
			return snapshot.VersionPaths{}, invalid
		}
		document["preferences"] = defaults
		recovered, err := sjson.Marshal(document)
		if err != nil {
			return snapshot.VersionPaths{}, invalid
		}
		options = dictionaryHostOptions{}
		if serde.Parse(recovered, &options) != nil {
			return snapshot.VersionPaths{}, invalid
		}
	}
	if options.APIVersion != 1 || options.edition() == nil {
		return snapshot.VersionPaths{}, invalid
	}
	for _, path := range []string{options.Resources, options.UserData, options.Cache, options.Dictionaries} {
		if !pathtrust.IsAbs(path) {
			return snapshot.VersionPaths{}, errors.New("invalid snapshot path")
		}
	}
	return snapshot.VersionPaths{Resources: options.Resources, UserData: options.UserData, Cache: options.Cache, Dictionaries: options.Dictionaries}, nil
}
