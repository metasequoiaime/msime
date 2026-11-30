// Package sync 保存候选皮肤同步状态并实现本地皮肤删除。
package sync

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sync"

	"msime/core/base/filelock"
	"msime/core/base/sjson"
	"msime/core/base/storage"
	"msime/core/prefs"
	"msime/core/skin/catalog"
	"msime/core/skin/folder"
)

const (
	StateFile                  = "candidate-skin-sync.json"
	maxStateBytes              = 1 << 20
	ErrorInUse                 = "candidate_skin_in_use"
	ErrorNotInstalled          = "candidate_skin_not_installed"
	ErrorPackage               = "candidate_skin_package"
	ErrorPreferencesUnreadable = "preferences_unreadable"
	ErrorStorage               = "storage"
)

// Error 是删除入口向宿主公开的错误码。
type Error string

func (e Error) Error() string { return string(e) }

var operationMu sync.Mutex

// StatePath 返回和皮肤根目录同级的同步状态文件路径。
func StatePath(root string) string {
	return filepath.Join(filepath.Dir(filepath.Clean(root)), StateFile)
}

type syncState struct {
	Packages map[string]any `json:"packages"`
}

// DeleteUnselected 按 Rust candidate_sync::delete_unselected 的规则删除本地包。
// 返回值表示同步状态中是否曾记录过这个包。同步状态本身不会被删除。
func DeleteUnselected(root, statePath string, custom prefs.CustomTheme, id string) (bool, error) {
	if !catalog.IsExternalID(id) {
		return false, Error(ErrorPackage)
	}
	if custom.CandidateSkin != nil && *custom.CandidateSkin == id ||
		custom.CandidateSkinDark != nil && *custom.CandidateSkinDark == id {
		return false, Error(ErrorInUse)
	}

	operationMu.Lock()
	defer operationMu.Unlock()

	stateDirectory, stateLock, err := lockState(statePath)
	if err != nil {
		return false, Error(ErrorStorage)
	}
	defer stateLock.Release()
	defer stateDirectory.Close()

	synced := stateHasPackage(stateDirectory, filepath.Base(statePath), id)
	err = removePackage(root, id)
	if err != nil && !errors.Is(err, Error(ErrorNotInstalled)) {
		return false, err
	}
	return synced, err
}

func removePackage(root, id string) error {
	if err := storage.RejectSymlink(root); err != nil {
		return Error(ErrorStorage)
	}
	rootInfo, err := os.Lstat(root)
	if errors.Is(err, fs.ErrNotExist) {
		return Error(ErrorNotInstalled)
	}
	if err != nil || !rootInfo.IsDir() {
		return Error(ErrorStorage)
	}
	rootDirectory, err := storage.OpenPrivateDirectory(root)
	if err != nil {
		return Error(ErrorStorage)
	}
	defer rootDirectory.Close()

	return folder.WithWriteLock(func() error {
		entry, err := os.Lstat(filepath.Join(root, id))
		if errors.Is(err, fs.ErrNotExist) {
			return Error(ErrorNotInstalled)
		}
		if err != nil {
			return Error(ErrorStorage)
		}
		if entry.Mode()&fs.ModeSymlink != 0 || !entry.IsDir() {
			return Error(ErrorPackage)
		}
		aside := ".removed-" + id
		_ = rootDirectory.RemoveTree(aside)
		if err := storage.Rename(rootDirectory, id, rootDirectory, aside); err != nil {
			return Error(ErrorStorage)
		}
		if err := rootDirectory.RemoveTree(aside); err != nil {
			_ = storage.Rename(rootDirectory, aside, rootDirectory, id)
			return Error(ErrorStorage)
		}
		return nil
	})
}

func lockState(path string) (*storage.Directory, *filelock.Scoped, error) {
	if err := storage.RejectSymlink(path); err != nil {
		return nil, nil, err
	}
	parent := filepath.Dir(filepath.Clean(path))
	if ok, err := storage.CreateDirectoryAndCheck(parent); err != nil || !ok {
		if err == nil {
			err = fmt.Errorf("state parent is not a directory")
		}
		return nil, nil, err
	}
	directory, err := storage.OpenPrivateDirectory(parent)
	if err != nil {
		return nil, nil, err
	}
	lockFile, err := directory.OpenLockFile(filepath.Base(path) + ".lock")
	if err != nil {
		directory.Close()
		return nil, nil, err
	}
	lock, err := filelock.Exclusive(lockFile)
	if err != nil {
		directory.Close()
		return nil, nil, err
	}
	return directory, lock, nil
}

func stateHasPackage(directory *storage.Directory, name, id string) bool {
	file, err := directory.OpenFile(name)
	if errors.Is(err, fs.ErrNotExist) {
		return false
	}
	if err != nil {
		return false
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || info.Size() > maxStateBytes {
		return false
	}
	data, err := io.ReadAll(io.LimitReader(file, maxStateBytes+1))
	if err != nil || len(data) > maxStateBytes {
		return false
	}
	var state syncState
	if err := sjson.Unmarshal(data, &state); err != nil {
		return false
	}
	_, ok := state.Packages[id]
	return ok
}
