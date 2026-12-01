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
	until, waiting := BudgetWaitUntil(Schedule{LastError: "dictionary_sync_rate_limited", RetryAtMS: now + 10*WindowMS}, now, false)
	if !waiting || until != now+WindowMS {
		t.Fatalf("wait = %d, %v", until, waiting)
	}
}
