package svc

import (
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"msime/core/base/sjson"
	"msime/core/dictionary/personal"
	"msime/core/wire"
)

type personalDictionaryRequestEngineFake struct {
	answer []byte
	err    error
	calls  int
}

type personalDictionarySyncEngineFake struct {
	answer []byte
	err    error
	calls  int
}

func (f *personalDictionarySyncEngineFake) PersonalDictionarySync([]byte) ([]byte, error) {
	f.calls++
	if f.err != nil {
		return nil, f.err
	}
	return f.answer, nil
}

func (f *personalDictionaryRequestEngineFake) PersonalDictionaryRequest([]byte) ([]byte, error) {
	f.calls++
	if f.err != nil {
		return nil, f.err
	}
	return f.answer, nil
}

type personalDictionaryEngineFake struct{}

func (personalDictionaryEngineFake) UserDictionaryList(string, string, string, string, uint32, uint32) ([]PersonalDictionaryEntry, bool, error) {
	return []PersonalDictionaryEntry{{Kind: "pinyin", Key: "ni'hao", Value: "你好", Weight: 10}}, false, nil
}
func (personalDictionaryEngineFake) UserDictionaryEdit(string, string, string, string, *PersonalDictionaryEntry, *PersonalDictionaryEntry, string) error {
	return nil
}
func (personalDictionaryEngineFake) UserDictionaryReset(string, string, string, string) error {
	return nil
}

func TestPersonalDictionaryDesktopListUsesEngine(t *testing.T) {
	c := wire.New(wire.Options{})
	defer c.Close()
	personalDictionaryRegister(c, &Deps{PersonalDictionaryEngine: personalDictionaryEngineFake{}})
	raw, err := c.Call(context.Background(), "personal_dictionary_request", []byte(`{"options":{"resources":"/r","user_data":"/u","cache":"/c","dictionaries":"/d"},"action":{"operation":"list","offset":0,"limit":10}}`))
	if err != nil || string(raw) != `{"ok":true,"value":{"entries":[{"kind":"pinyin","key":"ni'hao","value":"你好","weight":10,"source":"user"}],"has_more":false}}` {
		t.Fatalf("response = %s, err=%v", raw, err)
	}
}

func TestPersonalDictionaryUpdatesStatusUsesGoRoute(t *testing.T) {
	directory := t.TempDir()
	fallback := &personalDictionaryRustRecorder{}
	c := wire.New(wire.Options{})
	defer c.Close()
	personalDictionaryRegister(c, &Deps{Rust: fallback})
	options := dictionaryTestOptions(t)
	options["preferences_directory"] = directory
	params := dictionaryTestJSON(t, map[string]any{
		"options": options,
		"action":  map[string]any{"operation": "updates", "command": "status"},
	})
	raw, err := c.Call(context.Background(), "personal_dictionary_request", params)
	if err != nil || fallback.called || string(raw) != `{"ok":true,"value":{"enabled":true,"version":"随应用安装","phase":"","checked_at":0,"downloaded_bytes":0,"total_bytes":0,"error":null,"can_rollback":false,"pending_restart":false}}` {
		t.Fatalf("response=%s err=%v rust=%v", raw, err, fallback.called)
	}
}

func TestPersonalDictionaryRequestUsesNativeEngine(t *testing.T) {
	c := wire.New(wire.Options{})
	defer c.Close()
	fake := &personalDictionaryRequestEngineFake{answer: []byte(`{"ok":true,"value":{"from":"native"}}`)}
	personalDictionaryRegister(c, &Deps{PersonalDictionaryRequestEngine: fake})
	raw, err := c.Call(context.Background(), "personal_dictionary_request", []byte(`{"options":{"resources":"/r","user_data":"/u","cache":"/c","dictionaries":"/d"},"action":{"operation":"list","offset":0,"limit":10}}`))
	if err != nil || string(raw) != string(fake.answer) || fake.calls != 1 {
		t.Fatalf("response = %s, calls=%d, err=%v", raw, fake.calls, err)
	}
}

func TestPersonalDictionaryWubiCodesUsesGoEngine(t *testing.T) {
	c := wire.New(wire.Options{})
	defer c.Close()
	engine := &settingsDictionaryWubiCodesTestEngine{}
	native := &personalDictionaryRequestEngineFake{answer: []byte(`{"ok":true,"value":{"from":"native"}}`)}
	personalDictionaryRegister(c, &Deps{WubiCodesEngine: engine, PersonalDictionaryRequestEngine: native})
	raw, err := c.Call(context.Background(), "personal_dictionary_request", []byte(`{"options":{"api_version":1,"resources":"/resources","user_data":"/user","cache":"/cache","dictionaries":"/dictionaries"},"action":{"operation":"wubi_codes","text":"合成"}}`))
	if err != nil || string(raw) != `{"ok":true,"value":{"phrase":null,"characters":[],"truncated":false}}` || !engine.called || native.calls != 0 {
		t.Fatalf("response=%s err=%v engine=%v native_calls=%d", raw, err, engine.called, native.calls)
	}
}

func TestPersonalDictionaryLearningCountUsesGoEngine(t *testing.T) {
	c := wire.New(wire.Options{})
	defer c.Close()
	native := &personalDictionaryRequestEngineFake{answer: []byte(`{"ok":true,"value":{"from":"native"}}`)}
	habits := uint64(2)
	personalDictionaryRegister(c, &Deps{DictionaryLearningCountEngine: dictionaryLearningCountEngineFake{count: 7, habits: &habits}, PersonalDictionaryRequestEngine: native})
	options := dictionaryTestOptions(t)
	params := dictionaryTestJSON(t, map[string]any{"options": options, "action": map[string]any{"operation": "learning_count"}})
	raw, err := c.Call(context.Background(), "personal_dictionary_request", params)
	if err != nil || string(raw) != `{"ok":true,"value":{"count":7,"habits":2}}` || native.calls != 0 {
		t.Fatalf("response=%s err=%v native_calls=%d", raw, err, native.calls)
	}
}

func TestPersonalDictionaryEngineTakesPrecedenceForList(t *testing.T) {
	c := wire.New(wire.Options{})
	defer c.Close()
	native := &personalDictionaryRequestEngineFake{answer: []byte(`{"ok":true,"value":{"from":"native"}}`)}
	personalDictionaryRegister(c, &Deps{PersonalDictionaryEngine: personalDictionaryEngineFake{}, PersonalDictionaryRequestEngine: native})
	raw, err := c.Call(context.Background(), "personal_dictionary_request", []byte(`{"options":{"resources":"/r","user_data":"/u","cache":"/c","dictionaries":"/d"},"action":{"operation":"list","offset":0,"limit":10}}`))
	want := `{"ok":true,"value":{"entries":[{"kind":"pinyin","key":"ni'hao","value":"你好","weight":10,"source":"user"}],"has_more":false}}`
	if err != nil || string(raw) != want || native.calls != 0 {
		t.Fatalf("response=%s err=%v native_calls=%d", raw, err, native.calls)
	}
}

func TestPersonalDictionaryMobileListUsesGoQueueWithPreferencesDirectory(t *testing.T) {
	c := wire.New(wire.Options{})
	defer c.Close()
	native := &personalDictionaryRequestEngineFake{answer: []byte(`{"ok":true,"value":{"from":"native"}}`)}
	personalDictionaryRegister(c, &Deps{PersonalDictionaryEngine: personalDictionaryEngineFake{}, PersonalDictionaryRequestEngine: native})
	params := dictionaryTestJSON(t, map[string]any{
		"options": map[string]any{"resources": "/r", "user_data": "/u", "cache": "/c", "dictionaries": "/d", "preferences_directory": t.TempDir()},
		"action":  map[string]any{"operation": "list", "offset": 0, "limit": 10},
	})
	raw, err := c.Call(context.Background(), "personal_dictionary_request", params)
	if err != nil || native.calls != 0 || !strings.Contains(string(raw), `"pending_count":0`) {
		t.Fatalf("response=%s err=%v native_calls=%d", raw, err, native.calls)
	}
}

func TestPersonalDictionaryMobileResetUsesGoUnavailableError(t *testing.T) {
	c := wire.New(wire.Options{})
	defer c.Close()
	native := &personalDictionaryRequestEngineFake{answer: []byte(`{"ok":true,"value":{"from":"native"}}`)}
	personalDictionaryRegister(c, &Deps{PersonalDictionaryRequestEngine: native})
	params := dictionaryTestJSON(t, map[string]any{
		"options": map[string]any{"resources": "/r", "user_data": "/u", "cache": "/c", "dictionaries": "/d", "preferences_directory": t.TempDir()},
		"action":  map[string]any{"operation": "reset"},
	})
	raw, err := c.Call(context.Background(), "personal_dictionary_request", params)
	if err != nil || string(raw) != `{"error":"learned-data reset is unavailable on mobile","ok":false}` || native.calls != 0 {
		t.Fatalf("response=%s err=%v native_calls=%d", raw, err, native.calls)
	}
}

func TestPersonalDictionaryMobileEditUsesGoQueue(t *testing.T) {
	directory := t.TempDir()
	c := wire.New(wire.Options{})
	defer c.Close()
	native := &personalDictionaryRequestEngineFake{answer: []byte(`{"ok":true,"value":{"from":"native"}}`)}
	personalDictionaryRegister(c, &Deps{PersonalDictionaryRequestEngine: native})
	params := dictionaryTestJSON(t, map[string]any{
		"options": map[string]any{"resources": "/r", "user_data": "/u", "cache": "/c", "dictionaries": "/d", "preferences_directory": directory},
		"action":  map[string]any{"operation": "edit", "previous": nil, "replacement": map[string]any{"kind": "pinyin", "key": "ni'hao", "value": "你好", "weight": 10}, "request_id": "mobile-edit"},
	})
	raw, err := c.Call(context.Background(), "personal_dictionary_request", params)
	if err != nil || string(raw) != `{"ok":true,"value":{"pending_count":1,"queued":true}}` || native.calls != 0 {
		t.Fatalf("response=%s err=%v native_calls=%d", raw, err, native.calls)
	}
}

func TestPersonalDictionarySyncUsesNativeEngine(t *testing.T) {
	c := wire.New(wire.Options{})
	defer c.Close()
	fake := &personalDictionarySyncEngineFake{answer: []byte(`{"ok":true,"value":{"synchronized":true}}`)}
	personalDictionaryRegister(c, &Deps{PersonalDictionarySyncEngine: fake})
	raw, err := c.Call(context.Background(), "personal_dictionary_sync", []byte(`{"api_version":1,"preferences":{},"preferences_directory":"/prefs","resources":"/r","user_data":"/u","cache":"/c","dictionaries":"/d"}`))
	if err != nil || string(raw) != string(fake.answer) || fake.calls != 1 {
		t.Fatalf("response = %s, calls=%d, err=%v", raw, fake.calls, err)
	}
}

func TestPersonalDictionaryFilteredListUsesEngine(t *testing.T) {
	c := wire.New(wire.Options{})
	defer c.Close()
	personalDictionaryRegister(c, &Deps{PersonalDictionaryEngine: personalDictionaryEngineFake{}})
	raw, err := c.Call(context.Background(), "personal_dictionary_request", []byte(`{"options":{"resources":"/r","user_data":"/u","cache":"/c","dictionaries":"/d"},"action":{"operation":"list","offset":0,"limit":10,"kind":"pinyin","query":"ni","user_only":true}}`))
	if err != nil || string(raw) != `{"ok":true,"value":{"entries":[{"kind":"pinyin","key":"ni'hao","value":"你好","weight":10,"source":"user"}],"has_more":false}}` {
		t.Fatalf("response = %s, err=%v", raw, err)
	}
}

func TestPersonalDictionaryUnsupportedActionStaysInGoBoundary(t *testing.T) {
	c := wire.New(wire.Options{})
	defer c.Close()
	personalDictionaryRegister(c, &Deps{PersonalDictionaryEngine: personalDictionaryEngineFake{}})
	raw, err := c.Call(context.Background(), "personal_dictionary_request", []byte(`{"options":{"resources":"/r","user_data":"/u","cache":"/c","dictionaries":"/d"},"action":{"operation":"browse"}}`))
	if err != nil || string(raw) != `{"error":"invalid dictionary buffer","ok":false}` {
		t.Fatalf("response = %s, err=%v", raw, err)
	}
}

func TestPersonalDictionaryUnknownActionDoesNotFallBackToRust(t *testing.T) {
	c := wire.New(wire.Options{})
	defer c.Close()
	fallback := &personalDictionaryRustRecorder{}
	personalDictionaryRegister(c, &Deps{Rust: fallback})
	raw, err := c.Call(context.Background(), "personal_dictionary_request", []byte(`{"options":{"resources":"/r","user_data":"/u","cache":"/c","dictionaries":"/d"},"action":{"operation":"synthetic_unknown"}}`))
	if err != nil || string(raw) != `{"error":"invalid dictionary buffer","ok":false}` || fallback.called {
		t.Fatalf("response = %s, err=%v rust=%v", raw, err, fallback.called)
	}
}

func TestPersonalDictionaryEngineOwnedActionReportsUnavailableWithoutEngine(t *testing.T) {
	c := wire.New(wire.Options{})
	defer c.Close()
	fallback := &personalDictionaryRustRecorder{}
	personalDictionaryRegister(c, &Deps{Rust: fallback})
	for _, action := range []string{
		`{"operation":"list","offset":0,"limit":10}`,
		`{"operation":"edit","previous":{"kind":"pinyin","key":"ni'hao","value":"你好","weight":10},"replacement":null,"request_id":"synthetic-request"}`,
		`{"operation":"reset"}`,
	} {
		raw, err := c.Call(context.Background(), "personal_dictionary_request", []byte(`{"options":{"resources":"/r","user_data":"/u","cache":"/c","dictionaries":"/d"},"action":`+action+`}`))
		if err != nil || string(raw) != `{"error":"engine_unavailable","ok":false}` {
			t.Fatalf("action %s = %s, err=%v", action, raw, err)
		}
	}
	if fallback.called {
		t.Fatal("Engine-owned action reached the Rust fallback")
	}
}

func TestPersonalDictionarySyncKeepsEngineQueueBehindGoBoundary(t *testing.T) {
	c := wire.New(wire.Options{})
	defer c.Close()
	personalDictionaryRegister(c, &Deps{})
	raw, err := c.Call(context.Background(), "personal_dictionary_sync", []byte(`{"options":{},"action":{"operation":"sync"}}`))
	if err != nil || string(raw) != `{"error":"invalid dictionary buffer","ok":false}` {
		t.Fatalf("response = %s, err=%v", raw, err)
	}
	tooLarge := make([]byte, personalDictionaryRequestLimit+1)
	raw, err = c.Call(context.Background(), "personal_dictionary_sync", tooLarge)
	if err != nil || string(raw) != `{"error":"invalid dictionary buffer","ok":false}` {
		t.Fatalf("oversized response = %s, err=%v", raw, err)
	}
}

func TestPersonalDictionarySyncReportsUnavailableWithoutRust(t *testing.T) {
	c := wire.New(wire.Options{})
	defer c.Close()
	personalDictionaryRegister(c, &Deps{})
	raw, err := c.Call(context.Background(), "personal_dictionary_sync", []byte(`{"options":{},"action":{"operation":"sync"}}`))
	if err != nil || string(raw) != `{"error":"invalid dictionary buffer","ok":false}` {
		t.Fatalf("response = %s, err=%v", raw, err)
	}
}

func TestPersonalDictionarySyncRefreshesIdleQueueInGo(t *testing.T) {
	directory := t.TempDir()
	options := dictionaryTestOptions(t)
	options["preferences_directory"] = directory
	params, err := json.Marshal(options)
	if err != nil {
		t.Fatal(err)
	}
	c := wire.New(wire.Options{})
	defer c.Close()
	fallback := &personalDictionaryRustRecorder{}
	personalDictionaryRegister(c, &Deps{PersonalDictionaryEngine: personalDictionaryEngineFake{}, Rust: fallback})
	raw, err := c.Call(context.Background(), "personal_dictionary_sync", params)
	if err != nil || string(raw) != `{"ok":true,"value":{"applied_count":0,"failed_count":0,"pending_count":0,"snapshot_error":null,"synchronized":true}}` {
		t.Fatalf("response = %s, err=%v", raw, err)
	}
	if fallback.called {
		t.Fatal("idle sync reached Rust")
	}
	data, err := os.ReadFile(filepath.Join(directory, "PersonalDictionary", "sync.json"))
	if err != nil || len(data) == 0 {
		t.Fatalf("sync state = %s, err=%v", data, err)
	}
}

func TestPersonalDictionarySyncAppliesPendingQueueWithGoEngine(t *testing.T) {
	directory := t.TempDir()
	store := personal.New(filepath.Join(directory, "PersonalDictionary"))
	if err := store.Enqueue(nil, &personal.Word{Kind: "pinyin", Key: "ni'hao", Value: "你好", Weight: 10}, "synthetic-request"); err != nil {
		t.Fatal(err)
	}
	options := dictionaryTestOptions(t)
	options["preferences_directory"] = directory
	params, err := json.Marshal(options)
	if err != nil {
		t.Fatal(err)
	}
	fallback := &personalDictionaryRustRecorder{}
	c := wire.New(wire.Options{})
	defer c.Close()
	personalDictionaryRegister(c, &Deps{
		PersonalDictionaryEngine: personalDictionaryEngineFake{},
		AcquireMaintenanceLease: func(string, string, time.Duration) (io.Closer, error) {
			return io.NopCloser(strings.NewReader("")), nil
		},
		Rust: fallback,
	})
	raw, err := c.Call(context.Background(), "personal_dictionary_sync", params)
	if err != nil || string(raw) != `{"ok":true,"value":{"applied_count":1,"failed_count":0,"pending_count":0,"snapshot_error":null,"synchronized":true}}` {
		t.Fatalf("response = %s, err=%v", raw, err)
	}
	if fallback.called {
		t.Fatal("pending sync reached Rust")
	}
	state, err := store.Read()
	if err != nil || state.Requests[0].Status != "applied" {
		t.Fatalf("state = %#v, err=%v", state, err)
	}
}

func TestPersonalDictionarySyncReportsMissingMaintenanceLeaseWithoutRustFallback(t *testing.T) {
	directory := t.TempDir()
	store := personal.New(filepath.Join(directory, "PersonalDictionary"))
	if err := store.Enqueue(nil, &personal.Word{Kind: "pinyin", Key: "ni'hao", Value: "你好", Weight: 10}, "synthetic-request"); err != nil {
		t.Fatal(err)
	}
	options := dictionaryTestOptions(t)
	options["preferences_directory"] = directory
	params, err := json.Marshal(options)
	if err != nil {
		t.Fatal(err)
	}
	fallback := &personalDictionaryRustRecorder{}
	c := wire.New(wire.Options{})
	defer c.Close()
	personalDictionaryRegister(c, &Deps{PersonalDictionaryEngine: personalDictionaryEngineFake{}, Rust: fallback})
	raw, err := c.Call(context.Background(), "personal_dictionary_sync", params)
	if err != nil || string(raw) != `{"error":"dictionary access unavailable","ok":false}` || fallback.called {
		t.Fatalf("response = %s, err=%v, fallback=%v", raw, err, fallback.called)
	}
}

type personalDictionaryRustFake struct{}

func (personalDictionaryRustFake) Call(context.Context, string, []byte) ([]byte, error) {
	return []byte(`{"ok":true,"value":{"from":"rust"}}`), nil
}

type personalDictionaryRustRecorder struct{ called bool }

func (f *personalDictionaryRustRecorder) Call(context.Context, string, []byte) ([]byte, error) {
	f.called = true
	return []byte(`{"ok":true,"value":{"from":"rust"}}`), nil
}

func TestPersonalDictionaryResetWithCollectionsUsesGo(t *testing.T) {
	directory := t.TempDir()
	fallback := &personalDictionaryRustRecorder{}
	c := wire.New(wire.Options{})
	defer c.Close()
	personalDictionaryRegister(c, &Deps{PersonalDictionaryEngine: personalDictionaryEngineFake{}, Rust: fallback})
	raw, err := c.Call(context.Background(), "personal_dictionary_request", []byte(`{"options":{"resources":"/r","user_data":"/u","cache":"/c","dictionaries":"/d","preferences_directory":"`+directory+`"},"action":{"operation":"reset"}}`))
	if err != nil || string(raw) != `{"ok":true,"value":{"collections_requeued":0,"reset":true}}` {
		t.Fatalf("reset = %s, err=%v", raw, err)
	}
	if fallback.called {
		t.Fatal("reset reached the Rust fallback")
	}
}

func TestPersonalDictionaryMalformedGoOwnedRequestsDoNotFallBackToRust(t *testing.T) {
	c := wire.New(wire.Options{})
	defer c.Close()
	fallback := &personalDictionaryRustRecorder{}
	personalDictionaryRegister(c, &Deps{PersonalDictionaryEngine: personalDictionaryEngineFake{}, Rust: fallback})
	for _, params := range [][]byte{
		nil,
		[]byte(`{"options":{"resources":"/r","user_data":"/u","cache":"/c","dictionaries":"/d"}}`),
		[]byte(`{"options":{"resources":"/r","user_data":"/u","cache":"/c","dictionaries":"/d"},"action":{"operation":"list","offset":0,"limit":0}}`),
		[]byte(`{"options":{"resources":"/r","user_data":"/u","cache":"/c","dictionaries":"/d"},"action":{"operation":"edit",}`),
	} {
		raw, err := c.Call(context.Background(), "personal_dictionary_request", params)
		if err != nil || string(raw) != `{"error":"invalid dictionary buffer","ok":false}` || fallback.called {
			t.Fatalf("params=%s raw=%s err=%v fallback=%v", params, raw, err, fallback.called)
		}
	}
}

func TestPersonalDictionaryFailureActionsUseGoQueue(t *testing.T) {
	directory := t.TempDir()
	store := personal.New(filepath.Join(directory, "PersonalDictionary"))
	if err := store.Enqueue(nil, &personal.Word{Kind: "pinyin", Key: "ni", Value: "你", Weight: 1}, "synthetic-request"); err != nil {
		t.Fatal(err)
	}
	state, err := store.Read()
	if err != nil {
		t.Fatal(err)
	}
	state.Requests[0].Status = "failed"
	state.Requests[0].Error = "synthetic failure"
	data, err := sjson.Marshal(state)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(directory, "PersonalDictionary", "sync.json"), data, 0o600); err != nil {
		t.Fatal(err)
	}
	fallback := &personalDictionaryRustRecorder{}
	native := &personalDictionaryRequestEngineFake{answer: []byte(`{"ok":true,"value":{"from":"native"}}`)}
	c := wire.New(wire.Options{})
	defer c.Close()
	personalDictionaryRegister(c, &Deps{Rust: fallback, PersonalDictionaryRequestEngine: native})
	options := `{"resources":"/r","user_data":"/u","cache":"/c","dictionaries":"/d","preferences_directory":"` + directory + `"}`
	for _, operation := range []string{"retry", "dismiss_failure"} {
		raw, callErr := c.Call(context.Background(), "personal_dictionary_request", []byte(`{"options":`+options+`,"action":{"operation":"`+operation+`","request_id":"synthetic-request"}}`))
		want := `{"ok":true,"value":{"pending_count":1}}`
		if operation == "dismiss_failure" {
			want = `{"ok":true,"value":{"pending_count":0}}`
		}
		if callErr != nil || fallback.called || native.calls != 0 || string(raw) != want {
			t.Fatalf("%s response=%s err=%v rust=%v native_calls=%d", operation, raw, callErr, fallback.called, native.calls)
		}
		if operation == "retry" {
			state, err := store.Read()
			if err != nil || len(state.Requests) != 1 || state.Requests[0].Status != "pending" {
				t.Fatalf("retry state=%#v err=%v", state, err)
			}
			state.Requests[0].Status = "failed"
			data, err := sjson.Marshal(state)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(directory, "PersonalDictionary", "sync.json"), data, 0o600); err != nil {
				t.Fatal(err)
			}
		}
	}
}

func TestPersonalDictionaryExportUsesGoQueueSnapshot(t *testing.T) {
	directory := t.TempDir()
	store := personal.New(filepath.Join(directory, "PersonalDictionary"))
	state := personal.State{Version: 1, Requests: []personal.Request{}, Entries: []personal.Word{
		{Kind: "pinyin", Key: "ni'hao", Value: "你好", Weight: 10},
		{Kind: "english", Key: "ime", Value: "输入法", Weight: 2},
		{Kind: "pinyin", Key: "shi", Value: "是", Weight: 8},
	}, RefreshID: "synthetic-refresh"}
	data, err := sjson.Marshal(state)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(directory, "PersonalDictionary"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(directory, "PersonalDictionary", "sync.json"), data, 0o600); err != nil {
		t.Fatal(err)
	}
	_ = store
	c := wire.New(wire.Options{})
	defer c.Close()
	fallback := &personalDictionaryRustRecorder{}
	personalDictionaryRegister(c, &Deps{Rust: fallback})
	options := `{"resources":"/r","user_data":"/u","cache":"/c","dictionaries":"/d","preferences_directory":"` + directory + `"}`
	raw, callErr := c.Call(context.Background(), "personal_dictionary_request", []byte(`{"options":`+options+`,"action":{"operation":"export","kind":"pinyin","format":"standard","offset":0,"limit":1}}`))
	if callErr != nil || fallback.called || string(raw) != `{"ok":true,"value":{"has_more":true,"text":"你好\tni'hao\t10\n"}}` {
		t.Fatalf("export response=%s err=%v rust=%v", raw, callErr, fallback.called)
	}
	raw, callErr = c.Call(context.Background(), "personal_dictionary_request", []byte(`{"options":`+options+`,"action":{"operation":"export","kind":"pinyin","format":"windows","offset":1,"limit":10}}`))
	if callErr != nil || string(raw) != `{"ok":true,"value":{"has_more":false,"text":"shi\t是\t8\n"}}` {
		t.Fatalf("windows export response=%s err=%v", raw, callErr)
	}
}

func TestPersonalDictionaryImportPersonalUsesGoQueueForCanonicalEntries(t *testing.T) {
	directory := t.TempDir()
	fallback := &personalDictionaryRustRecorder{}
	native := &personalDictionaryRequestEngineFake{answer: []byte(`{"ok":true,"value":{"from":"native"}}`)}
	c := wire.New(wire.Options{})
	defer c.Close()
	personalDictionaryRegister(c, &Deps{Rust: fallback, PersonalDictionaryRequestEngine: native})
	options := `{"resources":"/r","user_data":"/u","cache":"/c","dictionaries":"/d","preferences_directory":"` + directory + `"}`
	file := `{"format":"msime-personal-dictionary","version":1,"entries":[{"kind":"pinyin","key":"ni'hao","value":"你好","weight":100},{"kind":"english","key":"ime","value":"输入法","weight":2}]}`
	raw, err := c.Call(context.Background(), "personal_dictionary_request", []byte(`{"options":`+options+`,"action":{"operation":"import_personal","text":`+strconv.Quote(file)+`,"request_id":"synthetic-import"}}`))
	if err != nil || fallback.called || native.calls != 0 || string(raw) != `{"ok":true,"value":{"pending_count":2,"queued":true}}` {
		t.Fatalf("response=%s err=%v rust=%v native_calls=%d", raw, err, fallback.called, native.calls)
	}
	state, err := personal.New(filepath.Join(directory, "PersonalDictionary")).Read()
	if err != nil || len(state.Requests) != 2 || state.Requests[0].Status != "pending" {
		t.Fatalf("state=%#v err=%v", state, err)
	}
}

func TestPersonalDictionaryQueueEditUsesGoQueueForCanonicalEntries(t *testing.T) {
	directory := t.TempDir()
	fallback := &personalDictionaryRustRecorder{}
	c := wire.New(wire.Options{})
	defer c.Close()
	personalDictionaryRegister(c, &Deps{Rust: fallback})
	options := `{"resources":"/r","user_data":"/u","cache":"/c","dictionaries":"/d","preferences_directory":"` + directory + `"}`
	raw, err := c.Call(context.Background(), "personal_dictionary_request", []byte(`{"options":`+options+`,"action":{"operation":"queue_edit","previous":null,"replacement":{"kind":"pinyin","key":"ni'hao","value":"你好","weight":100},"request_id":"synthetic-edit"}}`))
	if err != nil || fallback.called || string(raw) != `{"ok":true,"value":{"pending_count":1,"queued":true}}` {
		t.Fatalf("response=%s err=%v rust=%v", raw, err, fallback.called)
	}
}

func TestPersonalDictionaryImportTextUsesGoParserAndQueue(t *testing.T) {
	directory := t.TempDir()
	fallback := &personalDictionaryRustRecorder{}
	c := wire.New(wire.Options{})
	defer c.Close()
	personalDictionaryRegister(c, &Deps{Rust: fallback})
	options := `{"resources":"/r","user_data":"/u","cache":"/c","dictionaries":"/d","preferences_directory":"` + directory + `"}`
	text := "水杉\tshui'shan\t100\n坏行\tbad key\t100\n"
	raw, err := c.Call(context.Background(), "personal_dictionary_request", []byte(`{"options":`+options+`,"action":{"operation":"import","kind":"pinyin","format":"standard","text":`+strconv.Quote(text)+`,"request_id":"synthetic-text"}}`))
	if err != nil || fallback.called || !strings.Contains(string(raw), `"queued":true`) || !strings.Contains(string(raw), `"failed":1`) {
		t.Fatalf("response=%s err=%v rust=%v", raw, err, fallback.called)
	}
}

func TestPersonalDictionarySyncReportsEngineUnavailableWithoutRustFallback(t *testing.T) {
	directory := t.TempDir()
	options := dictionaryTestOptions(t)
	options["preferences_directory"] = directory
	params, err := json.Marshal(options)
	if err != nil {
		t.Fatal(err)
	}
	fallback := &personalDictionaryRustRecorder{}
	c := wire.New(wire.Options{})
	defer c.Close()
	personalDictionaryRegister(c, &Deps{Rust: fallback})
	raw, err := c.Call(context.Background(), "personal_dictionary_sync", params)
	if err != nil || string(raw) != `{"error":"dictionary access unavailable","ok":false}` || fallback.called {
		t.Fatalf("response = %s, err=%v, fallback=%v", raw, err, fallback.called)
	}
}

func TestPersonalDictionarySyncReportsStateReadFailureWithoutRustFallback(t *testing.T) {
	directory := t.TempDir()
	personalPath := filepath.Join(directory, "PersonalDictionary")
	if err := os.WriteFile(personalPath, []byte("synthetic-file"), 0o600); err != nil {
		t.Fatal(err)
	}
	options := dictionaryTestOptions(t)
	options["preferences_directory"] = directory
	params, err := json.Marshal(options)
	if err != nil {
		t.Fatal(err)
	}
	fallback := &personalDictionaryRustRecorder{}
	c := wire.New(wire.Options{})
	defer c.Close()
	personalDictionaryRegister(c, &Deps{PersonalDictionaryEngine: personalDictionaryEngineFake{}, Rust: fallback})
	raw, err := c.Call(context.Background(), "personal_dictionary_sync", params)
	if err != nil || string(raw) != `{"error":"dictionary access unavailable","ok":false}` || fallback.called {
		t.Fatalf("response = %s, err=%v, fallback=%v", raw, err, fallback.called)
	}
}
