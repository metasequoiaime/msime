// Package sync 持有词库同步的无网络版本比较规则。
package sync

import (
	"encoding/json"

	"msime/core/base/sjson"
)

// HLC 的低 10 位是计数器，0 保留给没有时间戳的状态。
const (
	MinHLC uint64 = 1 << 10
	MaxHLC uint64 = (1 << 53) - 1
)

type Record struct {
	Live   bool
	HLC    uint64
	Device string
	Seq    uint64
}

type Pending struct {
	Live bool
	HLC  uint64
}

type pendingFile struct {
	_sjson sjson.DenyUnknownFields
	Live   bool   `json:"live"`
	HLC    uint64 `json:"hlc"`
}

// ParseOutbox 解析状态文件里的词条待发送对。
func ParseOutbox(pairs [][]json.RawMessage) (map[WordKey]Pending, bool) {
	outbox := make(map[WordKey]Pending, len(pairs))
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
		var pending pendingFile
		if sjson.Unmarshal(pair[1], &pending) != nil || !ValidHLC(pending.HLC) {
			return nil, false
		}
		outbox[key] = Pending{Live: pending.Live, HLC: pending.HLC}
	}
	return outbox, true
}

// ParseApplied 解析状态文件里的已应用词条集合。
func ParseApplied(tuples [][]json.RawMessage) (map[WordKey]struct{}, bool) {
	applied := make(map[WordKey]struct{}, len(tuples))
	for _, tuple := range tuples {
		key, ok := ParseWordKeyTuple(tuple)
		if !ok {
			return nil, false
		}
		applied[key] = struct{}{}
	}
	return applied, true
}

func ValidHLC(value uint64) bool {
	return value >= MinHLC && value <= MaxHLC
}

// PendingWins 与 Rust 的 (hlc, device, live) 全序保持一致。
func PendingWins(record Record, pending Pending, device string) bool {
	if pending.HLC != record.HLC {
		return pending.HLC > record.HLC
	}
	if device != record.Device {
		return device > record.Device
	}
	return pending.Live && !record.Live
}

// EffectiveLive 返回共享记录叠加本机待发送操作后的存在状态。
func EffectiveLive(record Record, hasRecord bool, pending Pending, hasPending bool, device string) bool {
	if !hasRecord {
		return hasPending && pending.Live
	}
	if hasPending && PendingWins(record, pending, device) {
		return pending.Live
	}
	return record.Live
}
