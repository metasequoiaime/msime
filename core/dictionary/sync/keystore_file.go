package sync

import (
	"errors"
	"strings"

	"msime/core/base/sjson"
)

const MaxKeystoreFileBytes = 8192

type StoredKeystore struct {
	_sjson   sjson.DenyUnknownFields
	Relay    string `json:"relay"`
	Space    string `json:"space"`
	Keystore string `json:"keystore"`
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
