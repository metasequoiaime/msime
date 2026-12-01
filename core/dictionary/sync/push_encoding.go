package sync

import (
	"errors"

	"msime/core/base/sjson"
)

const MaxPayloadBytes = 256 * 1024

type EventDraft struct {
	Device string
	Ack    uint64
	Ops    []Op
	Retire []string
}

func EncodeOpsEvent(epoch, seq uint64, previous string, at int64, key DataKey, draft EventDraft, nonce []byte) ([]byte, error) {
	if !ValidLowerHex(previous, 64) || !ValidLowerHex(draft.Device, 32) || key.KeyID == "" || seq == 0 {
		return nil, errors.New("invalid dictionary sync event draft")
	}
	if len(draft.Ops) > MaxOpsPerEvent || len(draft.Retire) > MaxRetirePerEvent {
		return nil, errors.New("dictionary sync event draft is too large")
	}
	payload := eventPayload{Device: draft.Device, Ack: min(draft.Ack, seq-1), Ops: make([][]any, 0, len(draft.Ops)), Retire: draft.Retire}
	for _, op := range draft.Ops {
		if !ValidWordKey(op.Key) || !ValidHLC(op.HLC) {
			return nil, errors.New("invalid dictionary sync operation")
		}
		payload.Ops = append(payload.Ops, []any{op.Key.Kind, op.Key.Code, op.Key.Word, op.HLC, op.Live})
	}
	plaintext, err := sjson.Marshal(payload)
	if err != nil || len(plaintext) > MaxPayloadBytes {
		return nil, errors.New("dictionary sync payload is too large")
	}
	sealed, err := key.Seal(CryptoEvent, plaintext, EventAAD(seq, previous, at, key.KeyID), nonce)
	if err != nil {
		return nil, err
	}
	return EncodeEventBox(EventBox{Format: Format, Version: FormatVersion, Seq: seq, Prev: previous, At: at, Type: "ops", KeyID: key.KeyID, Box: sealed})
}

func EncodeSealEvent(seq uint64, previous string, at int64, nextEpoch uint64) ([]byte, error) {
	if seq == 0 || nextEpoch == 0 || !ValidLowerHex(previous, 64) {
		return nil, errors.New("invalid dictionary sync seal")
	}
	return EncodeEventBox(EventBox{Format: Format, Version: FormatVersion, Seq: seq, Prev: previous, At: at, Type: "seal", Next: nextEpoch})
}

type eventPayload struct {
	Device string   `json:"device"`
	Ack    uint64   `json:"ack"`
	Ops    [][]any  `json:"ops"`
	Retire []string `json:"retire,omitempty"`
}
