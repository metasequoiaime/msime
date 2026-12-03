package svc

import (
	"context"
	"encoding/json"
	"testing"

	"msime/core/wire"
)

type dictionaryImportValidationFake struct{}

func (dictionaryImportValidationFake) UserDictionaryValidate(entry DictionaryValidationEntry) (DictionaryValidationEntry, error) {
	return entry, nil
}

type dictionaryImportHansFake struct{}

func (dictionaryImportHansFake) DictionaryHansEntries([]byte, string) (json.RawMessage, error) {
	return json.RawMessage(`{"entries":[{"kind":"pinyin","key":"ni'hao","value":"你好","weight":10000}]}`), nil
}

type dictionaryImportEntriesFake struct {
	answer []byte
	calls  int
}

func (f *dictionaryImportEntriesFake) DictionaryImportEntries(_, _ []byte) ([]byte, error) {
	f.calls++
	return f.answer, nil
}

func TestDictionaryImportEntriesUsesGoParserAndEngineValidation(t *testing.T) {
	c := wire.New(wire.Options{})
	defer c.Close()
	dictionaryImportRegister(c, &Deps{DictionaryValidationEngine: dictionaryImportValidationFake{}})
	raw, err := c.Call(context.Background(), "dictionary_import_entries", []byte(`{"request":{"kind":"pinyin","format":"standard","text":"你好\tni'hao\n世界\tshi'jie\n"},"resources":"/synthetic/resources"}`))
	if err != nil || string(raw) != `{"ok":true,"value":{"applied":2,"entries":[{"kind":"pinyin","key":"ni'hao","value":"你好","weight":10000},{"kind":"pinyin","key":"shi'jie","value":"世界","weight":10000}],"failed":0,"first_failures":[],"swapped":false,"truncated":false}}` {
		t.Fatalf("response = %s, err=%v", raw, err)
	}
}

func TestDictionaryImportEntriesUsesNativeEngine(t *testing.T) {
	c := wire.New(wire.Options{})
	defer c.Close()
	fake := &dictionaryImportEntriesFake{answer: []byte(`{"ok":true,"value":{"native":true}}`)}
	dictionaryImportRegister(c, &Deps{DictionaryImportEntriesEngine: fake})
	raw, err := c.Call(context.Background(), "dictionary_import_entries", []byte(`{"request":{"kind":"pinyin","format":"standard","text":"synthetic"},"resources":"/resources"}`))
	if err != nil || string(raw) != string(fake.answer) || fake.calls != 1 {
		t.Fatalf("response = %s, calls=%d, err=%v", raw, fake.calls, err)
	}
}

func TestDictionaryImportHansEntriesUsesEnginePreview(t *testing.T) {
	c := wire.New(wire.Options{})
	defer c.Close()
	dictionaryImportRegister(c, &Deps{DictionaryHansEngine: dictionaryImportHansFake{}})
	raw, err := c.Call(context.Background(), "dictionary_import_entries", []byte(`{"request":{"kind":"pinyin","format":"hans","text":"你好"},"resources":"/synthetic/resources"}`))
	if err != nil || string(raw) != `{"ok":true,"value":{"applied":1,"entries":[{"kind":"pinyin","key":"ni'hao","value":"你好","weight":10000}],"failed":0,"first_failures":[],"swapped":false,"truncated":false}}` {
		t.Fatalf("response = %s, err=%v", raw, err)
	}
}
