package svc

import (
	"io"
	"testing"
	"time"

	dictionarysync "msime/core/dictionary/sync"
)

type dictionarySyncEngineFake struct {
	entries  []PersonalDictionaryEntry
	edit     *PersonalDictionaryEntry
	previous *PersonalDictionaryEntry
	calls    int
}

func (fake *dictionarySyncEngineFake) UserDictionaryList(_, _, _, _ string, offset, limit uint32) ([]PersonalDictionaryEntry, bool, error) {
	if offset >= uint32(len(fake.entries)) {
		return nil, false, nil
	}
	end := offset + limit
	if end > uint32(len(fake.entries)) {
		end = uint32(len(fake.entries))
	}
	return fake.entries[offset:end], end < uint32(len(fake.entries)), nil
}
func (fake *dictionarySyncEngineFake) UserDictionaryEdit(_, _, _, _ string, previous, replacement *PersonalDictionaryEntry, _ string) error {
	fake.calls++
	fake.previous = previous
	fake.edit = replacement
	return nil
}
func (fake *dictionarySyncEngineFake) UserDictionaryReset(_, _, _, _ string) error { return nil }

func TestDictionarySyncLocalAdaptsEngineWordsAndEdits(t *testing.T) {
	fake := &dictionarySyncEngineFake{entries: []PersonalDictionaryEntry{{Kind: "pinyin", Key: "ni'hao", Value: "你好", Weight: 17}}}
	lease := func(string, string, time.Duration) (io.Closer, error) { return io.NopCloser(nil), nil }
	local := newDictionarySyncLocal(dictionaryHostOptions{}, fake, lease)
	words, err := local.words()
	if err != nil || len(words) != 1 {
		t.Fatalf("words = %#v, err=%v", words, err)
	}
	key := dictionarysync.WordKey{Kind: "pinyin", Code: "ni'hao", Word: "你好"}
	outcomes, err := local.apply([]dictionarysync.LocalChange{{Key: key, Live: false, RequestID: "delete-1"}})
	if err != nil || len(outcomes) != 1 || outcomes[0] != dictionarysync.LocalOutcomeApplied || fake.previous == nil || fake.previous.Weight != 17 {
		t.Fatalf("outcomes = %#v, previous = %#v, calls=%d, err=%v", outcomes, fake.previous, fake.calls, err)
	}
}
