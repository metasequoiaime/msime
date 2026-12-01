package sync

import "slices"

const attentionBackoffMS uint64 = 60 * 60 * 1000

const (
	PushDebounceMS    uint64 = 60 * 1000
	MinPushIntervalMS uint64 = 5 * 60 * 1000
	MaxPushDelayMS    uint64 = 10 * 60 * 1000
	PullIntervalMS    uint64 = 30 * 60 * 1000
	OpenPullMinMS     uint64 = 60 * 1000
)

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
	LastChangeMS      uint64
	DirtySinceMS      uint64
	LastPushMS        uint64
	LastPullMS        uint64
	LastSuccessMS     uint64
}

// ReconcileTime 处理系统时间回拨，同时保留已消耗的请求额度。
func (state *Schedule) ReconcileTime(nowMS uint64) {
	for index := range state.Requests {
		if state.Requests[index] > nowMS {
			state.Requests[index] = nowMS
		}
	}
	for index := range state.AutomaticRequests {
		if state.AutomaticRequests[index] > nowMS {
			state.AutomaticRequests[index] = nowMS
		}
	}
	state.Requests = retainRecent(state.Requests, nowMS)
	state.AutomaticRequests = retainRecent(state.AutomaticRequests, nowMS)
	for _, value := range []*uint64{&state.LastChangeMS, &state.DirtySinceMS, &state.LastPushMS, &state.LastPullMS} {
		if *value > nowMS {
			*value = nowMS
		}
	}
	state.RetryAtMS = state.RetryAtBounded(nowMS)
}

func retainRecent(values []uint64, nowMS uint64) []uint64 {
	kept := values[:0]
	for _, value := range values {
		if nowMS-value < WindowMS {
			kept = append(kept, value)
		}
	}
	return kept
}

func (state *Schedule) RecordRequests(charge Charge, count uint64, nowMS uint64) {
	for range count {
		state.Requests = append(state.Requests, nowMS)
		if charge == ChargeAutomatic {
			state.AutomaticRequests = append(state.AutomaticRequests, nowMS)
		}
	}
}

type Plan struct {
	Network bool
	Push    bool
}

// NextCheckMS 返回宿主下一次应调用同步的延迟毫秒数。
func (state Schedule) NextCheckMS(nowMS uint64, outbox, deferred, joined bool) uint64 {
	charge := ChargeOf(TriggerPeriodic, joined)
	due := max(state.LastPullMS+PullIntervalMS, state.RetryAtMS)
	if push, ok := state.PushDue(outbox); ok {
		due = min(due, max(push, state.RetryAtMS))
	}
	due = max(due, state.ReadyAt(nowMS, charge))
	if deferred {
		due = min(due, state.ApplyRetryAtMS)
	}
	if due <= nowMS {
		return 1_000
	}
	return max(due-nowMS, uint64(1_000))
}

func (state Schedule) PushDue(outbox bool) (uint64, bool) {
	if !outbox {
		return 0, false
	}
	settled := state.LastChangeMS + PushDebounceMS
	if state.DirtySinceMS > 0 {
		settled = min(settled, state.DirtySinceMS+MaxPushDelayMS)
	}
	due := max(settled, state.LastPushMS+MinPushIntervalMS)
	return due, true
}

func (state Schedule) Plan(trigger Trigger, nowMS uint64, outbox, joined bool) Plan {
	charge := ChargeOf(trigger, joined)
	if trigger == TriggerManual {
		return Plan{Network: state.Remaining(nowMS, ChargeUser) > 0, Push: true}
	}
	if nowMS < state.RetryAtMS || state.Remaining(nowMS, charge) < MinRunRequests {
		return Plan{}
	}
	due, hasPush := state.PushDue(outbox)
	push := hasPush && due <= nowMS
	pull := false
	switch trigger {
	case TriggerOpened:
		pull = nowMS >= state.LastPullMS+OpenPullMinMS
	case TriggerPeriodic:
		pull = nowMS >= state.LastPullMS+PullIntervalMS
	}
	return Plan{Network: push || pull, Push: push || (pull && !joined)}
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

// RecordSuccess 记录一次同步完成或本地应用延迟后的状态变化。
func (state *Schedule) RecordSuccess(nowMS uint64, network, published, deferred bool) {
	if network {
		state.Failures = 0
		state.RetryAtMS = 0
		state.LastPullMS = nowMS
		state.LastSuccessMS = nowMS
		state.LastError = ""
		if published {
			state.LastPushMS = nowMS
			state.DirtySinceMS = 0
		}
	}
	if deferred {
		state.RecordApplyDeferred(nowMS)
	} else {
		state.ClearApplyRetry()
	}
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
