package sync

import (
	"strings"
	"testing"
)

func TestSkipEventsWithoutKeyStopsAtSeal(t *testing.T) {
	first := []byte(`{"format":"msime-dictionary","version":1,"seq":1,"prev":"` + strings.Repeat("a", 64) + `","at":1759999999,"type":"ops","key_id":"` + strings.Repeat("b", 32) + `","box":"v1.synthetic"}`)
	seal, err := EncodeSealEvent(2, HashHex(first), 1760000000, 1)
	if err != nil {
		t.Fatal(err)
	}
	fake := pullRemoteFake{files: map[string][]byte{EventPath(0, 1): first, EventPath(0, 2): seal}}
	result, err := SkipEventsWithoutKey(fake, 0, 0, strings.Repeat("a", 64))
	if err != nil || !result.Sealed || result.NextSeq != 2 || result.Events != 2 {
		t.Fatalf("result=%#v err=%v", result, err)
	}
}

func TestSkipEventsWithoutKeyRejectsChangedChain(t *testing.T) {
	bad := []byte(`{"format":"msime-dictionary","version":1,"seq":1,"prev":"` + strings.Repeat("b", 64) + `","at":1,"type":"seal","next_epoch":1}`)
	fake := pullRemoteFake{files: map[string][]byte{EventPath(0, 1): bad}}
	if _, err := SkipEventsWithoutKey(fake, 0, 0, strings.Repeat("a", 64)); err != ErrEventChain {
		t.Fatalf("error=%v", err)
	}
}
