package sync

import "errors"

var (
	ErrEventChain      = errors.New("dictionary sync event chain mismatch")
	ErrEventMalformed  = errors.New("dictionary sync event is malformed")
	ErrEventMissingKey = errors.New("dictionary sync event key is unavailable")
)

type DecodedEvent struct {
	Header  EventHeader
	Payload Payload
	Sealed  bool
}

// DecodeEvent 校验事件在当前链上的位置，并在 ops 事件中验证 AAD 后解密 payload。
func DecodeEvent(data []byte, expectedSeq uint64, expectedPrevious string, key *DataKey) (DecodedEvent, error) {
	header, ok := ValidEventPosition(data, expectedSeq, expectedPrevious)
	if !ok {
		return DecodedEvent{}, ErrEventChain
	}
	if header.Type == "seal" {
		return DecodedEvent{Header: header, Sealed: true}, nil
	}
	if key == nil || key.KeyID != header.KeyID {
		return DecodedEvent{}, ErrEventMissingKey
	}
	box, ok := EventBoxFromJSON(data)
	if !ok {
		return DecodedEvent{}, ErrEventMalformed
	}
	plaintext, opened := key.Open(CryptoEvent, box.Box, EventAAD(header.Seq, header.Prev, header.At, header.KeyID))
	if !opened {
		return DecodedEvent{}, ErrEventMalformed
	}
	payload, ok := ParsePayload(plaintext)
	if !ok {
		return DecodedEvent{}, ErrEventMalformed
	}
	return DecodedEvent{Header: header, Payload: payload}, nil
}
