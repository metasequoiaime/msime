package sync

import "testing"

func TestEmptyStatusContainsStableSyncFields(t *testing.T) {
	status := EmptyStatus()
	for _, field := range []string{"device_id", "code", "approved", "joined", "words", "pending_upload", "pending_apply", "held_deletions", "clock_skew", "last_success_ms", "last_error", "budget_wait_until"} {
		if _, ok := status[field]; !ok {
			t.Fatalf("missing status field %q", field)
		}
	}
	if status["approved"] != false || status["joined"] != false || status["words"] != 0 {
		t.Fatalf("unexpected defaults: %#v", status)
	}
}
