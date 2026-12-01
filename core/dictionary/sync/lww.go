// Package sync 持有词库同步的无网络版本比较规则。
package sync

// HLC 的低 10 位是计数器，0 保留给没有时间戳的状态。
const (
	MinHLC uint64 = 1 << 10
	MaxHLC uint64 = (1 << 53) - 1
)

type Record struct {
	Live   bool
	HLC    uint64
	Device string
}

type Pending struct {
	Live bool
	HLC  uint64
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
