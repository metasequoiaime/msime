// Package folder 负责把用户选中的候选皮肤目录安全地复制到皮肤根目录。
package folder

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sync"

	"msime/core/base/storage"
	"msime/core/skin/catalog"
)

const (
	MaxImportDepth = 16
	maxEntries     = 4096
	maxBytes       = 256 * 1024 * 1024
)

var rootWrites sync.Mutex

// ErrExists 表示调用方没有授权覆盖同名皮肤。
var ErrExists = errors.New("candidate_skin_exists")

// Import 校验并完整替换一个外部皮肤目录。
func Import(source, root string) (string, error) {
	if err := storage.RejectSymlink(source); err != nil {
		return "", errors.New("skin_manifest")
	}
	sourceInfo, err := os.Lstat(source)
	if err != nil || !sourceInfo.IsDir() || sourceInfo.Mode()&fs.ModeSymlink != 0 {
		return "", errors.New("skin_manifest")
	}
	id := filepath.Base(filepath.Clean(source))
	if !catalog.IsExternalID(id) {
		return "", errors.New("skin_name")
	}
	manifest := filepath.Join(source, "skin.toml")
	manifestInfo, err := os.Lstat(manifest)
	if err != nil || !manifestInfo.Mode().IsRegular() || manifestInfo.Mode()&fs.ModeSymlink != 0 {
		return "", errors.New("skin_manifest")
	}
	packageValue, err := catalog.Load(filepath.Dir(source), id)
	if err != nil || packageValue == nil {
		return "", errors.New("skin_manifest")
	}
	_, err = InstallDraft(source, root, true, nil)
	if err != nil {
		return "", err
	}
	return id, nil
}

// InstallDraft 把已准备的私有草稿复制到皮肤根目录，并在同一个写锁内校验同名冲突和替换。
func InstallDraft(source, root string, replace bool, validate func() error) (bool, error) {
	id := filepath.Base(source)
	if !catalog.IsExternalID(id) {
		return false, errors.New("skin_name")
	}
	if ok, err := storage.CreateDirectoryAndCheck(root); err != nil || !ok {
		return false, errors.New("storage")
	}

	rootWrites.Lock()
	defer rootWrites.Unlock()
	rootDirectory, err := storage.OpenPrivateDirectory(root)
	if err != nil {
		return false, errors.New("storage")
	}
	defer rootDirectory.Close()
	_, statErr := os.Lstat(filepath.Join(root, id))
	existed := statErr == nil
	if statErr != nil && !errors.Is(statErr, fs.ErrNotExist) {
		return false, errors.New("storage")
	}
	if existed && !replace {
		return false, ErrExists
	}
	if validate != nil {
		if err := validate(); err != nil {
			return false, err
		}
	}
	stagingName := ".import-" + id
	backupName := ".replaced-" + id
	_ = rootDirectory.RemoveTree(stagingName)
	_ = rootDirectory.RemoveTree(backupName)
	if err := rootDirectory.CreateDirectory(stagingName); err != nil {
		return false, errors.New("storage")
	}
	stagingDirectory, err := rootDirectory.OpenDirectory(stagingName)
	if err != nil {
		_ = rootDirectory.RemoveTree(stagingName)
		return false, errors.New("storage")
	}
	budget := importBudget{entries: maxEntries, bytes: maxBytes}
	err = copyTree(source, stagingDirectory, 0, &budget)
	stagingDirectory.Close()
	if err != nil {
		_ = rootDirectory.RemoveTree(stagingName)
		return false, errors.New("storage")
	}
	if existed {
		if err := storage.Rename(rootDirectory, id, rootDirectory, backupName); err != nil {
			_ = rootDirectory.RemoveTree(stagingName)
			return false, errors.New("storage")
		}
	}
	if err := storage.Rename(rootDirectory, stagingName, rootDirectory, id); err != nil {
		if _, backupErr := os.Lstat(filepath.Join(root, backupName)); backupErr == nil {
			_ = storage.Rename(rootDirectory, backupName, rootDirectory, id)
		}
		_ = rootDirectory.RemoveTree(stagingName)
		return false, errors.New("storage")
	}
	_ = rootDirectory.RemoveTree(backupName)
	return existed, nil
}

type importBudget struct {
	entries int
	bytes   int64
}

func copyTree(source string, destination *storage.Directory, depth int, budget *importBudget) error {
	if depth > MaxImportDepth {
		return errors.New("skin folder too deep")
	}
	entries, err := os.ReadDir(source)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		budget.entries--
		if budget.entries < 0 {
			return errors.New("skin folder too large")
		}
		name := entry.Name()
		path := filepath.Join(source, name)
		info, err := os.Lstat(path)
		if err != nil {
			return err
		}
		switch {
		case info.IsDir():
			if err := destination.CreateDirectory(name); err != nil {
				return err
			}
			child, err := destination.OpenDirectory(name)
			if err != nil {
				return err
			}
			err = copyTree(path, child, depth+1, budget)
			child.Close()
			if err != nil {
				return err
			}
		case info.Mode().IsRegular():
			input, err := storage.OpenPrivateFile(path)
			if err != nil {
				return err
			}
			length := info.Size()
			budget.bytes -= length
			if budget.bytes < 0 {
				input.Close()
				return errors.New("skin folder too large")
			}
			_, err = destination.WriteFileWith(name, func(output *os.File) error {
				_, copyErr := io.Copy(output, input)
				return copyErr
			})
			input.Close()
			if err != nil {
				return err
			}
		}
	}
	return nil
}

// WithWriteLock 将已安装包的原地编辑与目录导入、草稿安装串行化。
func WithWriteLock(edit func() error) error {
	rootWrites.Lock()
	defer rootWrites.Unlock()
	return edit()
}
