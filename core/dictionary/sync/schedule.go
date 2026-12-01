package sync

import "slices"

const attentionBackoffMS uint64 = 60 * 60 * 1000

var failureBackoffMS = [...]uint64{60_000, 120_000, 300_000, 600_000, 1_800_000, 3_600_000}
var busyRetryMS = [...]uint64{5_000, 30_000, 120_000, 600_000}

const (
	WindowMS          uint64 = 30 * 60 * 1000
	AutomaticRequests uint64 = 40
	ManualRequests    uint64 = 60
	MinRunRequests    uint64 = 3
)

type Trigger string

const (
	TriggerLocalChange Trigger = "local_change"
	TriggerOpened      Trigger = "opened"
	TriggerPeriodic    Trigger = "periodic"
	TriggerManual      Trigger = "manual"
)

type Charge uint8

const (
	ChargeAutomatic Charge = iota
	ChargeUser
)

func ChargeOf(trigger Trigger, joined bool) Charge {
	if trigger == TriggerManual || !joined {
		return ChargeUser
	}
	return ChargeAutomatic
}

type Schedule struct {
	Requests          []uint64
	AutomaticRequests []uint64
	RetryAtMS         uint64
	LastError         string
	Failures          uint32
	BusyRetries       uint32
	ApplyRetryAtMS    uint64
}

// RecordApplyDeferred 记录 Engine 忙并返回下一次本地应用重试时间。
func (state *Schedule) RecordApplyDeferred(nowMS uint64) uint64 {
	index := min(uint64(state.BusyRetries), uint64(len(busyRetryMS)-1))
	state.ApplyRetryAtMS = nowMS + busyRetryMS[index]
	state.BusyRetries++
	return state.ApplyRetryAtMS
}

func (state *Schedule) ClearApplyRetry() {
	state.BusyRetries = 0
	state.ApplyRetryAtMS = 0
}

// RecordFailure 记录失败并返回下一次自动重试时间。
func (state *Schedule) RecordFailure(nowMS uint64, errorCode string) uint64 {
	state.LastError = errorCode
	switch errorCode {
	case ErrorRateLimited:
		state.RetryAtMS = nowMS + WindowMS
	case ErrorUnavailable, ErrorTooLarge, ErrorStorage:
		index := min(uint64(state.Failures), uint64(len(failureBackoffMS)-1))
		state.RetryAtMS = nowMS + failureBackoffMS[index]
		state.Failures++
	default:
		state.RetryAtMS = nowMS + attentionBackoffMS
	}
	return state.RetryAtMS
}

// RetryAtBounded 将持久化的重试时间限制在当前错误允许的最大退避窗口内。
func (state Schedule) RetryAtBounded(nowMS uint64) uint64 {
	maxWait := attentionBackoffMS
	if state.LastError == ErrorRateLimited {
		maxWait = WindowMS
	}
	limit := nowMS + maxWait
	if limit < nowMS {
		limit = ^uint64(0)
	}
	return min(state.RetryAtMS, limit)
}

func releasedAt(requests []uint64, nowMS, allowed uint64) uint64 {
	active := make([]uint64, 0, len(requests))
	for _, at := range requests {
		at = min(at, nowMS)
		if nowMS-at < WindowMS {
			active = append(active, at)
		}
	}
	if uint64(len(active)) <= allowed {
		return nowMS
	}
	slices.Sort(active)
	return active[len(active)-int(allowed)-1] + WindowMS
}

func (state Schedule) Remaining(nowMS uint64, charge Charge) uint64 {
	total := ManualRequests - min(countActive(state.Requests, nowMS), ManualRequests)
	if charge == ChargeUser {
		return total
	}
	automatic := AutomaticRequests - min(countActive(state.AutomaticRequests, nowMS), AutomaticRequests)
	return min(total, automatic)
}

func countActive(requests []uint64, nowMS uint64) uint64 {
	var count uint64
	for _, at := range requests {
		if at > nowMS || nowMS-at < WindowMS {
			count++
		}
	}
	return count
}

func (state Schedule) ReadyAt(nowMS uint64, charge Charge) uint64 {
	total := releasedAt(state.Requests, nowMS, ManualRequests-MinRunRequests)
	if charge == ChargeUser {
		return total
	}
	return max(total, releasedAt(state.AutomaticRequests, nowMS, AutomaticRequests-MinRunRequests))
}

// BudgetWaitUntil mirrors the Rust scheduler's automatic-periodic budget calculation.
func BudgetWaitUntil(state Schedule, nowMS uint64, joined bool) (uint64, bool) {
	until := state.ReadyAt(nowMS, ChargeOf(TriggerPeriodic, joined))
	if state.LastError == "dictionary_sync_rate_limited" {
		until = max(until, state.RetryAtBounded(nowMS))
	}
	return until, until > nowMS
}
