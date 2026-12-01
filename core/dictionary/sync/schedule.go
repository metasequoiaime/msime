package sync

import "slices"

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
		until = max(until, min(state.RetryAtMS, nowMS+WindowMS))
	}
	return until, until > nowMS
}
