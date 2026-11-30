package snapshot

import (
	"errors"
	"io/fs"
	"os"
	"sync"
	"uuid"

	"msime/core/base/pathtrust"
	"msime/core/base/storage"
)

// CreateStagingDirectory 独占创建暂存目录，返回的清理函数只删除这次创建的目录。
func CreateStagingDirectory(root string, paths VersionPaths) (string, func() error, error) {
	if !pathtrust.IsAbs(root) {
		return "", nil, ErrInvalid
	}
	canonical, err := canonicalVersionPath(root)
	if err != nil {
		return "", nil, ErrUnavailable
	}
	for _, active := range []string{paths.Resources, paths.UserData, paths.Cache, paths.Dictionaries} {
		path, err := canonicalVersionPath(active)
		if err != nil {
			return "", nil, ErrUnavailable
		}
		if _, ok := pathtrust.StripPrefix(canonical, path); ok {
			return "", nil, ErrInvalid
		}
		if _, ok := pathtrust.StripPrefix(path, canonical); ok {
			return "", nil, ErrInvalid
		}
	}
	parent, err := storage.OpenPrivateDirectory(canonical)
	if err != nil {
		return "", nil, err
	}
	name := "snapshot-" + uuid.New().String()
	if err := parent.CreateDirectory(name); err != nil {
		parent.Close()
		return "", nil, err
	}
	staged, err := parent.OpenDirectory(name)
	if err != nil {
		parent.Close()
		return "", nil, err
	}
	identity, err := staged.Stat()
	staged.Close()
	if err != nil {
		parent.Close()
		return "", nil, err
	}
	cleanup := sync.OnceValue(func() error {
		defer parent.Close()
		directory, err := parent.OpenDirectory(name)
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		current, err := directory.Stat()
		directory.Close()
		if err != nil {
			return err
		}
		if !os.SameFile(identity, current) {
			return ErrConflict
		}
		return parent.RemoveTree(name)
	})
	return pathtrust.Join(canonical, name), cleanup, nil
}

// WriteActivationReceipt 在尚未发布的用户根内写回执，目录换入最后才发布该文件。
func WriteActivationReceipt(userData, activationID string) error {
	id, err := uuid.Parse(activationID)
	if err != nil || id.String() != activationID {
		return ErrInvalid
	}
	return storage.ReplacePrivateFile(pathtrust.Join(userData, activationReceiptName), []byte(activationID))
}
