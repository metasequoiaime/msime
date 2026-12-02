package sync

import (
	"crypto/rand"
	"encoding/hex"
	"sort"
)

// RestartFromLocal 沿旧 epoch 推进到 seal，并以本机词库重建新 epoch 检查点。
func RestartFromLocal(remote RekeyRemote, state CaptureState, words map[WordKey]struct{}, nowMS int64, key DataKey, generation uint64, lineage string) (RekeyResult, CaptureState, error) {
	skipped, err := SkipEventsWithoutKey(remote, state.Epoch, state.Seq, state.Head)
	if err != nil || !skipped.Sealed {
		return RekeyResult{}, state, ErrEventUnavailable
	}
	result := state
	result.Seq, result.Head, result.Sealed = skipped.NextSeq, skipped.NextHead, true
	result.Replica = Replica{Entries: map[WordKey]Record{}, Devices: map[string]DeviceInfo{}}
	result.Outbox = map[WordKey]Pending{}
	result.Applied = make(map[WordKey]struct{}, len(words))
	result.Unappliable = map[WordKey]SharedVersion{}
	keys := make([]WordKey, 0, len(words))
	for key := range words {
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
	for _, word := range keys {
		hlc, ok := result.Clock.Tick(uint64(nowMS))
		if !ok {
			return RekeyResult{}, state, ErrCheckpointInvalid
		}
		result.Replica.Entries[word] = Record{Live: true, HLC: hlc, Device: result.Device, Seq: 0}
		result.Applied[word] = struct{}{}
	}
	sealNonce, checkpointNonce := make([]byte, 16), make([]byte, 24)
	if _, err := rand.Read(sealNonce); err != nil {
		return RekeyResult{}, state, err
	}
	if _, err := rand.Read(checkpointNonce); err != nil {
		return RekeyResult{}, state, err
	}
	rekeyed, err := SealAndWriteCheckpoint(remote, result, key, generation, lineage, nowMS/1000, sealNonce, checkpointNonce)
	if err != nil {
		return RekeyResult{}, state, err
	}
	result.Epoch, result.Seq, result.Head = rekeyed.Epoch, rekeyed.Seq, rekeyed.Head
	result.KeyID, result.Sealed = key.KeyID, false
	return rekeyed, result, nil
}

func NewLineage() (string, error) {
	bytes := make([]byte, 16)
	if _, err := rand.Read(bytes); err != nil {
		return "", err
	}
	return hex.EncodeToString(bytes), nil
}
