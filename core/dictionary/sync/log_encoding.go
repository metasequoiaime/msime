package sync

import (
	"encoding/json"
	"fmt"

	"msime/core/base/sjson"
)

// EventAAD 返回 ops 事件的认证附加数据。
func EventAAD(seq uint64, previous string, at int64, keyID string) []byte {
	return []byte(fmt.Sprintf("%s-v%d-event\x00%d\x00%s\x00%d\x00%s", Format, FormatVersion, seq, previous, at, keyID))
}

// CheckpointAAD 返回检查点的认证附加数据。
func CheckpointAAD(header CheckpointHeader) []byte {
	return []byte(fmt.Sprintf("%s-v%d-checkpoint\x00%d\x00%d\x00%s\x00%d\x00%s\x00%s", Format, FormatVersion, header.Epoch, header.Seq, header.Head, header.Generation, header.Lineage, header.KeyID))
}

type EventBox struct {
	Format  string  `json:"format"`
	Version uint32  `json:"version"`
	Seq     uint64  `json:"seq"`
	Prev    string  `json:"prev"`
	At      int64   `json:"at"`
	Type    string  `json:"type"`
	KeyID   string  `json:"key_id,omitempty"`
	Box     string  `json:"box,omitempty"`
	Next    uint64  `json:"next_epoch,omitempty"`
	Upgrade *uint32 `json:"upgrade,omitempty"`
}

type CheckpointBox struct {
	Format     string `json:"format"`
	Version    uint32 `json:"version"`
	Epoch      uint64 `json:"epoch"`
	Seq        uint64 `json:"seq"`
	Head       string `json:"head"`
	Generation uint64 `json:"generation"`
	Lineage    string `json:"lineage"`
	KeyID      string `json:"key_id"`
	Box        string `json:"box"`
}

func EncodeEventBox(event EventBox) ([]byte, error) {
	if event.Type == "ops" {
		return sjson.Marshal(eventOpsBox{Format: event.Format, Version: event.Version, Seq: event.Seq, Prev: event.Prev, At: event.At, Type: event.Type, KeyID: event.KeyID, Box: event.Box})
	}
	return sjson.Marshal(eventSealBox{Format: event.Format, Version: event.Version, Seq: event.Seq, Prev: event.Prev, At: event.At, Type: event.Type, Next: event.Next, Upgrade: event.Upgrade})
}

type eventOpsBox struct {
	Format  string `json:"format"`
	Version uint32 `json:"version"`
	Seq     uint64 `json:"seq"`
	Prev    string `json:"prev"`
	At      int64  `json:"at"`
	Type    string `json:"type"`
	KeyID   string `json:"key_id"`
	Box     string `json:"box"`
}

type eventSealBox struct {
	Format  string  `json:"format"`
	Version uint32  `json:"version"`
	Seq     uint64  `json:"seq"`
	Prev    string  `json:"prev"`
	At      int64   `json:"at"`
	Type    string  `json:"type"`
	Next    uint64  `json:"next_epoch"`
	Upgrade *uint32 `json:"upgrade,omitempty"`
}

func EncodeCheckpointBox(checkpoint CheckpointBox) ([]byte, error) {
	return sjson.Marshal(checkpoint)
}

// EventBoxFromJSON validates the public event header and returns its box fields.
func EventBoxFromJSON(data []byte) (EventBox, bool) {
	var event EventBox
	if sjson.Unmarshal(data, &event) != nil || event.Format != Format || event.Version != FormatVersion || event.Prev == "" || event.Type == "" {
		return EventBox{}, false
	}
	if event.Type == "ops" {
		return event, event.KeyID != "" && event.Box != "" && ValidLowerHex(event.KeyID, 32)
	}
	if event.Type == "seal" {
		return event, event.Next > 0
	}
	return EventBox{}, false
}

func CheckpointBoxFromJSON(data []byte) (CheckpointBox, bool) {
	var checkpoint CheckpointBox
	if json.Unmarshal(data, &checkpoint) != nil || checkpoint.Format != Format || checkpoint.Version != FormatVersion || !ValidLowerHex(checkpoint.Head, 64) || !ValidLowerHex(checkpoint.Lineage, 32) || !ValidLowerHex(checkpoint.KeyID, 32) || checkpoint.Box == "" {
		return CheckpointBox{}, false
	}
	return checkpoint, true
}
