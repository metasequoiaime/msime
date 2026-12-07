package svc

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"testing"

	"msime/core/base/sjson"
	"msime/core/dictionary/query"
	"msime/core/edition"
	"msime/core/prefs"
	"msime/core/wire"
)

type dictionaryRequestEngineFake struct {
	request query.ReadRequest
	schemes []string
	calls   int
	err     error
}

type dictionaryRequestJSONEngineFake struct {
	request []byte
	answer  []byte
	err     error
	calls   int
}

type dictionaryCountEngineFake struct {
	answer []byte
	calls  int
}

func (f *dictionaryCountEngineFake) DictionaryCount([]byte) ([]byte, error) {
	f.calls++
	return f.answer, nil
}

func (f *dictionaryRequestJSONEngineFake) DictionaryRequest(request []byte) ([]byte, error) {
	f.calls++
	f.request = append([]byte(nil), request...)
	if f.err != nil {
		return nil, f.err
	}
	return f.answer, nil
}

func (f *dictionaryRequestEngineFake) OpenDictionaryReader(paths query.Paths) (query.Reader, error) {
	f.calls++
	f.schemes = append([]string(nil), paths.EnabledSchemes...)
	if paths.Resources != "/resources" || paths.UserData != "/user" || paths.Cache != "/cache" || paths.Dictionaries != "/dictionaries" {
		return nil, errors.New("unexpected synthetic paths")
	}
	if f.err != nil {
		return nil, f.err
	}
	return f, nil
}

func (f *dictionaryRequestEngineFake) Close() error { return nil }

func (f *dictionaryRequestEngineFake) Read(request query.ReadRequest) (query.RawPage, error) {
	f.request = request
	return query.RawPage{Entries: []query.RawEntry{{Kind: "pinyin", Key: "ni'hao", Value: "你好", Weight: 10, UserInserted: true}}, Available: true}, nil
}

func dictionaryTestOptions(t *testing.T) map[string]any {
	t.Helper()
	return map[string]any{"api_version": 1, "resources": "/resources", "user_data": "/user", "cache": "/cache", "dictionaries": "/dictionaries", "preferences": prefs.DefaultPreferences()}
}

func dictionaryTestJSON(t *testing.T, value any) []byte {
	t.Helper()
	raw, err := sjson.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func dictionaryTestCall(t *testing.T, engine DictionaryRequestEngine, raw []byte) ([]byte, bool) {
	t.Helper()
	c := wire.New(wire.Options{})
	defer c.Close()
	rust := &personalDictionaryRustRecorder{}
	dictionaryRegister(c, &Deps{DictionaryRequestEngine: engine, Rust: rust})
	response, err := c.Call(context.Background(), "dictionary", raw)
	if err != nil {
		t.Fatal(err)
	}
	return response, rust.called
}

func TestDictionaryPersonalListUsesEditionAndUserSource(t *testing.T) {
	for _, e := range edition.All() {
		for _, action := range []string{
			`{"operation":"list","offset":0,"limit":10}`,
			`{"operation":"list","offset":0,"limit":10,"kind":"pinyin"}`,
			`{"operation":"list","offset":0,"limit":10,"kind":null,"query":null}`,
			`{"operation":"list","offset":0,"limit":10,"kind":"quick_phrase","query":"","user_only":true}`,
		} {
			t.Run(e.ID+"/"+action, func(t *testing.T) {
				options := dictionaryTestOptions(t)
				if !e.IsFull() {
					options["edition"] = e.ID
				}
				fake := &dictionaryRequestEngineFake{}
				raw, rust := dictionaryTestCall(t, fake, dictionaryTestJSON(t, map[string]any{"options": options, "action": json.RawMessage(action)}))
				if string(raw) != `{"ok":true,"value":{"entries":[{"key":"ni'hao","kind":"pinyin","source":"user","value":"你好","weight":10}],"has_more":false}}` || rust || fake.calls != 1 || !reflect.DeepEqual(fake.schemes, e.InputSchemes) {
					t.Fatalf("response=%s rust=%v calls=%d schemes=%v", raw, rust, fake.calls, fake.schemes)
				}
				if fake.request.Operation != "personal" || fake.request.Query != "" {
					t.Fatalf("personal page request unexpectedly carries host filters: %+v", fake.request)
				}
			})
		}
	}
}

func TestDictionaryReadUsesNativeJSONEngine(t *testing.T) {
	options := dictionaryTestOptions(t)
	fake := &dictionaryRequestJSONEngineFake{answer: []byte(`{"ok":true,"value":{"entries":[],"has_more":false}}`)}
	c := wire.New(wire.Options{})
	dictionaryRegister(c, &Deps{DictionaryRequestJSONEngine: fake})
	response, err := c.Call(context.Background(), "dictionary", dictionaryTestJSON(t, map[string]any{
		"options": options,
		"action":  map[string]any{"operation": "list", "offset": 0, "limit": 10},
	}))
	c.Close()
	if err != nil || string(response) != string(fake.answer) || fake.calls != 1 {
		t.Fatalf("response=%s calls=%d err=%v", response, fake.calls, err)
	}
	var request struct {
		Options map[string]any `json:"options"`
		Action  map[string]any `json:"action"`
	}
	if err := json.Unmarshal(fake.request, &request); err != nil || request.Options["user_data"] != "/user" || request.Action["operation"] != "list" {
		t.Fatalf("native request=%s err=%v", fake.request, err)
	}
}

func TestDictionaryReadUsesGoQueryEngineWhenBothAreAvailable(t *testing.T) {
	queryEngine := &dictionaryRequestEngineFake{}
	native := &dictionaryRequestJSONEngineFake{answer: []byte(`{"ok":true,"value":{"from":"native"}}`)}
	c := wire.New(wire.Options{})
	defer c.Close()
	dictionaryRegister(c, &Deps{DictionaryRequestEngine: queryEngine, DictionaryRequestJSONEngine: native})
	response, err := c.Call(context.Background(), "dictionary", dictionaryTestJSON(t, map[string]any{
		"options": dictionaryTestOptions(t),
		"action":  map[string]any{"operation": "list", "offset": 0, "limit": 10},
	}))
	want := `{"ok":true,"value":{"entries":[{"key":"ni'hao","kind":"pinyin","source":"user","value":"你好","weight":10}],"has_more":false}}`
	if err != nil || string(response) != want || queryEngine.calls != 1 || native.calls != 0 {
		t.Fatalf("response=%s err=%v query_calls=%d native_calls=%d", response, err, queryEngine.calls, native.calls)
	}
}

func TestDictionaryReadNativeJSONEngineFailureIsUnavailable(t *testing.T) {
	fake := &dictionaryRequestJSONEngineFake{err: errors.New("synthetic native failure")}
	c := wire.New(wire.Options{})
	dictionaryRegister(c, &Deps{DictionaryRequestJSONEngine: fake})
	response, err := c.Call(context.Background(), "dictionary", dictionaryTestJSON(t, map[string]any{
		"options": dictionaryTestOptions(t),
		"action":  map[string]any{"operation": "count"},
	}))
	c.Close()
	if err != nil || string(response) != string(Err("engine_unavailable", nil)) || fake.calls != 1 {
		t.Fatalf("response=%s calls=%d err=%v", response, fake.calls, err)
	}
}

func TestDictionaryCountUsesNarrowEngineWhenAvailable(t *testing.T) {
	count := &dictionaryCountEngineFake{answer: []byte(`{"ok":true,"value":{"count":3,"complete":true,"kinds":{"pinyin":3}}}`)}
	native := &dictionaryRequestJSONEngineFake{answer: []byte(`{"ok":true,"value":{"from":"native"}}`)}
	c := wire.New(wire.Options{})
	defer c.Close()
	dictionaryRegister(c, &Deps{DictionaryCountEngine: count, DictionaryRequestJSONEngine: native})
	response, err := c.Call(context.Background(), "dictionary", dictionaryTestJSON(t, map[string]any{
		"options": dictionaryTestOptions(t),
		"action":  map[string]any{"operation": "count"},
	}))
	if err != nil || string(response) != string(count.answer) || count.calls != 1 || native.calls != 0 {
		t.Fatalf("response=%s err=%v count_calls=%d native_calls=%d", response, err, count.calls, native.calls)
	}
}

func TestDictionaryListRejectsInvalidHostOptionsBeforeEngine(t *testing.T) {
	for name, change := range map[string]func(map[string]any){
		"missing preferences":    func(o map[string]any) { delete(o, "preferences") },
		"empty preferences":      func(o map[string]any) { o["preferences"] = map[string]any{} },
		"null preferences":       func(o map[string]any) { o["preferences"] = nil },
		"missing resource":       func(o map[string]any) { delete(o, "resources") },
		"null resource":          func(o map[string]any) { o["resources"] = nil },
		"unknown option":         func(o map[string]any) { o["future"] = true },
		"unknown edition":        func(o map[string]any) { o["edition"] = "future" },
		"boolean edition":        func(o map[string]any) { o["edition"] = false },
		"wrong optional boolean": func(o map[string]any) { o["read_only_state"] = "false" },
		"wrong optional string":  func(o map[string]any) { o["voice_provider_socket"] = false },
		"floating version":       func(o map[string]any) { o["api_version"] = json.RawMessage(`1.0`) },
	} {
		t.Run(name, func(t *testing.T) {
			options := dictionaryTestOptions(t)
			change(options)
			fake := &dictionaryRequestEngineFake{}
			raw, rust := dictionaryTestCall(t, fake, dictionaryTestJSON(t, map[string]any{"options": options, "action": map[string]any{"operation": "list", "offset": 0, "limit": 10}}))
			if string(raw) != `{"error":"invalid dictionary request","ok":false}` || rust || fake.calls != 0 {
				t.Fatalf("response=%s rust=%v calls=%d", raw, rust, fake.calls)
			}
		})
	}
}

func TestDictionaryListKeepsOriginalMalformedPreferenceRegression(t *testing.T) {
	// 保留旧用例的原始非法输入，另用默认 Preferences 验证合法出厂请求。
	raw, rust := dictionaryTestCall(t, &dictionaryRequestEngineFake{}, []byte(`{"options":{"api_version":1,"resources":"/resources","user_data":"/user","cache":"/cache","dictionaries":"/dictionaries","preferences":{}},"action":{"operation":"list","offset":0,"limit":10}}`))
	if string(raw) != `{"error":"invalid dictionary request","ok":false}` || rust {
		t.Fatalf("response=%s rust=%v", raw, rust)
	}
}

func TestDictionaryListErrorPriorityAndRedaction(t *testing.T) {
	for _, tc := range []struct {
		version      uint32
		invalidPrefs bool
		engine       DictionaryRequestEngine
		want         string
	}{
		{2, true, nil, "unsupported host API version"},
		{1, true, nil, "invalid dictionary options"},
		{1, false, nil, "engine_unavailable"},
		{1, false, &dictionaryRequestEngineFake{err: errors.New("synthetic /private/path payload")}, "dictionary read rejected"},
		{1, false, &dictionaryRequestEngineFake{err: query.ErrBusy}, "dictionary maintenance busy"},
		{1, false, &dictionaryRequestEngineFake{err: query.ErrAccess}, "dictionary access unavailable"},
	} {
		options := dictionaryTestOptions(t)
		options["api_version"] = tc.version
		if tc.invalidPrefs {
			p := prefs.DefaultPreferences()
			p.ClipboardHistoryLimit = ^uint(0)
			options["preferences"] = p
		}
		raw, rust := dictionaryTestCall(t, tc.engine, dictionaryTestJSON(t, map[string]any{"options": options, "action": map[string]any{"operation": "list", "offset": 0, "limit": 10}}))
		if string(raw) != string(Err(tc.want, nil)) || rust {
			t.Fatalf("want=%s response=%s rust=%v", tc.want, raw, rust)
		}
	}
}

func TestDictionaryListRejectsMalformedActionBeforeVersion(t *testing.T) {
	for _, action := range []string{
		`{"operation":"list","limit":10}`,
		`{"operation":"list","offset":0,"limit":10,"kind":"future"}`,
		`{"operation":"list","offset":0,"limit":10,"query":false}`,
		`{"operation":"list","offset":0,"limit":10,"user_only":null}`,
		`{"operation":"list","offset":0,"limit":10,"future":false}`,
		`{"operation":"list","offset":0,"offset":0,"limit":10}`,
		`{"operation":"list","offset":0,"limit":10.0}`,
	} {
		options := dictionaryTestOptions(t)
		options["api_version"] = 2
		fake := &dictionaryRequestEngineFake{}
		raw := []byte(`{"options":` + string(dictionaryTestJSON(t, options)) + `,"action":` + action + `}`)
		answer, rust := dictionaryTestCall(t, fake, raw)
		if string(answer) != `{"error":"invalid dictionary request","ok":false}` || rust || fake.calls != 0 {
			t.Fatalf("action=%s response=%s rust=%v calls=%d", action, answer, rust, fake.calls)
		}
	}
}

func TestDictionaryReadRequestsDoNotFallBackToRust(t *testing.T) {
	for _, action := range []string{
		`{"operation":"list","offset":0,"limit":10,"query":"ni"}`,
		`{"operation":"list","offset":0,"limit":10,"kind":"quick_phrase"}`,
		`{"operation":"list","offset":1000001,"limit":10}`,
		`{"operation":"browse","kind":"pinyin","offset":0,"limit":10}`,
		`{"operation":"export","kind":"pinyin","format":"standard","offset":0,"limit":10}`,
		`{"operation":"count"}`,
		`{"operation":"count","user_only":true}`,
	} {
		fake := &dictionaryRequestEngineFake{}
		_, rust := dictionaryTestCall(t, fake, dictionaryTestJSON(t, map[string]any{"options": dictionaryTestOptions(t), "action": json.RawMessage(action)}))
		if rust || fake.calls != 1 {
			t.Fatalf("action=%s rust=%v calls=%d", action, rust, fake.calls)
		}
	}
}
