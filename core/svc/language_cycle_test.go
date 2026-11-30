package svc

import (
	"context"
	"testing"

	"msime/core/wire"
)

func TestLanguageCycleMatchesTheChineseJapaneseEnglishOrder(t *testing.T) {
	c := wire.New(wire.Options{})
	defer c.Close()
	languageCycleRegister(c, &Deps{})
	for _, test := range []struct {
		params string
		want   string
	}{
		{`{"enabled":true,"mode":0,"scheme":0,"last_chinese_scheme":-1,"has_composition":false}`, `{"ok":true,"value":{"commit_raw":false,"mode":1,"scheme":3}}`},
		{`{"enabled":true,"mode":1,"scheme":3,"last_chinese_scheme":-1,"has_composition":true}`, `{"ok":true,"value":{"commit_raw":true,"mode":2,"scheme":null}}`},
		{`{"enabled":true,"mode":2,"scheme":3,"last_chinese_scheme":2,"has_composition":false}`, `{"ok":true,"value":{"commit_raw":false,"mode":0,"scheme":2}}`},
		{`{"enabled":false,"mode":0,"scheme":0,"last_chinese_scheme":-1,"has_composition":true}`, `{"ok":true,"value":null}`},
	} {
		raw, err := c.Call(context.Background(), "language_cycle", []byte(test.params))
		if err != nil || string(raw) != test.want {
			t.Fatalf("%s: got %s, err=%v", test.params, raw, err)
		}
	}
}

func TestLanguageCycleRejectsInvalidStateCodes(t *testing.T) {
	c := wire.New(wire.Options{})
	defer c.Close()
	languageCycleRegister(c, &Deps{})
	for _, params := range []string{`{"enabled":true,"mode":3,"scheme":0,"last_chinese_scheme":-1,"has_composition":false}`, `{"enabled":true,"mode":0,"scheme":10,"last_chinese_scheme":-1,"has_composition":false}`, `{"enabled":true,"mode":0,"scheme":0,"last_chinese_scheme":3,"has_composition":false}`} {
		raw, err := c.Call(context.Background(), "language_cycle", []byte(params))
		if err != nil || string(raw) == `{"ok":true,"value":null}` {
			t.Fatalf("%s: got %s, err=%v", params, raw, err)
		}
	}
}
