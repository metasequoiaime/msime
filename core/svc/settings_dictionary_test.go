package svc

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"msime/core/wire"
)

// 这些是 settings_dictionary 路由（msime_client_settings_dictionary，dictionary.rs:434-457）的测试：请求上限、`{options, action}` 的形状、五笔查码走共享引擎、其余动作回退 Rust 的 `dictionary`，以及页面错误码的包装。分批与 quiesce 的行为见 settings_dictionary_batch_test.go 和 settings_dictionary_quiesce_test.go。

type settingsDictionaryWubiCodesTestEngine struct {
	called bool
}

func (e *settingsDictionaryWubiCodesTestEngine) WubiCodes(resources, userData, cache, dictionaries, text string) (json.RawMessage, error) {
	e.called = true
	if resources != "/resources" || userData != "/user" || cache != "/cache" || dictionaries != "/dictionaries" || text != "合成" {
		return nil, errors.New("unexpected wubi request")
	}
	return json.RawMessage(`{"phrase":null,"characters":[],"truncated":false}`), nil
}

type settingsDictionaryWubiCodesErrorEngine struct{}

func (settingsDictionaryWubiCodesErrorEngine) WubiCodes(string, string, string, string, string) (json.RawMessage, error) {
	return nil, errors.New("synthetic engine failure")
}

// settingsDictionaryRustTestCaller is the Rust core: it records the method and params and answers from answer.
type settingsDictionaryRustTestCaller struct {
	called bool
	method string
	params []byte
	answer []byte
}

func (c *settingsDictionaryRustTestCaller) Call(_ context.Context, method string, params []byte) ([]byte, error) {
	if c.answer == nil {
		return nil, errors.New("unexpected call")
	}
	c.called, c.method, c.params = true, method, append([]byte(nil), params...)
	return c.answer, nil
}

const settingsDictionaryWubiRequest = `{"options":{"api_version":1,"resources":"/resources","user_data":"/user","cache":"/cache","dictionaries":"/dictionaries"},"action":{"operation":"wubi_codes","text":"合成"}}`

func TestSettingsDictionaryWubiCodesUsesTheEngine(t *testing.T) {
	engine := &settingsDictionaryWubiCodesTestEngine{}
	runner := &settingsDictionaryRustTestCaller{}
	c := wire.New(wire.Options{})
	defer c.Close()
	settingsDictionaryRegister(c, &Deps{WubiCodesEngine: engine, Rust: runner})
	raw, err := c.Call(context.Background(), "settings_dictionary", []byte(settingsDictionaryWubiRequest))
	if err != nil || string(raw) != `{"ok":true,"value":{"phrase":null,"characters":[],"truncated":false}}` || !engine.called || runner.called {
		t.Fatalf("response = %s, err=%v, engine=%v, rust=%v", raw, err, engine.called, runner.called)
	}
}

// TestSettingsDictionaryWubiCodesWithoutTheEngineIsUnavailable 是 2026-11-21-settings-dictionary-wubi-fallback-removal 的边界：合法的五笔查码在 Go 的引擎适配器缺失时明确回 engine_unavailable，不把请求交给 Rust 的 settings_dictionary。
func TestSettingsDictionaryWubiCodesWithoutTheEngineIsUnavailable(t *testing.T) {
	runner := &settingsDictionaryRustTestCaller{answer: []byte(`{"ok":true,"value":{"from":"rust"}}`)}
	c := wire.New(wire.Options{})
	defer c.Close()
	settingsDictionaryRegister(c, &Deps{Rust: runner})
	raw, err := c.Call(context.Background(), "settings_dictionary", []byte(settingsDictionaryWubiRequest))
	if err != nil || string(raw) != `{"error":"engine_unavailable","ok":false}` || runner.called {
		t.Fatalf("response = %s, err=%v, rust=%v", raw, err, runner.called)
	}
}

// TestSettingsDictionaryAnEngineFailureIsReported 同一条边界：适配器报错时带诊断回 engine_error，同样不回退 Rust。
func TestSettingsDictionaryAnEngineFailureIsReported(t *testing.T) {
	runner := &settingsDictionaryRustTestCaller{answer: []byte(`{"ok":true,"value":{"from":"rust"}}`)}
	c := wire.New(wire.Options{})
	defer c.Close()
	settingsDictionaryRegister(c, &Deps{WubiCodesEngine: settingsDictionaryWubiCodesErrorEngine{}, Rust: runner})
	raw, err := c.Call(context.Background(), "settings_dictionary", []byte(settingsDictionaryWubiRequest))
	if err != nil || string(raw) != `{"detail":"synthetic engine failure","error":"engine_error","ok":false}` || runner.called {
		t.Fatalf("response = %s, err=%v, rust=%v", raw, err, runner.called)
	}
}

func TestSettingsDictionaryAMalformedRequestIsStorage(t *testing.T) {
	c := wire.New(wire.Options{})
	defer c.Close()
	settingsDictionaryRegister(c, &Deps{})
	for _, request := range []string{``, `{}`, `{"action":{}}`, `{"options":{},"action":{}}` + ` `} {
		raw, err := c.Call(context.Background(), "settings_dictionary", []byte(request))
		if err != nil || string(raw) != `{"error":"storage","ok":false}` {
			t.Fatalf("%q: response = %s, err=%v", request, raw, err)
		}
	}
}

// TestSettingsDictionaryARequestOverItsBoundIsTooLarge 是 msime_client_settings_dictionary 的第一道拒绝：超过 2*MAX_IMPORT_TEXT_BYTES+1 MiB 的字节不解析，直接给出页面认识的 dictionary_too_large。
func TestSettingsDictionaryARequestOverItsBoundIsTooLarge(t *testing.T) {
	c := wire.New(wire.Options{})
	defer c.Close()
	settingsDictionaryRegister(c, &Deps{})
	request := []byte(`{"options":{},"action":{}}` + strings.Repeat(" ", settingsDictionaryRequestLimit+1))
	raw, err := c.Call(context.Background(), "settings_dictionary", request)
	if err != nil || string(raw) != `{"error":"dictionary_too_large","ok":false}` {
		t.Fatalf("response = %s, err=%v", raw, err)
	}
}

// TestSettingsDictionaryTheRouteIsJobAllowed 与 Rust 的 dispatch 表一致：这个请求会等输入宿主放开词库，所以设置页在 job 里发它。
func TestSettingsDictionaryTheRouteIsJobAllowed(t *testing.T) {
	c := wire.New(wire.Options{})
	defer c.Close()
	settingsDictionaryRegister(c, &Deps{})
	method, ok := c.Lookup("settings_dictionary")
	if !ok {
		t.Fatal("settings_dictionary is not registered")
	}
	if method.Job != wire.JobAllowed || method.Shape != wire.ShapeBuf || len(method.Args) != 1 || method.Args[0].Name != "request" || method.Args[0].Enc != wire.EncJSON {
		t.Fatalf("settings_dictionary described %+v", method)
	}
}
