package sync

import (
	"strings"
	"testing"
)

func TestRestartFromLocalBuildsNewReplicaAfterSeal(t *testing.T) {
	key, _ := NewDataKey(strings.Repeat("a", 32), [32]byte{1})
	first := []byte(`{"format":"msime-dictionary","version":1,"seq":1,"prev":"` + strings.Repeat("c", 64) + `","at":1,"type":"ops","key_id":"` + strings.Repeat("b", 32) + `","box":"v1.synthetic"}`)
	seal, _ := EncodeSealEvent(2, HashHex(first), 2, 1)
	fake := &rekeyRemoteTestStore{files: map[string][]byte{EventPath(0, 1): first, EventPath(0, 2): seal}}
	device := strings.Repeat("d", 32)
	state := CaptureState{Epoch: 0, Seq: 0, Head: strings.Repeat("c", 64), Device: device, Clock: Clock{}, Replica: Replica{Entries: map[WordKey]Record{}, Devices: map[string]DeviceInfo{}}}
	result, next, err := RestartFromLocal(fake, state, map[WordKey]struct{}{{Kind: "pinyin", Code: "ni'hao", Word: "你好"}: {}}, 1760000000000, key, 1, strings.Repeat("e", 32))
	if err != nil || result.Epoch != 1 || next.Epoch != 1 || len(next.Replica.Entries) != 1 {
		t.Fatalf("result=%#v next=%#v err=%v", result, next, err)
	}
}

type rekeyRemoteTestStore struct{ files map[string][]byte }

func (s *rekeyRemoteTestStore) Get(path string, _ int64) ([]byte, error) { return s.files[path], nil }
func (s *rekeyRemoteTestStore) Create(path string, body []byte) (bool, error) {
	if _, ok := s.files[path]; ok {
		return false, nil
	}
	s.files[path] = body
	return true, nil
}
func (s *rekeyRemoteTestStore) Mkcol(string) error { return nil }
