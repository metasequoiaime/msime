package sync

import (
	"strings"
	"testing"
)

type rekeyRemoteFake struct {
	files map[string][]byte
	dirs  []string
}

func (fake *rekeyRemoteFake) Get(path string, _ int64) ([]byte, error) { return fake.files[path], nil }
func (fake *rekeyRemoteFake) Create(path string, body []byte) (bool, error) {
	if _, exists := fake.files[path]; exists {
		return false, nil
	}
	fake.files[path] = body
	return true, nil
}
func (fake *rekeyRemoteFake) Mkcol(path string) error {
	fake.dirs = append(fake.dirs, path)
	return nil
}

func TestSealAndWriteCheckpointCreatesNextEpoch(t *testing.T) {
	oldKey, _ := NewDataKey(strings.Repeat("a", 32), [32]byte{1})
	newKey, _ := NewDataKey(strings.Repeat("b", 32), [32]byte{2})
	device := strings.Repeat("d", 32)
	state := CaptureState{Epoch: 2, Seq: 7, Head: strings.Repeat("c", 64), Device: device, Replica: Replica{Entries: map[WordKey]Record{{Kind: "pinyin", Code: "ni'hao", Word: "你好"}: {Live: true, HLC: 1024, Device: device, Seq: 7}}}}
	fake := &rekeyRemoteFake{files: map[string][]byte{}}
	result, err := SealAndWriteCheckpoint(fake, state, newKey, 3, strings.Repeat("e", 32), 1760000000, []byte(strings.Repeat("s", 16)), []byte(strings.Repeat("n", 24)))
	if err != nil {
		t.Fatal(err)
	}
	if result.Epoch != 3 || result.Seq != 8 || fake.files[EventPath(2, 8)] == nil || fake.files[CheckpointPath(3)] == nil || len(fake.dirs) != 1 {
		t.Fatalf("result=%#v files=%v dirs=%v", result, len(fake.files), fake.dirs)
	}
	header, ok := ParseCheckpointHeader(fake.files[CheckpointPath(3)])
	if !ok || header.KeyID != newKey.KeyID || header.Seq != result.Seq || header.Head != result.Head {
		t.Fatalf("checkpoint header=%#v ok=%v", header, ok)
	}
	_ = oldKey
}

func TestSealAndWriteCheckpointReportsSequenceContention(t *testing.T) {
	key, _ := NewDataKey(strings.Repeat("a", 32), [32]byte{1})
	state := CaptureState{Epoch: 0, Seq: 0, Head: strings.Repeat("c", 64)}
	fake := &rekeyRemoteFake{files: map[string][]byte{EventPath(0, 1): []byte("other")}}
	if _, err := SealAndWriteCheckpoint(fake, state, key, 1, strings.Repeat("e", 32), 1760000000, []byte(strings.Repeat("s", 16)), []byte(strings.Repeat("n", 24))); err != ErrRekeyContended {
		t.Fatalf("error=%v", err)
	}
}
