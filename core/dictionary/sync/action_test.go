package sync

import "testing"

func TestValidActionAcceptsSupportedOperations(t *testing.T) {
	for _, raw := range []string{
		`{"operation":"probe","url":"https://dav.example.test","username":"synthetic","password":"secret","trust_remote":true}`,
		`{"operation":"run","trigger":"periodic","confirm_deletions":true}`,
		`{"operation":"approve","device_id":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}`,
		`{"operation":"status"}`,
	} {
		if action, ok := ValidAction([]byte(raw)); !ok || action.Operation == "" {
			t.Fatalf("action rejected: %s", raw)
		}
	}
}

func TestValidActionRejectsUnsupportedOperationsAndFields(t *testing.T) {
	for _, raw := range []string{
		`{"operation":"run","trigger":"later"}`,
		`{"operation":"approve","device_id":"bad"}`,
		`{"operation":"future"}`,
		`{"operation":"status","extra":true}`,
	} {
		if _, ok := ValidAction([]byte(raw)); ok {
			t.Fatalf("invalid action accepted: %s", raw)
		}
	}
}
