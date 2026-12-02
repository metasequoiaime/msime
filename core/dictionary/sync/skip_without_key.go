package sync

import (
	"encoding/json"
)

type SkipResult struct {
	NextSeq  uint64
	NextHead string
	Events   int
	Sealed   bool
}

// SkipEventsWithoutKey 只推进事件链和 seal 位置，不尝试解密 ops 事件。
func SkipEventsWithoutKey(remote EventRemote, epoch, seq uint64, head string) (SkipResult, error) {
	result := SkipResult{NextSeq: seq, NextHead: head}
	for {
		data, err := remote.Get(EventPath(epoch, result.NextSeq+1), MaxEventBytes)
		if err != nil {
			return result, err
		}
		if data == nil {
			return result, nil
		}
		var position struct {
			Prev string `json:"prev"`
		}
		if json.Unmarshal(data, &position) == nil && position.Prev != "" && position.Prev != result.NextHead {
			return result, ErrEventChain
		}
		if header, ok := ParseEventHeader(data); ok && IsSealForEpoch(header, epoch) {
			result.Sealed = true
		}
		result.NextSeq++
		result.NextHead = HashHex(data)
		result.Events++
		if result.Sealed {
			return result, nil
		}
	}
}
