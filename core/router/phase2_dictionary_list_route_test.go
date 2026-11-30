package router_test

import (
	"context"
	"encoding/json"
	"runtime"
	"testing"

	"msime/core/base/sjson"
	"msime/core/dictionary/query"
	"msime/core/prefs"
	"msime/core/router"
	"msime/core/svc"
	"msime/core/wire"
)

type dictionaryListRouteEngine struct{}

func (engine dictionaryListRouteEngine) OpenDictionaryReader(paths query.Paths) (query.Reader, error) {
	if paths.Resources != "/resources" || paths.UserData != "/user" || paths.Cache != "/cache" || paths.Dictionaries != "/dictionaries" || len(paths.EnabledSchemes) != 10 {
		return nil, context.Canceled
	}
	return engine, nil
}

func (dictionaryListRouteEngine) Close() error { return nil }
func (dictionaryListRouteEngine) Read(request query.ReadRequest) (query.RawPage, error) {
	if request.Operation != "personal" || request.Offset != 0 || (request.Limit != 10 && request.Limit != 500) {
		return query.RawPage{}, context.Canceled
	}
	return query.RawPage{Entries: []query.RawEntry{}, Available: true}, nil
}

func TestDictionaryListRouteUsesEngineWithoutFilteredRustFallback(t *testing.T) {
	methodCore := wire.New(wire.Options{})
	defer methodCore.Close()
	deps := &svc.Deps{DictionaryRequestEngine: dictionaryListRouteEngine{}}
	svc.Register(methodCore, deps)
	method, ok := methodCore.Lookup("dictionary")
	if !ok {
		t.Fatal("dictionary is not registered")
	}
	fallback := wire.New(wire.Options{Platform: runtime.GOOS})
	defer fallback.Close()
	fallback.Handle(method, func(_ context.Context, params json.RawMessage) (any, error) {
		var request struct {
			Action map[string]any `json:"action"`
		}
		if err := json.Unmarshal(params, &request); err != nil {
			return nil, err
		}
		return map[string]any{"from": "rust", "operation": request.Action["operation"]}, nil
	})
	selected, err := router.New(fallback, svc.RouterOptions(deps))
	if err != nil {
		t.Fatal(err)
	}
	defer selected.Close()
	// 保留原回归里的两份非法偏好，合法请求单独使用真实出厂偏好。
	for _, input := range []string{
		`{"options":{"api_version":1,"resources":"/resources","user_data":"/user","cache":"/cache","dictionaries":"/dictionaries","preferences":{}},"action":{"operation":"list","offset":0,"limit":10}}`,
		`{"options":{"api_version":1,"resources":"/resources","user_data":"/user","cache":"/cache","dictionaries":"/dictionaries","preferences":{}},"action":{"operation":"list","offset":0,"limit":10,"query":"ni"}}`,
	} {
		raw, err := selected.Call(context.Background(), "dictionary", []byte(input))
		if err != nil || string(raw) != `{"error":"invalid dictionary request","ok":false}` {
			t.Fatalf("invalid preferences = %s err=%v", raw, err)
		}
	}
	options := map[string]any{"api_version": 1, "resources": "/resources", "user_data": "/user", "cache": "/cache", "dictionaries": "/dictionaries", "preferences": prefs.DefaultPreferences()}
	frame := func(action map[string]any) []byte {
		raw, err := sjson.Marshal(map[string]any{"options": options, "action": action})
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	raw, err := selected.Call(context.Background(), "dictionary", frame(map[string]any{"operation": "list", "offset": 0, "limit": 10}))
	if err != nil || string(raw) != `{"ok":true,"value":{"entries":[],"has_more":false}}` {
		t.Fatalf("Engine list = %s, err=%v", raw, err)
	}
	raw, err = selected.Call(context.Background(), "dictionary", frame(map[string]any{"operation": "list", "offset": 0, "limit": 10, "query": "ni"}))
	if err != nil || string(raw) != `{"ok":true,"value":{"entries":[],"has_more":false}}` {
		t.Fatalf("filtered Engine list = %s, err=%v", raw, err)
	}
	raw, err = selected.Call(context.Background(), "dictionary", frame(map[string]any{"operation": "reset"}))
	if err != nil || string(raw) != `{"error":"engine_unavailable","ok":false}` {
		t.Fatalf("reset without mutation capability must not replay Rust = %s err=%v", raw, err)
	}
}
