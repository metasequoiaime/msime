package sync

import (
	"sort"

	"msime/core/base/sjson"
)

// CheckpointState 描述换钥后要写入新 epoch 的共享账本位置。
type CheckpointState struct {
	Epoch      uint64
	Seq        uint64
	Head       string
	Generation uint64
	Lineage    string
	Key        DataKey
	Replica    Replica
}

// EncodeReplicaCheckpoint 生成与 Rust 检查点格式兼容的加密文件。
func EncodeReplicaCheckpoint(state CheckpointState, nonce []byte) ([]byte, error) {
	if !ValidLowerHex(state.Head, 64) || !ValidLowerHex(state.Lineage, 32) || state.Key.KeyID == "" {
		return nil, ErrCheckpointInvalid
	}
	writers := make([]string, 0)
	seenWriters := make(map[string]struct{})
	for _, record := range state.Replica.Entries {
		if _, ok := seenWriters[record.Device]; !ok {
			seenWriters[record.Device] = struct{}{}
			writers = append(writers, record.Device)
		}
	}
	sort.Strings(writers)
	writerIndex := make(map[string]uint64, len(writers))
	for index, writer := range writers {
		writerIndex[writer] = uint64(index)
	}
	devices := make([][]any, 0, len(state.Replica.Devices))
	deviceIDs := make([]string, 0, len(state.Replica.Devices))
	for device := range state.Replica.Devices {
		deviceIDs = append(deviceIDs, device)
	}
	sort.Strings(deviceIDs)
	for _, device := range deviceIDs {
		info := state.Replica.Devices[device]
		devices = append(devices, []any{device, info.Ack, info.Seen, info.Retired})
	}
	keys := make([]WordKey, 0, len(state.Replica.Entries))
	for key := range state.Replica.Entries {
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
	entries := make([][]any, 0, len(keys))
	for _, key := range keys {
		record := state.Replica.Entries[key]
		index, ok := writerIndex[record.Device]
		if !ok || !ValidWordKey(key) || !ValidHLC(record.HLC) {
			return nil, ErrCheckpointInvalid
		}
		entries = append(entries, []any{key.Kind, key.Code, key.Word, record.HLC, index, record.Seq, record.Live})
	}
	plaintext, err := sjson.Marshal(struct {
		Writers []string `json:"writers"`
		Devices [][]any  `json:"devices"`
		Entries [][]any  `json:"entries"`
	}{writers, devices, entries})
	if err != nil {
		return nil, err
	}
	header := CheckpointHeader{Epoch: state.Epoch, Seq: state.Seq, Head: state.Head, Generation: state.Generation, Lineage: state.Lineage, KeyID: state.Key.KeyID}
	boxed, err := state.Key.Seal(CryptoCheckpoint, plaintext, CheckpointAAD(header), nonce)
	if err != nil {
		return nil, err
	}
	return EncodeCheckpointBox(CheckpointBox{Format: Format, Version: FormatVersion, Epoch: state.Epoch, Seq: state.Seq, Head: state.Head, Generation: state.Generation, Lineage: state.Lineage, KeyID: state.Key.KeyID, Box: boxed})
}
