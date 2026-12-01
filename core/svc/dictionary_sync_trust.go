package svc

import (
	"encoding/json"
	"errors"
	"io"
	"os"

	"msime/core/base/filelock"
	"msime/core/base/pathtrust"
	"msime/core/base/sjson"
	"msime/core/base/storage"
)

const (
	dictionarySyncStateFile       = "dictionary-sync-state"
	dictionarySyncLockFile        = "dictionary-sync.lock"
	dictionarySyncWebDAVStateFile = "cloud-clipboard-webdav-state"
	dictionarySyncMaxStateBytes   = 64 << 20
)

// 探测网盘后忘掉远端日志位置，保留本机设备身份、密钥和调度信息。
// 这对应 DictionarySync::forget_remote，探测成功后才调用。
func dictionarySyncTrustRemote(directory string) error {
	if !pathtrust.IsAbs(directory) {
		return errors.New("invalid dictionary sync directory")
	}
	ok, err := storage.CreateDirectoryAndCheck(directory)
	if err != nil || !ok {
		return errors.New("dictionary sync storage unavailable")
	}
	private, err := storage.OpenPrivateDirectory(directory)
	if err != nil {
		return err
	}
	defer private.Close()
	lockFile, err := private.OpenLockFile(dictionarySyncLockFile)
	if err != nil {
		return err
	}
	lock, err := filelock.Exclusive(lockFile)
	if err != nil {
		return err
	}
	stateFile, err := private.OpenFile(dictionarySyncStateFile)
	if err == nil {
		data, readErr := io.ReadAll(io.LimitReader(stateFile, dictionarySyncMaxStateBytes+1))
		_ = stateFile.Close()
		if readErr != nil || len(data) > dictionarySyncMaxStateBytes {
			lock.Release()
			return errors.New("dictionary sync state unavailable")
		}
		var state map[string]json.RawMessage
		if sjson.Unmarshal(data, &state) == nil && state != nil {
			for key, value := range map[string]json.RawMessage{
				"ledger":      json.RawMessage("null"),
				"outbox":      json.RawMessage("{}"),
				"applied":     json.RawMessage("null"),
				"unappliable": json.RawMessage("{}"),
				"acked":       json.RawMessage("0"),
				"cleanup":     json.RawMessage("[]"),
				"guard":       json.RawMessage("null"),
			} {
				state[key] = value
			}
			updated, marshalErr := sjson.Marshal(state)
			if marshalErr != nil || private.WriteFile(dictionarySyncStateFile, updated) != nil {
				lock.Release()
				return errors.New("dictionary sync state unavailable")
			}
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		lock.Release()
		return err
	}
	lock.Release()

	relayLockFile, err := private.OpenLockFile("cloud-clipboard-relay.lock")
	if err != nil {
		return err
	}
	relayLock, err := filelock.Exclusive(relayLockFile)
	if err != nil {
		return err
	}
	defer relayLock.Release()
	if err := private.RemoveFile(dictionarySyncWebDAVStateFile); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}
