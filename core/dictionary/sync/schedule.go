package sync

import "slices"

const (
	WindowMS          uint64 = 30 * 60 * 1000
	AutomaticRequests uint64 = 40
	ManualRequests    uint64 = 60
	MinRunRequests    uint64 = 3
)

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

// BudgetWaitUntil mirrors the Rust scheduler's automatic-periodic budget calculation.
func BudgetWaitUntil(state Schedule, nowMS uint64, joined bool) (uint64, bool) {
	until := releasedAt(state.Requests, nowMS, ManualRequests-MinRunRequests)
	if joined {
		until = max(until, releasedAt(state.AutomaticRequests, nowMS, AutomaticRequests-MinRunRequests))
	}
	if state.LastError == "dictionary_sync_rate_limited" {
		until = max(until, min(state.RetryAtMS, nowMS+WindowMS))
	}
	return until, until > nowMS
}
