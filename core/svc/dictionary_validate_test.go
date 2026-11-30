package svc

import (
	"context"
	"testing"

	"msime/core/wire"
)

type dictionaryValidateTestEngine struct {
	entry DictionaryValidationEntry
	err   error
}

func (engine dictionaryValidateTestEngine) UserDictionaryValidate(DictionaryValidationEntry) (DictionaryValidationEntry, error) {
	return engine.entry, engine.err
}

func TestDictionaryValidateUsesInjectedEngine(t *testing.T) {
	c := wire.New(wire.Options{})
	defer c.Close()
	dictionaryValidateRegister(c, &Deps{DictionaryValidationEngine: dictionaryValidateTestEngine{entry: DictionaryValidationEntry{Kind: "pinyin", Key: "ni'hao", Value: "你好", Weight: 100000}}})
	raw, err := c.Call(context.Background(), "dictionary_validate", []byte(`{"kind":"pinyin","key":"NI HAO","value":"你好"}`))
	if err != nil || string(raw) != `{"ok":true,"value":{"kind":"pinyin","key":"ni'hao","value":"你好","weight":100000}}` {
		t.Fatalf("validate = %s, err=%v", raw, err)
	}
}

func TestDictionaryValidateReportsEngineAndInputFailures(t *testing.T) {
	c := wire.New(wire.Options{})
	defer c.Close()
	dictionaryValidateRegister(c, &Deps{})
	raw, err := c.Call(context.Background(), "dictionary_validate", []byte(`{"kind":"english","key":"dont","value":"don't"}`))
	if err != nil || string(raw) != `{"error":"engine_unavailable","ok":false}` {
		t.Fatalf("missing engine = %s, err=%v", raw, err)
	}
	raw, err = c.Call(context.Background(), "dictionary_validate", []byte(`{"kind":"english","key":1,"value":"word"}`))
	if err != nil || string(raw) != `{"error":"invalid dictionary entry","ok":false}` {
		t.Fatalf("invalid entry = %s, err=%v", raw, err)
	}
}

func TestDictionaryValidateRejectsMalformedQuickPhraseAfterEngineNormalization(t *testing.T) {
	c := wire.New(wire.Options{})
	defer c.Close()
	dictionaryValidateRegister(c, &Deps{DictionaryValidationEngine: dictionaryValidateTestEngine{entry: DictionaryValidationEntry{Kind: "quick_phrase", Key: "a1", Value: "合成", Weight: 1}}})
	raw, err := c.Call(context.Background(), "dictionary_validate", []byte(`{"kind":"quick_phrase","key":"a1","value":"合成"}`))
	if err != nil || string(raw) != `{"error":"invalid dictionary entry: code contains characters this dictionary does not accept","ok":false}` {
		t.Fatalf("quick phrase = %s, err=%v", raw, err)
	}
}
