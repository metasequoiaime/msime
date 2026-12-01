package sync

import "errors"

const (
	MaxEventBytes      int64 = 512 * 1024
	MaxCheckpointBytes int64 = 32 * 1024 * 1024
)

type EventRemote interface {
	Get(path string, limit int64) ([]byte, error)
}

type PullResult struct {
	NextSeq  uint64
	NextHead string
	Events   int
	Sealed   bool
}

var ErrEventUnavailable = errors.New("dictionary sync event is unavailable")

// PullEvents 从当前链头顺序读取事件，校验链位置和加密 payload，并把操作合并进 Replica。
func PullEvents(remote EventRemote, epoch, seq uint64, head string, keys map[string]*DataKey, replica *Replica) (PullResult, error) {
	result := PullResult{NextSeq: seq, NextHead: head}
	for {
		data, err := remote.Get(EventPath(epoch, result.NextSeq+1), MaxEventBytes)
		if err != nil {
			return result, err
		}
		if data == nil {
			return result, nil
		}
		header, ok := ParseEventHeader(data)
		if !ok {
			return result, ErrEventMalformed
		}
		var key *DataKey
		if header.Type == "ops" {
			key = keys[header.KeyID]
		}
		decoded, err := DecodeEvent(data, result.NextSeq+1, result.NextHead, key)
		if err != nil {
			return result, err
		}
		if decoded.Sealed {
			result.Sealed = true
			result.NextSeq = header.Seq
			result.NextHead = HashHex(data)
			return result, nil
		}
		for _, op := range decoded.Payload.Ops {
			replica.Merge(op, decoded.Payload.Device, header.Seq)
		}
		replica.Saw(decoded.Payload.Device, header.Seq, header.At, decoded.Payload.Ack)
		for _, device := range decoded.Payload.Retire {
			replica.Retire(device)
		}
		result.NextSeq = header.Seq
		result.NextHead = HashHex(data)
		result.Events++
	}
}
