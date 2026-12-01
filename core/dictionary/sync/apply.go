package sync

import (
	"crypto/sha256"
	"encoding/hex"
	"strconv"
)

type LocalDictionary interface {
	Words() (map[WordKey]struct{}, error)
	Apply([]LocalChange) ([]LocalOutcome, error)
	Release()
}

type SharedVersion struct {
	HLC    uint64
	Device string
}

// PendingApply 生成当前共享有效值相对本机 applied 的批次。
func PendingApply(state CaptureState) []LocalChange {
	keys := make(map[WordKey]struct{}, len(state.Replica.Entries)+len(state.Outbox)+len(state.Applied))
	for key := range state.Replica.Entries {
		keys[key] = struct{}{}
	}
	for key := range state.Outbox {
		keys[key] = struct{}{}
	}
	for key := range state.Applied {
		keys[key] = struct{}{}
	}
	changes := make([]LocalChange, 0, len(keys))
	for key := range keys {
		live := effectiveLive(&state, key)
		_, applied := state.Applied[key]
		if live == applied {
			continue
		}
		hlc, device := effectiveVersion(&state, key)
		if failed, ok := state.Unappliable[key]; ok && failed == (SharedVersion{HLC: hlc, Device: device}) {
			continue
		}
		changes = append(changes, LocalChange{Key: key, Live: live, HLC: hlc, RequestID: requestID(key, live, hlc, device)})
	}
	return changes
}

// ApplyRemote 将共享有效值分批写入本机词库。Engine 拒绝的词条记住版本，版本改变后才重试。
func ApplyRemote(state *CaptureState, local LocalDictionary) (applied int, deferred bool, err error) {
	if !state.Joined {
		return 0, false, nil
	}
	if state.Applied == nil {
		state.Applied = make(map[WordKey]struct{})
	}
	if state.Unappliable == nil {
		state.Unappliable = make(map[WordKey]SharedVersion)
	}
	changes := PendingApply(*state)
	for start := 0; start < len(changes); start += 128 {
		end := start + 128
		if end > len(changes) {
			end = len(changes)
		}
		outcomes, applyErr := local.Apply(changes[start:end])
		if applyErr != nil {
			deferred = applyErr == LocalErrorBusy
			local.Release()
			return applied, deferred, applyErr
		}
		if len(outcomes) != end-start {
			local.Release()
			return applied, false, LocalErrorUnavailable
		}
		for index, outcome := range outcomes {
			change := changes[start+index]
			if outcome == LocalOutcomeApplied {
				if change.Live {
					state.Applied[change.Key] = struct{}{}
				} else {
					delete(state.Applied, change.Key)
				}
				delete(state.Unappliable, change.Key)
			} else {
				hlc, device := effectiveVersion(state, change.Key)
				state.Unappliable[change.Key] = SharedVersion{HLC: hlc, Device: device}
			}
			applied++
		}
	}
	local.Release()
	return applied, false, nil
}

func requestID(key WordKey, live bool, hlc uint64, device string) string {
	hash := sha256.New()
	for _, part := range []string{"msime-dictionary-v1-apply", key.Kind, key.Code, key.Word, map[bool]string{true: "add", false: "delete"}[live], formatUint(hlc), device} {
		hash.Write([]byte(part))
		hash.Write([]byte{0})
	}
	return "dsync-" + hex.EncodeToString(hash.Sum(nil)[:16])
}

func sharedVersion(state CaptureState, key WordKey) (uint64, string) {
	if record, ok := state.Replica.Entries[key]; ok {
		return record.HLC, record.Device
	}
	return 0, ""
}

func effectiveVersion(state *CaptureState, key WordKey) (uint64, string) {
	record, hasRecord := state.Replica.Entries[key]
	pending, hasPending := state.Outbox[key]
	if !hasRecord {
		if hasPending {
			return pending.HLC, state.Device
		}
		return 0, ""
	}
	if hasPending && PendingWins(record, pending, state.Device) {
		return pending.HLC, state.Device
	}
	return record.HLC, record.Device
}

func formatUint(value uint64) string { return strconv.FormatUint(value, 10) }
