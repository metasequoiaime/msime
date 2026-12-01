package sync

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
)

func HashHex(data []byte) string {
	digest := sha256.Sum256(data)
	return hex.EncodeToString(digest[:])
}

const (
	Format        = "msime-dictionary"
	FormatVersion = uint32(1)
)

// ValidLowerHex 校验同步格式中固定长度的小写十六进制字段。
func ValidLowerHex(value string, length int) bool {
	if len(value) != length {
		return false
	}
	for _, char := range value {
		if !((char >= '0' && char <= '9') || (char >= 'a' && char <= 'f')) {
			return false
		}
	}
	return true
}

type CheckpointHeader struct {
	Epoch      uint64
	Seq        uint64
	Head       string
	Generation uint64
	Lineage    string
	KeyID      string
}

type checkpointFile struct {
	Format     *string `json:"format"`
	Version    *uint32 `json:"version"`
	Epoch      *uint64 `json:"epoch"`
	Seq        *uint64 `json:"seq"`
	Head       *string `json:"head"`
	Generation *uint64 `json:"generation"`
	Lineage    *string `json:"lineage"`
	KeyID      *string `json:"key_id"`
	Sealed     *string `json:"box"`
}

var checkpointFields = map[string]struct{}{
	"format": {}, "version": {}, "epoch": {}, "seq": {}, "head": {},
	"generation": {}, "lineage": {}, "key_id": {}, "box": {},
}

// ParseCheckpointHeader 只解析检查点的明文头部，不解密 box。
func ParseCheckpointHeader(data []byte) (CheckpointHeader, bool) {
	var raw map[string]json.RawMessage
	if json.Unmarshal(data, &raw) != nil || len(raw) != len(checkpointFields) {
		return CheckpointHeader{}, false
	}
	for field := range raw {
		if _, ok := checkpointFields[field]; !ok {
			return CheckpointHeader{}, false
		}
	}
	var file checkpointFile
	if json.Unmarshal(data, &file) != nil || file.Format == nil || file.Version == nil || file.Epoch == nil || file.Seq == nil || file.Head == nil || file.Generation == nil || file.Lineage == nil || file.KeyID == nil || file.Sealed == nil || *file.Format != Format || *file.Version != FormatVersion {
		return CheckpointHeader{}, false
	}
	if !ValidLowerHex(*file.Head, 64) || !ValidLowerHex(*file.Lineage, 32) || !ValidLowerHex(*file.KeyID, 32) {
		return CheckpointHeader{}, false
	}
	return CheckpointHeader{
		Epoch: *file.Epoch, Seq: *file.Seq, Head: *file.Head,
		Generation: *file.Generation, Lineage: *file.Lineage, KeyID: *file.KeyID,
	}, true
}

type EventHeader struct {
	Format    string
	Version   uint32
	Seq       uint64
	Prev      string
	At        int64
	Type      string
	KeyID     string
	NextEpoch uint64
	Upgrade   *uint32
}

// ParseEventHeader 解析事件的非加密部分。未知字段按 Rust 的 EventFile 规则忽略。
func ParseEventHeader(data []byte) (EventHeader, bool) {
	var raw struct {
		Format    *string         `json:"format"`
		Version   *uint32         `json:"version"`
		Seq       *uint64         `json:"seq"`
		Prev      *string         `json:"prev"`
		At        *int64          `json:"at"`
		Type      *string         `json:"type"`
		KeyID     *string         `json:"key_id"`
		Sealed    *string         `json:"box"`
		NextEpoch *uint64         `json:"next_epoch"`
		Upgrade   json.RawMessage `json:"upgrade"`
	}
	if json.Unmarshal(data, &raw) != nil || raw.Format == nil || raw.Version == nil || raw.Seq == nil || raw.Prev == nil || raw.At == nil || raw.Type == nil {
		return EventHeader{}, false
	}
	if *raw.Format != Format || *raw.Version != FormatVersion {
		return EventHeader{}, false
	}
	header := EventHeader{Format: *raw.Format, Version: *raw.Version, Seq: *raw.Seq, Prev: *raw.Prev, At: *raw.At, Type: *raw.Type}
	switch *raw.Type {
	case "ops":
		if raw.KeyID == nil || raw.Sealed == nil {
			return EventHeader{}, false
		}
		header.KeyID, header.Upgrade = *raw.KeyID, nil
	case "seal":
		if raw.NextEpoch == nil {
			return EventHeader{}, false
		}
		header.NextEpoch = *raw.NextEpoch
		if len(raw.Upgrade) != 0 && string(raw.Upgrade) != "null" {
			var upgrade uint32
			if json.Unmarshal(raw.Upgrade, &upgrade) != nil {
				return EventHeader{}, false
			}
			header.Upgrade = &upgrade
		}
	default:
		return EventHeader{}, false
	}
	return header, true
}

func ValidEventPosition(data []byte, expectedSeq uint64, expectedPrev string) (EventHeader, bool) {
	header, ok := ParseEventHeader(data)
	if !ok || header.Seq != expectedSeq || header.Prev != expectedPrev {
		return EventHeader{}, false
	}
	return header, true
}

func IsSealForEpoch(header EventHeader, epoch uint64) bool {
	return header.Type == "seal" && header.NextEpoch == epoch+1
}

func ValidCheckpointPosition(data []byte, expectedEpoch uint64) (CheckpointHeader, bool) {
	header, ok := ParseCheckpointHeader(data)
	if !ok || header.Epoch != expectedEpoch {
		return CheckpointHeader{}, false
	}
	return header, true
}
