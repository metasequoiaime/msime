package svc

import (
	"encoding/json"
	"strings"
	"testing"

	"msime/core/base/sjson"
	"msime/core/wire"
)

type commonPhrasesNativeFake struct {
	answer []byte
	calls  int
}

func (f *commonPhrasesNativeFake) CommonPhrases([]byte) ([]byte, error) {
	f.calls++
	return f.answer, nil
}

func TestCommonPhrasesUsesNativeBoundaryWhenAvailable(t *testing.T) {
	fake := &commonPhrasesNativeFake{answer: []byte(`{"ok":true,"value":{"native":true}}`)}
	answer := commonPhrases(&Request{Method: "common_phrases", Params: []byte(`{"directory":"/synthetic","action":{"operation":"load"}}`)}, &Deps{CommonPhrasesEngine: fake})
	if string(answer) != string(fake.answer) || fake.calls != 1 {
		t.Fatalf("answer=%s calls=%d", answer, fake.calls)
	}
}

func TestCommonPhrasesHandlerPersistsAndReportsStableErrors(t *testing.T) {
	directory := t.TempDir()
	callRaw := func(params map[string]any) map[string]any {
		raw, err := json.Marshal(params)
		if err != nil {
			t.Fatal(err)
		}
		var envelope map[string]any
		if err := json.Unmarshal(commonPhrases(&Request{Method: "common_phrases", Params: raw}), &envelope); err != nil {
			t.Fatal(err)
		}
		return envelope
	}
	call := func(action any) map[string]any {
		return callRaw(map[string]any{"directory": directory, "action": action})
	}
	loaded := call(map[string]any{"operation": "load"})
	if loaded["ok"] != true {
		t.Fatalf("load = %#v", loaded)
	}
	added := call(map[string]any{"operation": "add", "text": "合成测试正文", "note": "测试备注"})
	if added["ok"] != true {
		t.Fatalf("add = %#v", added)
	}
	if call(map[string]any{"operation": "add", "text": "合成测试正文"})["error"] != "common_phrases_duplicate" {
		t.Fatalf("duplicate error = %#v", call(map[string]any{"operation": "add", "text": "合成测试正文"}))
	}
	// Rust 的枚举对单元变体（load）忽略多余成员，对带字段的变体保留 deny_unknown_fields。
	if loaded := call(map[string]any{"operation": "load", "text": "unexpected"}); loaded["ok"] != true {
		t.Fatalf("load with an unknown member = %#v", loaded)
	}
	if added := call(map[string]any{"operation": "add", "text": "另一个正文", "extra": 1}); added["error"] != "common_phrases_invalid" {
		t.Fatalf("unknown member on add = %#v", added)
	}
	// 目录不是绝对路径时，Rust 把 absolute_directory 的消息原样交给宿主；缺字段仍是形状错误。
	if relative := callRaw(map[string]any{"directory": "relative", "action": map[string]any{"operation": "load"}}); relative["error"] != "directory must be absolute" {
		t.Fatalf("relative directory = %#v", relative)
	}
	if missing := callRaw(map[string]any{"action": map[string]any{"operation": "load"}}); missing["error"] != "common_phrases_invalid" {
		t.Fatalf("missing directory = %#v", missing)
	}
	if expanded := call(map[string]any{"operation": "set_expanded_category", "category": ""}); expanded["ok"] != true {
		t.Fatalf("empty expanded category = %#v", expanded)
	}
	if call(map[string]any{"operation": "add", "text": strings.Repeat("长", 1001)})["error"] != "common_phrases_invalid" {
		t.Fatalf("length error mismatch")
	}
}

func TestCommonPhrasesMethodDescriptionIsRegistered(t *testing.T) {
	core := wire.New(wire.Options{})
	defer core.Close()
	commonPhrasesRegister(core, &Deps{})
	method, ok := core.Lookup("common_phrases")
	if !ok || method.Shape != wire.ShapeBuf || len(method.Args) != 1 || method.Args[0].Enc != wire.EncJSON {
		t.Fatalf("method = %#v, found=%v", method, ok)
	}
	var value map[string]any
	if err := sjson.Unmarshal([]byte(`{"operation":"load"}`), &value); err != nil {
		t.Fatal(err)
	}
}
