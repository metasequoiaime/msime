package sync

import (
	"encoding/json"
	"errors"

	"msime/core/base/sjson"
)

type persistedState struct {
	_sjson      sjson.DenyUnknownFields
	Format      uint32                     `json:"format"`
	Device      string                     `json:"device"`
	Clock       uint64                     `json:"clock"`
	Ledger      *persistedLedger           `json:"ledger"`
	Outbox      [][]json.RawMessage        `json:"outbox"`
	Applied     *[][]json.RawMessage       `json:"applied"`
	Unappliable [][]json.RawMessage        `json:"unappliable"`
	Acked       uint64                     `json:"acked"`
	Retire      []string                   `json:"retire"`
	Keys        []persistedKey             `json:"keys"`
	Guard       *persistedGuard            `json:"guard"`
	Cleanup     []json.RawMessage          `json:"cleanup"`
	LastEventAt int64                      `json:"last_event_at"`
	Skew        bool                       `json:"skew"`
	Schedule    map[string]json.RawMessage `json:"schedule"`
}

type persistedLedger struct {
	_sjson     sjson.DenyUnknownFields
	Epoch      uint64            `json:"epoch"`
	Seq        uint64            `json:"seq"`
	Head       string            `json:"head"`
	Events     uint32            `json:"events"`
	Bytes      uint64            `json:"bytes"`
	Sealed     *json.RawMessage  `json:"sealed"`
	KeyID      string            `json:"key_id"`
	Generation uint64            `json:"generation"`
	Lineage    string            `json:"lineage"`
	Replica    *persistedReplica `json:"replica"`
}

type persistedKey struct {
	_sjson     sjson.DenyUnknownFields
	KeyID      string `json:"key_id"`
	Event      string `json:"event"`
	Checkpoint string `json:"checkpoint"`
}

type persistedGuard struct {
	_sjson    sjson.DenyUnknownFields
	Deletions uint64 `json:"deletions"`
}

type persistedReplica struct {
	_sjson  sjson.DenyUnknownFields
	Writers []string            `json:"writers"`
	Devices [][]json.RawMessage `json:"devices"`
	Entries [][]json.RawMessage `json:"entries"`
}

// LoadCaptureState 将 Rust 写入的状态文件内容加载为本地 capture/apply 使用的状态。
// 状态中未实现的加密密钥和调度字段由后续完整 run 接线保留在文件层。
func LoadCaptureState(data []byte) (CaptureState, error) {
	var persisted persistedState
	if sjson.Unmarshal(data, &persisted) != nil || !ValidStateMetadata(persisted.Format, persisted.Device) {
		return CaptureState{}, errors.New("invalid dictionary sync state")
	}
	outbox, ok := ParseOutbox(persisted.Outbox)
	if !ok {
		return CaptureState{}, errors.New("invalid dictionary sync outbox")
	}
	var applied map[WordKey]struct{}
	if persisted.Applied != nil {
		applied, ok = ParseApplied(*persisted.Applied)
		if !ok {
			return CaptureState{}, errors.New("invalid dictionary sync applied set")
		}
	}
	unappliable, valid := parseUnappliable(persisted.Unappliable)
	if !valid {
		return CaptureState{}, errors.New("invalid dictionary sync unappliable set")
	}
	stateKeys := make([]StateKey, len(persisted.Keys))
	for index, key := range persisted.Keys {
		stateKeys[index] = StateKey{KeyID: key.KeyID, Event: key.Event, Checkpoint: key.Checkpoint}
	}
	replica := Replica{Entries: map[WordKey]Record{}, Devices: map[string]DeviceInfo{}}
	if persisted.Ledger != nil {
		if persisted.Ledger.Replica == nil || !ValidStateShape(data, true, persisted.Ledger.Sealed != nil, persisted.Guard != nil, stateKeys) {
			return CaptureState{}, errors.New("invalid dictionary sync ledger shape")
		}
		entries, valid := ParseLedgerRecords(persisted.Ledger.Seq, persisted.Ledger.Head, persisted.Ledger.KeyID, persisted.Ledger.Lineage, persisted.Ledger.Replica.Writers, persisted.Ledger.Replica.Devices, persisted.Ledger.Replica.Entries)
		if !valid {
			return CaptureState{}, errors.New("invalid dictionary sync ledger")
		}
		replica.Entries = entries
		for _, tuple := range persisted.Ledger.Replica.Devices {
			if len(tuple) != 4 {
				return CaptureState{}, errors.New("invalid dictionary sync device")
			}
			var id string
			var info DeviceInfo
			if sjson.Unmarshal(tuple[0], &id) != nil || sjson.Unmarshal(tuple[1], &info.Ack) != nil || sjson.Unmarshal(tuple[2], &info.Seen) != nil || sjson.Unmarshal(tuple[3], &info.Retired) != nil || !ValidLowerHex(id, 32) || info.Ack > persisted.Ledger.Seq {
				return CaptureState{}, errors.New("invalid dictionary sync device")
			}
			replica.Devices[id] = info
		}
	}
	var guard *DeletionGuard
	if persisted.Guard != nil {
		guard = &DeletionGuard{Deletions: int(persisted.Guard.Deletions)}
	}
	dataKeys := make(map[string]DataKey, len(persisted.Keys))
	for _, encoded := range persisted.Keys {
		encodedJSON, _ := sjson.Marshal(encoded)
		key, valid := ParseStoredDataKey(encodedJSON)
		if !valid {
			return CaptureState{}, errors.New("invalid dictionary sync data key")
		}
		dataKeys[key.KeyID] = key
	}
	var epoch, seq uint64
	var head, keyID string
	var sealed bool
	if persisted.Ledger != nil {
		epoch, seq, head, keyID = persisted.Ledger.Epoch, persisted.Ledger.Seq, persisted.Ledger.Head, persisted.Ledger.KeyID
		sealed = persisted.Ledger.Sealed != nil
	}
	return CaptureState{Joined: applied != nil, Epoch: epoch, Seq: seq, Head: head, KeyID: keyID, Sealed: sealed, Replica: replica, Device: persisted.Device, Clock: Clock{Last: persisted.Clock}, Outbox: outbox, Applied: applied, Guard: guard, Unappliable: unappliable, Keys: dataKeys}, nil
}

func parseUnappliable(pairs [][]json.RawMessage) (map[WordKey]SharedVersion, bool) {
	result := make(map[WordKey]SharedVersion, len(pairs))
	for _, pair := range pairs {
		if len(pair) != 2 {
			return nil, false
		}
		var tuple []json.RawMessage
		if sjson.Unmarshal(pair[0], &tuple) != nil {
			return nil, false
		}
		key, ok := ParseWordKeyTuple(tuple)
		if !ok {
			return nil, false
		}
		var version []json.RawMessage
		if sjson.Unmarshal(pair[1], &version) != nil || len(version) != 2 {
			return nil, false
		}
		var hlc uint64
		var device string
		if sjson.Unmarshal(version[0], &hlc) != nil || sjson.Unmarshal(version[1], &device) != nil || !ValidHLC(hlc) || !ValidLowerHex(device, 32) {
			return nil, false
		}
		if _, exists := result[key]; exists {
			return nil, false
		}
		result[key] = SharedVersion{HLC: hlc, Device: device}
	}
	return result, true
}
