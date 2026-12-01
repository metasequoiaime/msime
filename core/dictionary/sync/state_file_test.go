package sync

import "testing"

func TestParseStoredStateAcceptsStateEnvelope(t *testing.T) {
	stored, err := ParseStoredState([]byte(`{"relay":"https://dav.example.test","space":"space-1","state":{"format":1}}`))
	if err != nil || stored.Relay != "https://dav.example.test" || string(stored.State) != `{"format":1}` {
		t.Fatalf("stored=%#v err=%v", stored, err)
	}
}

func TestParseStoredStateRejectsEmptyAndOversizedData(t *testing.T) {
	if _, err := ParseStoredState(nil); err == nil {
		t.Fatal("empty state was accepted")
	}
	if _, err := ParseStoredState(make([]byte, MaxStateFileBytes+1)); err == nil {
		t.Fatal("oversized state was accepted")
	}
	if _, err := ParseStoredState([]byte(`{"relay":"x","space":"y","state":null}`)); err == nil {
		t.Fatal("null state was accepted")
	}
}
