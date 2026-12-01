package sync

import "testing"

func TestSyncPathsMatchRustLayout(t *testing.T) {
	if got := EpochDir(7); got != "msime-dictionary/v1/epoch-000007/" {
		t.Fatalf("epoch dir = %q", got)
	}
	if got := EventPath(7, 12); got != "msime-dictionary/v1/epoch-000007/e-000000000012.json" {
		t.Fatalf("event path = %q", got)
	}
	if got := CheckpointPath(7); got != "msime-dictionary/v1/epoch-000007/checkpoint.json" {
		t.Fatalf("checkpoint path = %q", got)
	}
}

func TestSyncPathNameParsersRequireFixedDigits(t *testing.T) {
	if epoch, ok := ParseEpochName("epoch-000007"); !ok || epoch != 7 {
		t.Fatalf("epoch = %d, ok = %v", epoch, ok)
	}
	if seq, ok := ParseEventName("e-000000000012.json"); !ok || seq != 12 {
		t.Fatalf("seq = %d, ok = %v", seq, ok)
	}
	for _, name := range []string{"epoch-7", "epoch-00000x", "e-12.json", "e-000000000012.txt"} {
		if _, ok := ParseEpochName(name); ok {
			t.Fatalf("invalid epoch accepted: %q", name)
		}
		if _, ok := ParseEventName(name); ok {
			t.Fatalf("invalid event accepted as event: %q", name)
		}
	}
}
