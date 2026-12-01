package sync

import "math"

const (
	CounterBits   = uint(10)
	SkewWarningMS = uint64(24 * 60 * 60 * 1000)
	maxHLCMillis  = MaxHLC >> CounterBits
)

// Clock 记录本机发出或见过的最大混合逻辑时间戳。
type Clock struct {
	Last uint64
}

// Tick 返回严格大于历史值且不早于本机物理时间的下一个 HLC。
func (clock *Clock) Tick(nowMS uint64) (uint64, bool) {
	physical := min(nowMS, maxHLCMillis) << CounterBits
	if clock.Last == math.MaxUint64 {
		return 0, false
	}
	next := clock.Last + 1
	if physical > next {
		next = physical
	}
	if !ValidHLC(next) {
		return 0, false
	}
	clock.Last = next
	return next, true
}

// Observe 接收远端时间戳，并返回它是否比本机时间快超过一天。
func (clock *Clock) Observe(remote, nowMS uint64) bool {
	if remote > clock.Last {
		clock.Last = remote
	}
	threshold := nowMS
	if threshold <= math.MaxUint64-SkewWarningMS {
		threshold += SkewWarningMS
	} else {
		threshold = math.MaxUint64
	}
	return remote>>CounterBits > threshold
}
