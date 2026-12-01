package sync

import (
	"encoding/json"
	"errors"

	"msime/core/base/sjson"
)

const MaxStateFileBytes = 64 << 20

type StoredState struct {
	Relay string          `json:"relay"`
	Space string          `json:"space"`
	State json.RawMessage `json:"state"`
}

// ParseStoredState 解析本机词库同步状态外壳，并限制单次读入的大小。
func ParseStoredState(data []byte) (StoredState, error) {
	if len(data) == 0 || len(data) > MaxStateFileBytes {
		return StoredState{}, errors.New("dictionary sync state is too large")
	}
	var stored StoredState
	if err := sjson.Unmarshal(data, &stored); err != nil {
		return StoredState{}, err
	}
	if len(stored.State) == 0 || string(stored.State) == "null" {
		return StoredState{}, errors.New("dictionary sync state is empty")
	}
	return stored, nil
}
