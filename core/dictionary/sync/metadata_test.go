package sync

import "testing"

func TestValidStateMetadata(t *testing.T) {
	if !ValidStateMetadata(1, "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa") {
		t.Fatal("valid metadata rejected")
	}
	for _, metadata := range []struct {
		format uint32
		device string
	}{{0, "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}, {1, "bad"}, {1, "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"}} {
		if ValidStateMetadata(metadata.format, metadata.device) {
			t.Fatalf("invalid metadata accepted: %#v", metadata)
		}
	}
}
