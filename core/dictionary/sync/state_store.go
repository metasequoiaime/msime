package sync

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"sort"

	"msime/core/base/sjson"
)

type StateFile struct {
	raw     persistedState
	Capture CaptureState
}

// NewStateBytes 创建一份可由 Rust 继续读取的初始同步状态。
func NewStateBytes(device string, key DataKey) ([]byte, error) {
	if !ValidLowerHex(device, 32) || key.KeyID == "" {
		return nil, errors.New("invalid dictionary sync initial state")
	}
	keys := []persistedKey{{KeyID: key.KeyID, Event: hex.EncodeToString(key.event[:]), Checkpoint: hex.EncodeToString(key.checkpoint[:])}}
	state := persistedState{Format: 1, Device: device, Keys: keys, Outbox: [][]json.RawMessage{}, Unappliable: [][]json.RawMessage{}, Retire: []string{}, Cleanup: []json.RawMessage{}, Schedule: map[string]json.RawMessage{}}
	return sjson.Marshal(state)
}

// LoadStateFile 读取状态并保留账本、密钥和调度字段，供本地状态更新后原样写回。
func LoadStateFile(data []byte) (*StateFile, error) {
	capture, err := LoadCaptureState(data)
	if err != nil {
		return nil, err
	}
	var raw persistedState
	if sjson.Unmarshal(data, &raw) != nil {
		return nil, errors.New("invalid dictionary sync state")
	}
	return &StateFile{raw: raw, Capture: capture}, nil
}

// Update 将 capture/apply 变更写入状态文档，保留未参与本地步骤的账本和运行元数据。
func (file *StateFile) Update(state CaptureState) error {
	file.Capture = state
	file.raw.Device = state.Device
	file.raw.Clock = state.Clock.Last
	file.raw.Outbox = encodeOutbox(state.Outbox)
	file.raw.Applied = encodeApplied(state.Applied)
	file.raw.Unappliable = encodeUnappliable(state.Unappliable)
	if file.raw.Ledger != nil {
		file.raw.Ledger.Epoch = state.Epoch
		file.raw.Ledger.Seq = state.Seq
		file.raw.Ledger.Head = state.Head
		file.raw.Ledger.KeyID = state.KeyID
	}
	if state.Guard == nil {
		file.raw.Guard = nil
	} else {
		file.raw.Guard = &persistedGuard{Deletions: uint64(state.Guard.Deletions)}
	}
	return nil
}

func (file *StateFile) Marshal() ([]byte, error) {
	return sjson.Marshal(file.raw)
}

func encodeOutbox(outbox map[WordKey]Pending) [][]json.RawMessage {
	keys := sortedWordKeys(outbox)
	result := make([][]json.RawMessage, 0, len(keys))
	for _, key := range keys {
		result = append(result, []json.RawMessage{marshalRaw([]string{key.Kind, key.Code, key.Word}), marshalRaw(struct {
			Live bool   `json:"live"`
			HLC  uint64 `json:"hlc"`
		}{Live: outbox[key].Live, HLC: outbox[key].HLC})})
	}
	return result
}

func encodeApplied(applied map[WordKey]struct{}) *[][]json.RawMessage {
	if applied == nil {
		return nil
	}
	keys := sortedWordKeys(applied)
	result := make([][]json.RawMessage, 0, len(keys))
	for _, key := range keys {
		result = append(result, []json.RawMessage{marshalRaw(key.Kind), marshalRaw(key.Code), marshalRaw(key.Word)})
	}
	return &result
}

func encodeUnappliable(values map[WordKey]SharedVersion) [][]json.RawMessage {
	keys := sortedWordKeys(values)
	result := make([][]json.RawMessage, 0, len(keys))
	for _, key := range keys {
		version := values[key]
		result = append(result, []json.RawMessage{marshalRaw([]string{key.Kind, key.Code, key.Word}), marshalRaw([]any{version.HLC, version.Device})})
	}
	return result
}

func sortedWordKeys(values any) []WordKey {
	keys := make([]WordKey, 0)
	switch typed := values.(type) {
	case map[WordKey]Pending:
		for key := range typed {
			keys = append(keys, key)
		}
	case map[WordKey]struct{}:
		for key := range typed {
			keys = append(keys, key)
		}
	case map[WordKey]SharedVersion:
		for key := range typed {
			keys = append(keys, key)
		}
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i].Kind != keys[j].Kind {
			return keys[i].Kind < keys[j].Kind
		}
		if keys[i].Code != keys[j].Code {
			return keys[i].Code < keys[j].Code
		}
		return keys[i].Word < keys[j].Word
	})
	return keys
}

func marshalRaw(value any) json.RawMessage {
	data, _ := sjson.Marshal(value)
	return data
}
