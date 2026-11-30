package sync

import (
	"errors"
	"maps"
	"path/filepath"
	"uuid"

	"msime/core/account"
	"msime/core/base/boundedio"
	"msime/core/base/serde"
	"msime/core/base/sjson"
	"msime/core/base/storage"
	"msime/core/skin/editor"
)

type syncedPublication struct {
	_           serde.Serde `serde:"SyncedPackage"`
	CloudID     string      `serde:"cloud_id" json:"cloud_id"`
	CloudDigest string      `serde:"cloud_digest" json:"cloud_digest"`
	LocalDigest string      `serde:"local_digest" json:"local_digest"`
}

type publicationState struct {
	_         serde.Serde                  `serde:"SyncState"`
	UserID    string                       `serde:"user_id,default" json:"user_id"`
	Packages  map[string]syncedPublication `serde:"packages,default" json:"packages"`
	Installed map[string]string            `serde:"installed,default" json:"installed"`
}

func (state *publicationState) bindUser(user string) {
	if state.UserID != user {
		state.UserID = user
		clear(state.Packages)
	}
}

func readPublications(directory *storage.Directory, name string) publicationState {
	var state publicationState
	if file, err := directory.OpenFile(name); err == nil {
		data, err := boundedio.ReadBoundedFile(file, maxStateBytes, func() error { return Error(ErrorStorage) })
		file.Close()
		if err == nil && serde.Parse(data, &state) == nil && canonicalizePublicationIDs(&state) {
			return state
		}
	}
	return publicationState{}
}

func canonicalizePublicationIDs(state *publicationState) bool {
	for key, entry := range state.Packages {
		id, err := uuid.Parse(entry.CloudID)
		if err != nil {
			return false
		}
		entry.CloudID = id.String()
		state.Packages[key] = entry
	}
	for key, entry := range state.Installed {
		id, err := uuid.Parse(entry)
		if err != nil {
			return false
		}
		state.Installed[key] = id.String()
	}
	return true
}

func updatePublications(path string, update func(*publicationState) error) error {
	return withPublicationState(path, func(state *publicationState, save func() error) error {
		if err := update(state); err != nil {
			return err
		}
		return save()
	})
}

func withPublicationState(path string, use func(*publicationState, func() error) error) error {
	operationMu.Lock()
	defer operationMu.Unlock()
	directory, lock, err := lockState(path)
	if err != nil {
		return account.Storage
	}
	defer directory.Close()
	defer lock.Release()
	name := filepath.Base(path)
	state := readPublications(directory, name)
	if state.Packages == nil {
		state.Packages = make(map[string]syncedPublication)
	}
	if state.Installed == nil {
		state.Installed = make(map[string]string)
	}
	return use(&state, func() error {
		data, err := sjson.MarshalPretty(state)
		if err != nil || directory.WriteFile(name, data) != nil {
			return account.Storage
		}
		return nil
	})
}

// InstallDownloaded 安装已校验的下载包，在同步状态中记下它所属的社区发布。
func InstallDownloaded(root string, pack account.CandidateSkinPackage, replace bool) error {
	err := updatePublications(StatePath(root), func(state *publicationState) error {
		draft := editor.Draft{ID: pack.PackageID, Manifest: pack.Manifest, Files: pack.Files}
		if _, err := draft.Install(root, replace); err != nil {
			var failure *editor.Failure
			if errors.As(err, &failure) {
				// 下载接口只返回包错误码，编辑器另外返回清单的诊断文本。
				return &editor.Failure{Code: failure.Code}
			}
			if errors.Is(err, editor.ErrNeedsNative) {
				return err
			}
			return &editor.Failure{Code: ErrorStorage}
		}
		delete(state.Packages, pack.PackageID)
		state.Installed[pack.PackageID] = pack.ID
		return nil
	})
	if errors.Is(err, account.Storage) {
		return &editor.Failure{Code: ErrorStorage}
	}
	return err
}

// Unpublish 忘掉库中下架的行，让下一次同步保留仍在磁盘上的皮肤。
func Unpublish(root string, id uuid.UUID, unpublish func() error) error {
	return updatePublications(StatePath(root), func(state *publicationState) error {
		if err := unpublish(); err != nil && !errors.Is(err, account.NotFound) {
			return err
		}
		cloudID := id.String()
		maps.DeleteFunc(state.Packages, func(_ string, entry syncedPublication) bool {
			return entry.CloudID == cloudID
		})
		return nil
	})
}
