package sync

import "testing"

func TestBudgetWaitUsesTotalAndAutomaticWindows(t *testing.T) {
	const now = uint64(2_000_000_000_000)
	requests := make([]uint64, ManualRequests)
	automatic := make([]uint64, AutomaticRequests)
	for i := range requests {
		requests[i] = now - 1000
	}
	for i := range automatic {
		automatic[i] = now - 1000
	}
	until, waiting := BudgetWaitUntil(Schedule{Requests: requests, AutomaticRequests: automatic}, now, true)
	if !waiting || until != now-1000+WindowMS {
		t.Fatalf("wait = %d, %v", until, waiting)
	}
}

func TestBudgetWaitClampsRateLimitRetry(t *testing.T) {
	const now = uint64(2_000_000_000_000)
	until, waiting := BudgetWaitUntil(Schedule{LastError: ErrorRateLimited, RetryAtMS: now + 10*WindowMS}, now, false)
	if !waiting || until != now+WindowMS {
		t.Fatalf("wait = %d, %v", until, waiting)
	}
}

func TestChargeOfAndScheduleReadyAtMatchRustScheduler(t *testing.T) {
	if ChargeOf(TriggerManual, true) != ChargeUser || ChargeOf(TriggerPeriodic, false) != ChargeUser || ChargeOf(TriggerPeriodic, true) != ChargeAutomatic {
		t.Fatal("trigger charge mapping differs")
	}
	now := uint64(2_000_000_000_000)
	state := Schedule{Requests: []uint64{now - 1000, now - 1000}, AutomaticRequests: []uint64{now - 1000}}
	if state.Remaining(now, ChargeUser) != 58 || state.Remaining(now, ChargeAutomatic) != 39 {
		t.Fatalf("remaining = %d/%d", state.Remaining(now, ChargeUser), state.Remaining(now, ChargeAutomatic))
	}
	if state.ReadyAt(now, ChargeUser) != now || state.ReadyAt(now, ChargeAutomatic) != now {
		t.Fatal("ready time delayed without a full-window budget")
	}
}

func TestRetryAtBoundedUsesErrorSpecificMaximum(t *testing.T) {
	const now = uint64(2_000_000_000_000)
	if got := (Schedule{LastError: "dictionary_sync_rate_limited", RetryAtMS: now + 10*WindowMS}).RetryAtBounded(now); got != now+WindowMS {
		t.Fatalf("rate limit retry = %d", got)
	}
	if got := (Schedule{LastError: "dictionary_sync_corrupt", RetryAtMS: now + 10*WindowMS}).RetryAtBounded(now); got != now+60*60*1000 {
		t.Fatalf("attention retry = %d", got)
	}
}

func TestRecordFailureUsesRustBackoffSequence(t *testing.T) {
	const now = uint64(2_000_000_000_000)
	var state Schedule
	if got := state.RecordFailure(now, ErrorUnavailable); got != now+60_000 || state.Failures != 1 {
		t.Fatalf("first retry = %d failures=%d", got, state.Failures)
	}
	if got := state.RecordFailure(now, ErrorUnavailable); got != now+120_000 || state.Failures != 2 {
		t.Fatalf("second retry = %d failures=%d", got, state.Failures)
	}
	if got := state.RecordFailure(now, ErrorRateLimited); got != now+WindowMS || state.Failures != 2 {
		t.Fatalf("rate limit retry = %d failures=%d", got, state.Failures)
	}
	if got := state.RecordFailure(now, ErrorCorrupt); got != now+60*60*1000 {
		t.Fatalf("attention retry = %d", got)
	}
}

func TestRecordApplyDeferredUsesBusyRetrySequence(t *testing.T) {
	const now = uint64(2_000_000_000_000)
	var state Schedule
	for _, want := range []uint64{5_000, 30_000, 120_000, 600_000, 600_000} {
		if got := state.RecordApplyDeferred(now); got != now+want {
			t.Fatalf("busy retry = %d, want %d", got, now+want)
		}
	}
	state.ClearApplyRetry()
	if state.BusyRetries != 0 || state.ApplyRetryAtMS != 0 {
		t.Fatalf("busy retry was not cleared: %#v", state)
	}
}

func TestPlanHonorsDebounceMaximumAndPullIntervals(t *testing.T) {
	now := uint64(2_000_000_000_000)
	state := Schedule{Requests: []uint64{}, LastChangeMS: now - MaxPushDelayMS, DirtySinceMS: now - MaxPushDelayMS, LastPullMS: now - PullIntervalMS}
	plan := state.Plan(TriggerPeriodic, now, true, true)
	if !plan.Network || !plan.Push {
		t.Fatalf("periodic plan = %#v", plan)
	}
	state.LastChangeMS = now - 10_000
	state.DirtySinceMS = now - 10_000
	if plan := state.Plan(TriggerLocalChange, now, true, true); plan.Network {
		t.Fatalf("debounced local change planned network: %#v", plan)
	}
	if plan := state.Plan(TriggerManual, now, false, true); !plan.Network || !plan.Push {
		t.Fatalf("manual plan = %#v", plan)
	}
}

func TestReconcileTimeClampsFutureStateWithoutResettingQuota(t *testing.T) {
	now := uint64(2_000_000_000_000)
	state := Schedule{Requests: []uint64{now + 10_000, now - WindowMS - 1}, AutomaticRequests: []uint64{now + 20_000}, LastChangeMS: now + 1, RetryAtMS: now + 10*WindowMS}
	state.ReconcileTime(now)
	if len(state.Requests) != 1 || state.Requests[0] != now || len(state.AutomaticRequests) != 1 || state.AutomaticRequests[0] != now {
		t.Fatalf("reconciled requests = %#v/%#v", state.Requests, state.AutomaticRequests)
	}
	if state.LastChangeMS != now || state.RetryAtMS != now+60*60*1000 {
		t.Fatalf("reconciled times = %#v", state)
	}
	state.RecordRequests(ChargeAutomatic, 2, now)
	if len(state.Requests) != 3 || len(state.AutomaticRequests) != 3 {
		t.Fatalf("recorded requests = %#v/%#v", state.Requests, state.AutomaticRequests)
	}
}

func TestRecordSuccessClearsNetworkFailureAndTracksPush(t *testing.T) {
	const now = uint64(2_000_000_000_000)
	state := Schedule{Failures: 3, RetryAtMS: now + 1000, LastError: ErrorUnavailable, DirtySinceMS: now - 10_000}
	state.RecordSuccess(now, true, true, false)
	if state.Failures != 0 || state.RetryAtMS != 0 || state.LastPullMS != now || state.LastSuccessMS != now || state.LastPushMS != now || state.DirtySinceMS != 0 || state.LastError != "" {
		t.Fatalf("success state = %#v", state)
	}
	state.RecordSuccess(now, false, false, true)
	if state.BusyRetries != 1 || state.ApplyRetryAtMS != now+5_000 {
		t.Fatalf("deferred state = %#v", state)
	}
}

func TestNextCheckCombinesPullPushBudgetAndApplyRetry(t *testing.T) {
	now := uint64(2_000_000_000_000)
	state := Schedule{LastPullMS: now, LastChangeMS: now, DirtySinceMS: now, ApplyRetryAtMS: now + 2_000}
	if got := state.NextCheckMS(now, true, true, true); got != 2_000 {
		t.Fatalf("next check = %d", got)
	}
	state.ApplyRetryAtMS = 0
	state.LastPullMS = now - PullIntervalMS
	if got := state.NextCheckMS(now, false, false, true); got != 1_000 {
		t.Fatalf("due next check = %d", got)
	}
}
