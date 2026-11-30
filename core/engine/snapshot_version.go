package engine

import (
	"msime/core/dictionary/snapshot"
	msimeengine "msime/engine-go"
)

// ReadSnapshotLocalVersion 在同一共享租约内读取路径、引擎日志修订号和激活回执。
func (engine *Engine) ReadSnapshotLocalVersion(paths snapshot.VersionPaths) (string, error) {
	lease, err := engine.library.AcquireLease(msimeengine.Paths{
		UserData: paths.UserData, Dictionaries: paths.Dictionaries,
	}, msimeengine.LeaseSession, 0)
	if err != nil {
		return "", err
	}
	defer lease.Release()
	return snapshot.ReadLocalVersion(paths, func() (string, error) {
		return engine.DictionaryStateRevision(paths.Resources, paths.UserData, paths.Cache, paths.Dictionaries)
	})
}
