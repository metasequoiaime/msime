package resources

import (
	"errors"
	"io/fs"
	"os"

	"msime/core/base/pathtrust"
	"msime/core/base/storage"
)

// RemoveResourcePack 删除已知资源包的完整发布目录，并返回是否确实删除了目录。
func RemoveResourcePack(stateRoot, pack string) (bool, error) {
	if _, ok := ResourcePackVerificationSet(pack); !ok {
		return false, nil
	}
	if err := storage.RejectSymlink(stateRoot); err != nil {
		return false, nil
	}
	root := pathtrust.Join(stateRoot, "resource-packs")
	if err := storage.RejectSymlink(root); err != nil {
		return false, nil
	}
	directory, err := storage.OpenPrivateDirectory(root)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	defer directory.Close()
	target := pathtrust.Join(root, pack)
	info, err := os.Lstat(target)
	if errors.Is(err, fs.ErrNotExist) || err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return false, nil
	}
	manifest, err := os.Lstat(pathtrust.Join(target, "msime-model.json"))
	if err != nil || !manifest.Mode().IsRegular() || manifest.Mode()&os.ModeSymlink != 0 {
		return false, nil
	}
	if err := directory.RemoveTree(pack); err != nil {
		return false, err
	}
	return true, nil
}
