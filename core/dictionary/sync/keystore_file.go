package sync

import (
	"errors"
	"strings"

	"msime/core/base/sjson"
	"msime/core/base/storage"
)

const MaxKeystoreFileBytes = 8192

type StoredKeystore struct {
	_sjson   sjson.DenyUnknownFields
	Relay    string `json:"relay"`
	Space    string `json:"space"`
	Keystore string `json:"keystore"`
}

// WriteStoredKeystore 原子替换词库同步使用的密钥串文件。
func WriteStoredKeystore(directory, relay, space, keystore string) error {
	if !ValidKeystore(keystore) {
		return errors.New("invalid dictionary sync keystore")
	}
	data, err := sjson.Marshal(StoredKeystore{Relay: strings.TrimRight(relay, "/"), Space: space, Keystore: keystore})
	if err != nil {
		return err
	}
	if _, err := storage.CreateDirectoryAndCheck(directory); err != nil {
		return err
	}
	private, err := storage.OpenPrivateDirectory(directory)
	if err != nil {
		return err
	}
	defer private.Close()
	return private.WriteFile("cloud-clipboard-relay-keystore", data)
}

// ParseStoredKeystore 解析同步密钥串文件，并校验其网盘空间和密钥串格式。
func ParseStoredKeystore(data []byte, relay, space string) (StoredKeystore, error) {
	if len(data) == 0 || len(data) > MaxKeystoreFileBytes {
		return StoredKeystore{}, errors.New("dictionary sync keystore is too large")
	}
	var stored StoredKeystore
	if sjson.Unmarshal(data, &stored) != nil || stored.Relay != strings.TrimRight(relay, "/") || stored.Space != space || !ValidKeystore(stored.Keystore) {
		return StoredKeystore{}, errors.New("invalid dictionary sync keystore")
	}
	return stored, nil
}
