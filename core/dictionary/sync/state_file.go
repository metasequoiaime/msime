package sync

import (
	"encoding/json"
	"errors"
	"io"
	"strings"

	"msime/core/base/sjson"
	"msime/core/base/storage"
)

const MaxStateFileBytes = 64 << 20
const StateFileName = "dictionary-sync-state"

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

func EncodeStoredState(relay, space string, state []byte) ([]byte, error) {
	if len(state) == 0 || string(state) == "null" {
		return nil, errors.New("dictionary sync state is empty")
	}
	return sjson.Marshal(StoredState{Relay: strings.TrimRight(relay, "/"), Space: space, State: json.RawMessage(state)})
}

// WriteStoredState 使用私有目录的暂存文件和原子替换写入同步状态。
func WriteStoredState(directory, relay, space string, state []byte) error {
	encoded, err := EncodeStoredState(relay, space, state)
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
	return private.WriteFile(StateFileName, encoded)
}

func ReadStoredState(directory string) (StoredState, error) {
	private, err := storage.OpenPrivateDirectory(directory)
	if err != nil {
		return StoredState{}, err
	}
	defer private.Close()
	file, err := private.OpenFile(StateFileName)
	if err != nil {
		return StoredState{}, err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || info.Size() > MaxStateFileBytes {
		return StoredState{}, errors.New("dictionary sync state is too large")
	}
	data, err := io.ReadAll(io.LimitReader(file, MaxStateFileBytes+1))
	if err != nil || len(data) > MaxStateFileBytes {
		return StoredState{}, errors.New("dictionary sync state is too large")
	}
	return ParseStoredState(data)
}
