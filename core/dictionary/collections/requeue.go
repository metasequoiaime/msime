package collections

import (
	"errors"
	"os"
	"path/filepath"

	"msime/core/base/filelock"
	"msime/core/base/pathtrust"
	"msime/core/base/storage"
)

// RequeueEnabledAfterReset 在 Engine 清除学习数据后重新排入仍启用集合的词条。
// 不存在集合目录时保持 Rust 的幂等行为，不创建目录。
func RequeueEnabledAfterReset(preferencesDirectory string) (View, error) {
	if !pathtrust.IsAbs(preferencesDirectory) {
		return View{}, ErrInvalid
	}
	directory := filepath.Join(preferencesDirectory, DirectoryName)
	info, err := os.Lstat(directory)
	if errors.Is(err, os.ErrNotExist) {
		queued := 0
		return View{Collections: []Collection{}, Formats: append([]string(nil), formats[:]...), Queued: &queued}, nil
	}
	if err != nil || !info.IsDir() {
		return View{}, ErrStorage
	}
	if err := storage.RejectSymlink(directory); err != nil {
		return View{}, ErrStorage
	}
	private, err := storage.OpenPrivateDirectory(directory)
	if err != nil {
		return View{}, ErrStorage
	}
	defer private.Close()
	lockFile, err := private.OpenLockFile("index.json.lock")
	if err != nil {
		return View{}, ErrStorage
	}
	lock, err := filelock.Exclusive(lockFile)
	if err != nil {
		return View{}, ErrStorage
	}
	locked := true
	defer func() {
		if locked {
			_ = lock.Release()
		}
	}()

	index, files, err := readFlushCollections(private)
	if err != nil {
		return View{}, err
	}
	outbox, err := readOutboxFile(private)
	if err != nil {
		return View{}, err
	}
	preexisting := make(map[string]struct{})
	if err := writePreexisting(private, preexisting); err != nil {
		return View{}, err
	}

	queued := 0
	for _, item := range index.Collections {
		if !item.Enabled {
			continue
		}
		file := files[item.ID]
		for _, entry := range file.Entries {
			identity := wordIdentity(entry)
			var existing *outboxOperation
			for position := range outbox.Operations {
				if wordIdentity(outbox.Operations[position].Word) == identity {
					copy := outbox.Operations[position]
					existing = &copy
					break
				}
			}
			if existing != nil && existing.Op == "add" {
				continue
			}
			if existing != nil && existing.Op == "remove" {
				outbox.Operations = removeIdentities(outbox.Operations, []string{identity})
			}
			queueOutboxOperation(outbox, outboxOperation{Op: "add", Collection: item.ID, Word: entry})
			queued++
		}
	}
	if err := writeOutbox(private, outbox); err != nil {
		return View{}, err
	}
	locked = false
	_ = lock.Release()

	view, flushErr := Flush(preferencesDirectory)
	if flushErr != nil {
		if !errors.Is(flushErr, ErrPersonalBusy) && !errors.Is(flushErr, ErrPersonalFailed) {
			return View{}, flushErr
		}
		view, err = Load(preferencesDirectory)
		if err != nil {
			return View{}, err
		}
	}
	view.Queued = &queued
	view.Sent = nil
	return view, nil
}
