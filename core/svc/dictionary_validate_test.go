package svc

import (
	"context"
	"testing"

	"msime/core/wire"
)

func TestDictionaryValidateUsesGoValidator(t *testing.T) {
	c := wire.New(wire.Options{})
	defer c.Close()
	dictionaryValidateRegister(c, &Deps{})
	raw, err := c.Call(context.Background(), "dictionary_validate", []byte(`{"kind":"pinyin","key":"NI HAO","value":"你好"}`))
	if err != nil || string(raw) != `{"ok":true,"value":{"kind":"pinyin","key":"ni'hao","value":"你好","weight":100000}}` {
		t.Fatalf("validate = %s, err=%v", raw, err)
	}
}

func TestDictionaryValidateReportsGoValidationAndInputFailures(t *testing.T) {
	c := wire.New(wire.Options{})
	defer c.Close()
	dictionaryValidateRegister(c, &Deps{})
	raw, err := c.Call(context.Background(), "dictionary_validate", []byte(`{"kind":"english","key":"dont","value":"don't"}`))
	if err != nil || string(raw) != `{"ok":true,"value":{"kind":"english","key":"dont","value":"don't","weight":100000}}` {
		t.Fatalf("Go validation = %s, err=%v", raw, err)
	}
	raw, err = c.Call(context.Background(), "dictionary_validate", []byte(`{"kind":"english","key":1,"value":"word"}`))
	if err != nil || string(raw) != `{"error":"invalid dictionary entry","ok":false}` {
		t.Fatalf("invalid entry = %s, err=%v", raw, err)
	}
}

func TestDictionaryValidateRejectsMalformedQuickPhrase(t *testing.T) {
	c := wire.New(wire.Options{})
	defer c.Close()
	dictionaryValidateRegister(c, &Deps{})
	raw, err := c.Call(context.Background(), "dictionary_validate", []byte(`{"kind":"quick_phrase","key":"a-1","value":"合成"}`))
	if err != nil || string(raw) != `{"error":"invalid dictionary entry","ok":false}` {
		t.Fatalf("quick phrase = %s, err=%v", raw, err)
	}
}
