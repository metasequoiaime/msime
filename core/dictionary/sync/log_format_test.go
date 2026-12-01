package sync

import (
	"strings"
	"testing"
)

func TestValidLowerHex(t *testing.T) {
	if !ValidLowerHex("0123abcd", 8) {
		t.Fatal("valid lowercase hex rejected")
	}
	for _, value := range []string{"0123ABCD", "0123-abc", "0123abc", "0123abcde"} {
		if ValidLowerHex(value, 8) {
			t.Fatalf("invalid lowercase hex accepted: %q", value)
		}
	}
}

func TestParseCheckpointHeader(t *testing.T) {
	data := []byte(`{"format":"msime-dictionary","version":1,"epoch":2,"seq":7,"head":"` + strings.Repeat("a", 64) + `","generation":3,"lineage":"` + strings.Repeat("b", 32) + `","key_id":"` + strings.Repeat("c", 32) + `","box":"sealed"}`)
	header, ok := ParseCheckpointHeader(data)
	if !ok || header.Epoch != 2 || header.Seq != 7 || header.Generation != 3 {
		t.Fatalf("header = %#v, ok = %v", header, ok)
	}
	for _, invalid := range []string{
		string(data[:len(data)-1]) + `,"extra":true}`,
		`{"format":"msime-dictionary","version":2}`,
	} {
		if _, ok := ParseCheckpointHeader([]byte(invalid)); ok {
			t.Fatalf("invalid checkpoint accepted: %s", invalid)
		}
	}
}

func TestParseEventHeader(t *testing.T) {
	ops, ok := ParseEventHeader([]byte(`{"format":"msime-dictionary","version":1,"seq":4,"prev":"head","at":123,"type":"ops","key_id":"` + strings.Repeat("d", 32) + `","box":"sealed"}`))
	if !ok || ops.Type != "ops" || ops.Seq != 4 || ops.KeyID == "" {
		t.Fatalf("ops = %#v, ok = %v", ops, ok)
	}
	seal, ok := ParseEventHeader([]byte(`{"format":"msime-dictionary","version":1,"seq":5,"prev":"head","at":124,"type":"seal","next_epoch":2,"upgrade":9,"ignored":true}`))
	if !ok || seal.Type != "seal" || seal.NextEpoch != 2 || seal.Upgrade == nil || *seal.Upgrade != 9 {
		t.Fatalf("seal = %#v, ok = %v", seal, ok)
	}
	for _, invalid := range []string{
		`{"format":"msime-dictionary","version":1,"seq":4,"prev":"head","at":123,"type":"ops"}`,
		`{"format":"msime-dictionary","version":1,"seq":4,"prev":"head","at":123,"type":"unknown"}`,
	} {
		if _, ok := ParseEventHeader([]byte(invalid)); ok {
			t.Fatalf("invalid event accepted: %s", invalid)
		}
	}
}

func TestValidEventPositionAndSealEpoch(t *testing.T) {
	data := []byte(`{"format":"msime-dictionary","version":1,"seq":4,"prev":"head","at":123,"type":"seal","next_epoch":2}`)
	header, ok := ValidEventPosition(data, 4, "head")
	if !ok || !IsSealForEpoch(header, 1) {
		t.Fatalf("header = %#v, ok = %v", header, ok)
	}
	if _, ok := ValidEventPosition(data, 5, "head"); ok {
		t.Fatal("wrong sequence accepted")
	}
	if IsSealForEpoch(header, 2) {
		t.Fatal("wrong seal epoch accepted")
	}
}

func TestValidCheckpointPositionChecksDirectoryEpoch(t *testing.T) {
	data := []byte(`{"format":"msime-dictionary","version":1,"epoch":2,"seq":7,"head":"` + strings.Repeat("a", 64) + `","generation":3,"lineage":"` + strings.Repeat("b", 32) + `","key_id":"` + strings.Repeat("c", 32) + `","box":"sealed"}`)
	if header, ok := ValidCheckpointPosition(data, 2); !ok || header.Seq != 7 {
		t.Fatalf("checkpoint = %#v, ok = %v", header, ok)
	}
	if _, ok := ValidCheckpointPosition(data, 3); ok {
		t.Fatal("checkpoint from another epoch accepted")
	}
}

func TestHashHexMatchesChainDigest(t *testing.T) {
	if got := HashHex([]byte("synthetic-event")); got != "e3550fa5b10d8ff9e500abbf9d3ec1340a04a712664989146f2edc777c103e18" {
		t.Fatalf("hash = %q", got)
	}
}
