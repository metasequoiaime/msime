package sync

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"sort"

	"msime/core/base/sjson"
)

// RekeyState 将本机状态切换到远端新 epoch 和新数据密钥，并保留现有共享副本。
func (file *StateFile) RekeyState(epoch, seq uint64, head string, key DataKey, generation uint64, lineage, revoke string) error {
	if file == nil || file.raw.Ledger == nil || !ValidLowerHex(head, 64) || !ValidLowerHex(lineage, 32) || key.KeyID == "" {
		return errors.New("invalid dictionary sync rekey state")
	}
	if revoke != "" {
		file.Capture.Replica.Retire(revoke)
		found := false
		for _, value := range file.raw.Retire {
			if value == revoke {
				found = true
				break
			}
		}
		if !found {
			file.raw.Retire = append(file.raw.Retire, revoke)
		}
	}
	file.Capture.Epoch, file.Capture.Seq, file.Capture.Head = epoch, seq, head
	file.Capture.KeyID = key.KeyID
	file.Capture.Sealed = false
	if file.Capture.Keys == nil {
		file.Capture.Keys = make(map[string]DataKey)
	}
	file.Capture.Keys[key.KeyID] = key
	ledger := file.raw.Ledger
	ledger.Epoch, ledger.Seq, ledger.Head = epoch, seq, head
	ledger.Events, ledger.Bytes = 0, 0
	ledger.Sealed = nil
	ledger.KeyID, ledger.Generation, ledger.Lineage = key.KeyID, generation, lineage
	ledger.Replica = encodePersistedReplica(file.Capture.Replica)
	encoded := persistedKey{KeyID: key.KeyID, Event: hex.EncodeToString(key.event[:]), Checkpoint: hex.EncodeToString(key.checkpoint[:])}
	for _, existing := range file.raw.Keys {
		if existing.KeyID == key.KeyID {
			return nil
		}
	}
	file.raw.Keys = append(file.raw.Keys, encoded)
	return nil
}

// RestartState 写回以本机词库重建后的新 lineage 和共享账本。
func (file *StateFile) RestartState(state CaptureState, generation uint64, lineage string) error {
	if file == nil || file.raw.Ledger == nil || !ValidLowerHex(state.Head, 64) || !ValidLowerHex(lineage, 32) || state.KeyID == "" {
		return errors.New("invalid dictionary sync restart state")
	}
	file.Capture = state
	file.raw.Clock = state.Clock.Last
	file.raw.Outbox = encodeOutbox(state.Outbox)
	file.raw.Applied = encodeApplied(state.Applied)
	file.raw.Unappliable = encodeUnappliable(state.Unappliable)
	file.raw.Retire = nil
	file.raw.Guard = nil
	ledger := file.raw.Ledger
	ledger.Epoch, ledger.Seq, ledger.Head = state.Epoch, state.Seq, state.Head
	ledger.Events, ledger.Bytes = 0, 0
	ledger.Sealed = nil
	ledger.KeyID, ledger.Generation, ledger.Lineage = state.KeyID, generation, lineage
	ledger.Replica = encodePersistedReplica(state.Replica)
	return nil
}

func encodePersistedReplica(replica Replica) *persistedReplica {
	writers := make([]string, 0)
	seen := make(map[string]struct{})
	for _, record := range replica.Entries {
		if _, ok := seen[record.Device]; !ok {
			seen[record.Device] = struct{}{}
			writers = append(writers, record.Device)
		}
	}
	sort.Strings(writers)
	indices := make(map[string]uint64, len(writers))
	for index, writer := range writers {
		indices[writer] = uint64(index)
	}
	deviceIDs := make([]string, 0, len(replica.Devices))
	for device := range replica.Devices {
		deviceIDs = append(deviceIDs, device)
	}
	sort.Strings(deviceIDs)
	devices := make([][]json.RawMessage, 0, len(deviceIDs))
	for _, device := range deviceIDs {
		info := replica.Devices[device]
		devices = append(devices, []json.RawMessage{marshalRaw(device), marshalRaw(info.Ack), marshalRaw(info.Seen), marshalRaw(info.Retired)})
	}
	keys := make([]WordKey, 0, len(replica.Entries))
	for key := range replica.Entries {
		keys = append(keys, key)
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
	entries := make([][]json.RawMessage, 0, len(keys))
	for _, key := range keys {
		record := replica.Entries[key]
		entries = append(entries, []json.RawMessage{marshalRaw(key.Kind), marshalRaw(key.Code), marshalRaw(key.Word), marshalRaw(record.HLC), marshalRaw(indices[record.Device]), marshalRaw(record.Seq), marshalRaw(record.Live)})
	}
	return &persistedReplica{Writers: writers, Devices: devices, Entries: entries}
}

type StateFile struct {
	raw     persistedState
	Capture CaptureState
}

// RekeyMetadata 返回当前 ledger 的 generation 和 lineage，供远端换钥建立新 epoch。
func (file *StateFile) RekeyMetadata() (uint64, string, bool) {
	if file == nil || file.raw.Ledger == nil || !ValidLowerHex(file.raw.Ledger.Lineage, 32) {
		return 0, "", false
	}
	return file.raw.Ledger.Generation, file.raw.Ledger.Lineage, true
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
