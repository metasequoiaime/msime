package sync

import "testing"

type publishRemoteFake struct {
	created bool
	path    string
	body    []byte
}

func (fake *publishRemoteFake) Create(path string, body []byte) (bool, error) {
	fake.path, fake.body = path, body
	return fake.created, nil
}

func TestPublishNextCreatesOneExclusiveEvent(t *testing.T) {
	key, _ := NewDataKey("0123456789abcdef0123456789abcdef", [32]byte{7})
	word := WordKey{Kind: "quick", Code: "q1", Word: "合成"}
	fake := &publishRemoteFake{created: true}
	result, err := PublishNext(fake, 2, 3, "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb", 2, map[WordKey]Pending{word: {Live: true, HLC: 1024}}, key, 12, make([]byte, nonceBytes))
	if err != nil || result.PublishedOps != 1 || result.NextSeq != 4 || fake.path != EventPath(2, 4) {
		t.Fatalf("result=%#v path=%s err=%v", result, fake.path, err)
	}
	if _, err := DecodeEvent(fake.body, 4, "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", &key); err != nil {
		t.Fatalf("published event did not decode: %v", err)
	}
}

func TestPublishNextReportsSequenceContentionWithoutMutation(t *testing.T) {
	key, _ := NewDataKey("0123456789abcdef0123456789abcdef", [32]byte{7})
	fake := &publishRemoteFake{}
	result, err := PublishNext(fake, 2, 3, "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb", 2, map[WordKey]Pending{{Kind: "quick", Code: "q1", Word: "合成"}: {Live: true, HLC: 1024}}, key, 12, make([]byte, nonceBytes))
	if err != nil || !result.Contended || result.NextSeq != 3 || result.PublishedEvents != 0 {
		t.Fatalf("result=%#v err=%v", result, err)
	}
}
