package svc

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"msime/core/dictionary/personal"
	"msime/core/dictionary/scel"
	"msime/core/dictionary/scel/sceltest"
	"msime/core/wire"
)

type dictionaryCollectionsEngineFake struct {
	answer []byte
	calls  int
}

func (f *dictionaryCollectionsEngineFake) DictionaryCollections([]byte) ([]byte, error) {
	f.calls++
	return f.answer, nil
}

// dictionaryCollectionsOptionsFor 是一份能通过 Rust HostOptions 解析与校验的选项；偏好用出厂值，目录由调用方给。
func dictionaryCollectionsOptionsFor(t *testing.T, directory string) map[string]any {
	t.Helper()
	options := dictionaryTestOptions(t)
	options["preferences_directory"] = directory
	return options
}

func dictionaryCollectionsRequestJSON(t *testing.T, directory string, action map[string]any) []byte {
	t.Helper()
	return dictionaryTestJSON(t, map[string]any{"options": dictionaryCollectionsOptionsFor(t, directory), "action": action})
}

func dictionaryCollectionsCall(t *testing.T, c *wire.Core, directory string, action map[string]any) []byte {
	t.Helper()
	raw, err := c.Call(context.Background(), "dictionary_collections", dictionaryCollectionsRequestJSON(t, directory, action))
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestDictionaryCollectionsUsesNativeEngine(t *testing.T) {
	c := wire.New(wire.Options{})
	defer c.Close()
	fake := &dictionaryCollectionsEngineFake{answer: []byte(`{"ok":true,"value":{"native":true}}`)}
	dictionaryCollectionsRegister(c, &Deps{DictionaryCollectionsEngine: fake})
	raw, err := c.Call(context.Background(), "dictionary_collections", []byte(`{"options":{},"action":{"operation":"load"}}`))
	if err != nil || string(raw) != string(fake.answer) || fake.calls != 1 {
		t.Fatalf("response=%s calls=%d err=%v", raw, fake.calls, err)
	}
}

// dictionaryCollectionsCreatedID 取出 create 或 import 之后视图里唯一集合的 id。
func dictionaryCollectionsCreatedID(t *testing.T, raw []byte) string {
	t.Helper()
	var envelope struct {
		Value struct {
			Collections []struct {
				ID string `json:"id"`
			} `json:"collections"`
		} `json:"value"`
	}
	if err := json.Unmarshal(raw, &envelope); err != nil || len(envelope.Value.Collections) != 1 {
		t.Fatalf("create = %s, err=%v", raw, err)
	}
	return envelope.Value.Collections[0].ID
}

func dictionaryCollectionsEntry(kind, key, value string, weight int64) map[string]any {
	return map[string]any{"kind": kind, "key": key, "value": value, "weight": weight}
}

func TestDictionaryCollectionsLoadUsesGo(t *testing.T) {
	directory := t.TempDir()
	c := wire.New(wire.Options{})
	defer c.Close()
	dictionaryCollectionsRegister(c, &Deps{})
	raw := dictionaryCollectionsCall(t, c, filepath.ToSlash(directory), map[string]any{"operation": "load"})
	if string(raw) != `{"ok":true,"value":{"collections":[],"formats":["txt","standard","windows","hans","rime","gboard","scel"],"outbox_pending":0}}` {
		t.Fatalf("response = %s", raw)
	}
}

func TestDictionaryCollectionsSynchronizeUsesGoEngine(t *testing.T) {
	directory := t.TempDir()
	fallback := &dictionaryCollectionsRustRecorder{}
	c := wire.New(wire.Options{})
	defer c.Close()
	dictionaryCollectionsRegister(c, &Deps{
		PersonalDictionaryEngine: personalDictionaryEngineFake{},
		AcquireMaintenanceLease: func(string, string, time.Duration) (io.Closer, error) {
			return io.NopCloser(strings.NewReader("")), nil
		},
		Rust: fallback,
	})
	raw := dictionaryCollectionsCall(t, c, directory, map[string]any{"operation": "synchronize"})
	var envelope struct {
		OK    bool           `json:"ok"`
		Value map[string]any `json:"value"`
	}
	if err := json.Unmarshal(raw, &envelope); err != nil || !envelope.OK || envelope.Value["synchronized"] != true || envelope.Value["pending_count"] != float64(0) || envelope.Value["sent"] != float64(0) || fallback.called {
		t.Fatalf("synchronize = %s, err=%v, fallback=%v", raw, err, fallback.called)
	}
}

func TestDictionaryCollectionsSynchronizeRequiresGoEngine(t *testing.T) {
	directory := t.TempDir()
	fallback := &dictionaryCollectionsRustRecorder{}
	c := wire.New(wire.Options{})
	defer c.Close()
	dictionaryCollectionsRegister(c, &Deps{Rust: fallback})
	raw := dictionaryCollectionsCall(t, c, directory, map[string]any{"operation": "synchronize"})
	if string(raw) != `{"error":"dictionary access unavailable","ok":false}` || fallback.called {
		t.Fatalf("synchronize = %s, fallback=%v", raw, fallback.called)
	}
}

func TestDictionaryCollectionsSynchronizeAppliesPersonalQueue(t *testing.T) {
	directory := t.TempDir()
	store := personal.New(filepath.Join(directory, "PersonalDictionary"))
	if err := store.Enqueue(nil, &personal.Word{Kind: "pinyin", Key: "ni'hao", Value: "你好", Weight: 10}, "synthetic-collection-sync"); err != nil {
		t.Fatal(err)
	}
	fallback := &dictionaryCollectionsRustRecorder{}
	c := wire.New(wire.Options{})
	defer c.Close()
	dictionaryCollectionsRegister(c, &Deps{
		PersonalDictionaryEngine: personalDictionaryEngineFake{},
		AcquireMaintenanceLease: func(string, string, time.Duration) (io.Closer, error) {
			return io.NopCloser(strings.NewReader("")), nil
		},
		Rust: fallback,
	})
	raw := dictionaryCollectionsCall(t, c, directory, map[string]any{"operation": "synchronize"})
	var envelope struct {
		Value map[string]any `json:"value"`
	}
	if err := json.Unmarshal(raw, &envelope); err != nil || envelope.Value["applied_count"] != float64(1) || envelope.Value["pending_count"] != float64(0) || fallback.called {
		t.Fatalf("synchronize = %s, err=%v, fallback=%v", raw, err, fallback.called)
	}
}

func TestDictionaryCollectionsMutationsFallBackToRust(t *testing.T) {
	c := wire.New(wire.Options{})
	defer c.Close()
	dictionaryCollectionsRegister(c, &Deps{Rust: dictionaryCollectionsRustFake{}})
	raw, err := c.Call(context.Background(), "dictionary_collections", []byte(`{"options":{"preferences_directory":"/state"},"action":{"operation":"create"}}`))
	if err != nil || string(raw) != `{"ok":true,"value":{"from":"rust"}}` {
		t.Fatalf("response = %s, err=%v", raw, err)
	}
}

func TestDictionaryCollectionsInvalidOptionsMatchRust(t *testing.T) {
	directory := t.TempDir()
	c := wire.New(wire.Options{})
	defer c.Close()
	dictionaryCollectionsRegister(c, &Deps{Rust: dictionaryCollectionsRustFake{}})
	cases := []struct {
		name    string
		options func() map[string]any
		error   string
	}{
		{
			name: "版本不是 1",
			options: func() map[string]any {
				options := dictionaryCollectionsOptionsFor(t, directory)
				options["api_version"] = 0
				return options
			},
			error: "unsupported host API version",
		},
		{
			name: "不在版本表里的 edition",
			options: func() map[string]any {
				options := dictionaryCollectionsOptionsFor(t, directory)
				options["edition"] = "unknown"
				return options
			},
			error: "collections_invalid",
		},
		{
			name: "目录是相对路径",
			options: func() map[string]any {
				options := dictionaryCollectionsOptionsFor(t, directory)
				options["preferences_directory"] = "state"
				return options
			},
			error: "personal dictionary shared directory unavailable",
		},
		{
			name: "没有目录",
			options: func() map[string]any {
				options := dictionaryCollectionsOptionsFor(t, directory)
				delete(options, "preferences_directory")
				return options
			},
			error: "personal dictionary shared directory unavailable",
		},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			raw, err := c.Call(context.Background(), "dictionary_collections", dictionaryTestJSON(t, map[string]any{"options": test.options(), "action": map[string]any{"operation": "load"}}))
			if err != nil || bytes.Contains(raw, []byte(`"from":"rust"`)) || string(raw) != `{"error":"`+test.error+`","ok":false}` {
				t.Fatalf("answer = %s, err=%v", raw, err)
			}
		})
	}
	// 解析不了的选项（多成员、缺偏好、类型不对）整份交回 Rust，由 Rust 的入口给出正式答复；Go 不能自己扯平。
	for _, options := range []func() map[string]any{
		func() map[string]any {
			options := dictionaryCollectionsOptionsFor(t, directory)
			options["extra"] = 1
			return options
		},
		func() map[string]any {
			options := dictionaryCollectionsOptionsFor(t, directory)
			delete(options, "preferences")
			return options
		},
		func() map[string]any {
			options := dictionaryCollectionsOptionsFor(t, directory)
			options["preferences"] = map[string]any{}
			return options
		},
		func() map[string]any {
			options := dictionaryCollectionsOptionsFor(t, directory)
			options["api_version"] = "1"
			return options
		},
	} {
		raw, err := c.Call(context.Background(), "dictionary_collections", dictionaryTestJSON(t, map[string]any{"options": options(), "action": map[string]any{"operation": "load"}}))
		if err != nil || string(raw) != `{"ok":true,"value":{"from":"rust"}}` {
			t.Fatalf("forwarded = %s, err=%v", raw, err)
		}
	}
	// 出厂选项在同一个目录上仍然走 Go。
	raw := dictionaryCollectionsCall(t, c, directory, map[string]any{"operation": "load"})
	if bytes.Contains(raw, []byte(`"from":"rust"`)) || !bytes.Contains(raw, []byte(`"ok":true`)) {
		t.Fatalf("valid options = %s", raw)
	}
}

func TestDictionaryCollectionsThirdPartyMatchesUsesGo(t *testing.T) {
	directory := t.TempDir()
	c := wire.New(wire.Options{})
	defer c.Close()
	dictionaryCollectionsRegister(c, &Deps{})
	raw := dictionaryCollectionsCall(t, c, directory, map[string]any{"operation": "third_party_matches", "entries": []any{}})
	if string(raw) != `{"ok":true,"value":{"collections":[],"formats":["txt","standard","windows","hans","rime","gboard","scel"],"outbox_pending":0,"third_party_matches":[]}}` {
		t.Fatalf("response = %s", raw)
	}
}

func TestDictionaryCollectionsUnknownOperationIsRejectedWithoutRust(t *testing.T) {
	directory := t.TempDir()
	c := wire.New(wire.Options{})
	defer c.Close()
	fallback := &dictionaryCollectionsRustRecorder{}
	dictionaryCollectionsRegister(c, &Deps{Rust: fallback})
	raw, err := c.Call(context.Background(), "dictionary_collections", dictionaryCollectionsRequestJSON(t, directory, map[string]any{
		"operation": "future_operation",
	}))
	if err != nil || string(raw) != `{"error":"collections_invalid","ok":false}` || fallback.called {
		t.Fatalf("unknown operation = %s, err=%v, fallback=%v", raw, err, fallback.called)
	}
}

func TestDictionaryCollectionsMissingOperationIsRejectedWithoutRust(t *testing.T) {
	directory := t.TempDir()
	c := wire.New(wire.Options{})
	defer c.Close()
	fallback := &dictionaryCollectionsRustRecorder{}
	dictionaryCollectionsRegister(c, &Deps{Rust: fallback})
	raw, err := c.Call(context.Background(), "dictionary_collections", dictionaryCollectionsRequestJSON(t, directory, map[string]any{}))
	if err != nil || string(raw) != `{"error":"collections_invalid","ok":false}` || fallback.called {
		t.Fatalf("missing operation = %s, err=%v, fallback=%v", raw, err, fallback.called)
	}
}

func TestDictionaryCollectionsQueueWordsUsesGo(t *testing.T) {
	directory := t.TempDir()
	c := wire.New(wire.Options{})
	defer c.Close()
	dictionaryCollectionsRegister(c, &Deps{Rust: dictionaryCollectionsRustFake{}})
	raw := dictionaryCollectionsCall(t, c, directory, map[string]any{
		"operation": "queue_words",
		"entries": []any{
			dictionaryCollectionsEntry("pinyin", "ni'hao", "你好", 1),
			dictionaryCollectionsEntry("pinyin", "", "无效", 1),
		},
	})
	if bytes.Contains(raw, []byte(`"from":"rust"`)) || !bytes.Contains(raw, []byte(`"queued":1`)) || !bytes.Contains(raw, []byte(`"outbox_pending":1`)) {
		t.Fatalf("response = %s", raw)
	}
}

func TestDictionaryCollectionsFlushUsesGoForUnownedWords(t *testing.T) {
	directory := t.TempDir()
	c := wire.New(wire.Options{})
	defer c.Close()
	dictionaryCollectionsRegister(c, &Deps{Rust: dictionaryCollectionsRustFake{}})
	dictionaryCollectionsCall(t, c, directory, map[string]any{
		"operation": "queue_words",
		"entries":   []any{dictionaryCollectionsEntry("pinyin", "ni'hao", "你好", 1)},
	})
	raw := dictionaryCollectionsCall(t, c, directory, map[string]any{"operation": "flush"})
	if bytes.Contains(raw, []byte(`"from":"rust"`)) || !bytes.Contains(raw, []byte(`"sent":1`)) || !bytes.Contains(raw, []byte(`"outbox_pending":0`)) {
		t.Fatalf("flush = %s", raw)
	}
}

func TestDictionaryCollectionsFlushUsesGoForCollectionWords(t *testing.T) {
	directory := t.TempDir()
	c := wire.New(wire.Options{})
	defer c.Close()
	dictionaryCollectionsRegister(c, &Deps{Rust: dictionaryCollectionsRustFake{}})
	id := dictionaryCollectionsCreatedID(t, dictionaryCollectionsCall(t, c, directory, map[string]any{"operation": "create", "name": "集合", "kind": "pinyin"}))
	dictionaryCollectionsCall(t, c, directory, map[string]any{"operation": "set_enabled", "id": id, "enabled": false})
	outbox := `{"operations":[{"op":"add","collection":"` + id + `","word":{"kind":"pinyin","key":"ni'hao","value":"你好","weight":1}}]}`
	if err := os.WriteFile(filepath.Join(directory, "DictionaryCollections", "outbox.json"), []byte(outbox), 0o600); err != nil {
		t.Fatal(err)
	}
	raw := dictionaryCollectionsCall(t, c, directory, map[string]any{"operation": "flush"})
	if bytes.Contains(raw, []byte(`"from":"rust"`)) || !bytes.Contains(raw, []byte(`"sent":1`)) {
		t.Fatalf("flush = %s", raw)
	}
}

func TestDictionaryCollectionsCreateUsesGo(t *testing.T) {
	directory := t.TempDir()
	c := wire.New(wire.Options{})
	defer c.Close()
	dictionaryCollectionsRegister(c, &Deps{})
	raw := dictionaryCollectionsCall(t, c, directory, map[string]any{"operation": "create", "name": "合成词库", "kind": "pinyin"})
	if string(raw) == `{"ok":true,"value":{"from":"rust"}}` || !bytes.Contains(raw, []byte(`"name":"合成词库"`)) {
		t.Fatalf("response = %s", raw)
	}
}

func TestDictionaryCollectionsRenameUsesGo(t *testing.T) {
	directory := t.TempDir()
	c := wire.New(wire.Options{})
	defer c.Close()
	dictionaryCollectionsRegister(c, &Deps{})
	id := dictionaryCollectionsCreatedID(t, dictionaryCollectionsCall(t, c, directory, map[string]any{"operation": "create", "name": "旧名称", "kind": "pinyin"}))
	raw := dictionaryCollectionsCall(t, c, directory, map[string]any{"operation": "rename", "id": id, "name": "新名称"})
	if !bytes.Contains(raw, []byte(`"name":"新名称"`)) {
		t.Fatalf("rename = %s", raw)
	}
}

func TestDictionaryCollectionsSetEnabledUsesGoForEmptyCollection(t *testing.T) {
	directory := t.TempDir()
	c := wire.New(wire.Options{})
	defer c.Close()
	dictionaryCollectionsRegister(c, &Deps{})
	id := dictionaryCollectionsCreatedID(t, dictionaryCollectionsCall(t, c, directory, map[string]any{"operation": "create", "name": "切换", "kind": "pinyin"}))
	raw := dictionaryCollectionsCall(t, c, directory, map[string]any{"operation": "set_enabled", "id": id, "enabled": false})
	if !bytes.Contains(raw, []byte(`"enabled":false`)) {
		t.Fatalf("set_enabled = %s", raw)
	}
}

func TestDictionaryCollectionsAddWordsUsesGoForDisabledCollection(t *testing.T) {
	directory := t.TempDir()
	c := wire.New(wire.Options{})
	defer c.Close()
	dictionaryCollectionsRegister(c, &Deps{})
	id := dictionaryCollectionsCreatedID(t, dictionaryCollectionsCall(t, c, directory, map[string]any{"operation": "create", "name": "禁用词库", "kind": "pinyin"}))
	dictionaryCollectionsCall(t, c, directory, map[string]any{"operation": "set_enabled", "id": id, "enabled": false})
	raw := dictionaryCollectionsCall(t, c, directory, map[string]any{
		"operation": "add_words", "id": id,
		"entries": []any{dictionaryCollectionsEntry("pinyin", "ni'hao", "你好", 1)},
	})
	if !bytes.Contains(raw, []byte(`"entry_count":1`)) {
		t.Fatalf("add = %s", raw)
	}
}

func TestDictionaryCollectionsEnabledMutationsUseGo(t *testing.T) {
	directory := t.TempDir()
	c := wire.New(wire.Options{})
	defer c.Close()
	dictionaryCollectionsRegister(c, &Deps{Rust: dictionaryCollectionsRustFake{}})
	id := dictionaryCollectionsCreatedID(t, dictionaryCollectionsCall(t, c, directory, map[string]any{"operation": "create", "name": "启用词库", "kind": "pinyin"}))
	entry := []any{dictionaryCollectionsEntry("pinyin", "ni'hao", "你好", 1)}
	added := dictionaryCollectionsCall(t, c, directory, map[string]any{"operation": "add_words", "id": id, "entries": entry})
	if bytes.Contains(added, []byte(`"from":"rust"`)) || !bytes.Contains(added, []byte(`"entry_count":1`)) {
		t.Fatalf("add = %s", added)
	}
	removed := dictionaryCollectionsCall(t, c, directory, map[string]any{"operation": "remove_words", "id": id, "entries": entry})
	if bytes.Contains(removed, []byte(`"from":"rust"`)) || !bytes.Contains(removed, []byte(`"entry_count":0`)) {
		t.Fatalf("remove = %s", removed)
	}
}

type dictionaryCollectionsRustFake struct{}

func (dictionaryCollectionsRustFake) Call(context.Context, string, []byte) ([]byte, error) {
	return []byte(`{"ok":true,"value":{"from":"rust"}}`), nil
}

type dictionaryCollectionsRustRecorder struct {
	called bool
}

func (r *dictionaryCollectionsRustRecorder) Call(context.Context, string, []byte) ([]byte, error) {
	r.called = true
	return []byte(`{"ok":true,"value":{"from":"rust"}}`), nil
}

func TestDictionaryCollectionsImportTextUsesGo(t *testing.T) {
	directory := t.TempDir()
	c := wire.New(wire.Options{})
	defer c.Close()
	dictionaryCollectionsRegister(c, &Deps{Rust: dictionaryCollectionsRustFake{}})
	raw := dictionaryCollectionsCall(t, c, directory, map[string]any{
		"operation": "import", "name": "导入词库", "kind": "pinyin", "format": "standard", "text": "你好\tni'hao\n",
	})
	if bytes.Contains(raw, []byte(`"from":"rust"`)) || !bytes.Contains(raw, []byte(`"imported":1`)) {
		t.Fatalf("import = %s", raw)
	}
}

func TestDictionaryCollectionsImportSpecialFormatsKeepRustBoundary(t *testing.T) {
	c := wire.New(wire.Options{})
	defer c.Close()
	dictionaryCollectionsRegister(c, &Deps{Rust: dictionaryCollectionsRustFake{}})
	raw, err := c.Call(context.Background(), "dictionary_collections", []byte(`{"options":{"api_version":1,"preferences_directory":"/state"},"action":{"operation":"import","name":"导入词库","kind":"pinyin","format":"hans","text":"你好"}}`))
	if err != nil || string(raw) != `{"ok":true,"value":{"from":"rust"}}` {
		t.Fatalf("hans import = %s, err=%v", raw, err)
	}
}

type dictionaryCollectionsHansEngineFake struct{}

func (dictionaryCollectionsHansEngineFake) DictionaryHansEntries([]byte, string) (json.RawMessage, error) {
	return json.RawMessage(`{"entries":[{"kind":"pinyin","key":"ni'hao","value":"你好","weight":10000} ]}`), nil
}

func TestDictionaryCollectionsImportHansUsesGoEngine(t *testing.T) {
	directory := t.TempDir()
	c := wire.New(wire.Options{})
	defer c.Close()
	dictionaryCollectionsRegister(c, &Deps{DictionaryHansEngine: dictionaryCollectionsHansEngineFake{}, Rust: dictionaryCollectionsRustFake{}})
	raw := dictionaryCollectionsCall(t, c, directory, map[string]any{
		"operation": "import", "name": "汉字词库", "kind": "pinyin", "format": "hans", "text": "你好\n",
	})
	if bytes.Contains(raw, []byte(`"from":"rust"`)) || !bytes.Contains(raw, []byte(`"format":"hans"`)) || !bytes.Contains(raw, []byte(`"imported":1`)) {
		t.Fatalf("hans import = %s", raw)
	}
}

func TestDictionaryCollectionsImportHansReportsUnavailableWithoutEngine(t *testing.T) {
	directory := t.TempDir()
	c := wire.New(wire.Options{})
	defer c.Close()
	fallback := &dictionaryCollectionsRustRecorder{}
	dictionaryCollectionsRegister(c, &Deps{Rust: fallback})
	raw, err := c.Call(context.Background(), "dictionary_collections", dictionaryCollectionsRequestJSON(t, directory, map[string]any{
		"operation": "import", "name": "汉字词库", "kind": "pinyin", "format": "hans", "text": "你好",
	}))
	if err != nil || string(raw) != `{"error":"engine_unavailable","ok":false}` || fallback.called {
		t.Fatalf("hans response = %s, err=%v, fallback=%v", raw, err, fallback.called)
	}
}

type dictionaryCollectionsPartialHansEngineFake struct{}

func (dictionaryCollectionsPartialHansEngineFake) DictionaryHansEntries([]byte, string) (json.RawMessage, error) {
	return json.RawMessage(`{"entries":[{"kind":"pinyin","key":"ni'hao","value":"你好","weight":10000}]}`), nil
}

func TestDictionaryCollectionsImportHansReportsEngineErrorForPartialResult(t *testing.T) {
	directory := t.TempDir()
	c := wire.New(wire.Options{})
	defer c.Close()
	fallback := &dictionaryCollectionsRustRecorder{}
	dictionaryCollectionsRegister(c, &Deps{DictionaryHansEngine: dictionaryCollectionsPartialHansEngineFake{}, Rust: fallback})
	raw, err := c.Call(context.Background(), "dictionary_collections", dictionaryCollectionsRequestJSON(t, directory, map[string]any{
		"operation": "import", "name": "汉字词库", "kind": "pinyin", "format": "hans", "text": "你好\n世界",
	}))
	if err != nil || string(raw) != `{"error":"engine_error","ok":false}` || fallback.called {
		t.Fatalf("partial hans response = %s, err=%v, fallback=%v", raw, err, fallback.called)
	}
}

func TestDictionaryCollectionsImportSCELUsesGo(t *testing.T) {
	directory := t.TempDir()
	c := wire.New(wire.Options{})
	defer c.Close()
	dictionaryCollectionsRegister(c, &Deps{})
	raw := dictionaryCollectionsCall(t, c, directory, map[string]any{
		"operation": "import", "name": "细胞词库", "kind": "pinyin", "format": "scel",
		"bytes_base64": sceltest.Base64([]sceltest.Group{
			{Reading: []string{"ni", "hao"}, Words: []string{"你好"}},
			{Reading: []string{"shi", "jie"}, Words: []string{"世界"}},
		}),
	})
	if bytes.Contains(raw, []byte(`"from":"rust"`)) || !bytes.Contains(raw, []byte(`"format":"scel"`)) || !bytes.Contains(raw, []byte(`"imported":2`)) || !bytes.Contains(raw, []byte(`"entry_count":2`)) {
		t.Fatalf("scel import = %s", raw)
	}
}

func TestDictionaryCollectionsInstallCommunityUsesGo(t *testing.T) {
	directory := t.TempDir()
	c := wire.New(wire.Options{})
	defer c.Close()
	dictionaryCollectionsRegister(c, &Deps{Rust: dictionaryCollectionsRustFake{}})
	raw := dictionaryCollectionsCall(t, c, directory, map[string]any{
		"operation": "install_community",
		"resource": map[string]any{
			"id": "11111111-1111-4111-8111-111111111111", "kind": "dictionary", "name": "社区词库",
			"description": "合成描述", "author": "合成作者", "revision": 1, "saves": 0, "saved": false, "owned": false, "rating_count": 0, "rating_average": 0, "my_rating": 0,
			"content": map[string]any{"entries": []any{
				map[string]any{"kind": "pinyin", "code": "NI'HAO", "word": "你好", "weight": 1},
			}},
		},
	})
	if bytes.Contains(raw, []byte(`"from":"rust"`)) || !bytes.Contains(raw, []byte(`"type":"community"`)) || !bytes.Contains(raw, []byte(`"entry_count":1`)) {
		t.Fatalf("install community = %s", raw)
	}
}

func TestDictionaryCollectionsInstallCommunityRejectsInvalidResourceWithoutRust(t *testing.T) {
	directory := t.TempDir()
	c := wire.New(wire.Options{})
	defer c.Close()
	fallback := &dictionaryCollectionsRustRecorder{}
	dictionaryCollectionsRegister(c, &Deps{Rust: fallback})
	raw := dictionaryCollectionsCall(t, c, directory, map[string]any{
		"operation": "install_community",
		"resource": map[string]any{
			"id": "11111111-1111-4111-8111-111111111111", "kind": "reply", "name": "错误资源",
			"description": "合成描述", "author": "合成作者", "revision": 1, "saves": 0, "saved": false, "owned": false, "rating_count": 0, "rating_average": 0, "my_rating": 0,
			"content": map[string]any{"prompt": "合成提示"},
		},
	})
	if string(raw) != `{"error":"collections_invalid","ok":false}` || fallback.called {
		t.Fatalf("invalid resource = %s, fallback=%v", raw, fallback.called)
	}
}

func TestDictionaryCollectionsImportRejectsRequestShapes(t *testing.T) {
	directory := t.TempDir()
	c := wire.New(wire.Options{})
	defer c.Close()
	dictionaryCollectionsRegister(c, &Deps{Rust: dictionaryCollectionsRustFake{}})
	cases := []struct {
		name   string
		action map[string]any
		error  string
	}{
		{
			name:   "别的格式带着字节",
			action: map[string]any{"operation": "import", "name": "词库", "kind": "pinyin", "format": "standard", "text": "你好\tni'hao\n", "bytes_base64": "QQ=="},
			error:  "unsupported_format",
		},
		{
			name:   "细胞词库同时带着文本",
			action: map[string]any{"operation": "import", "name": "词库", "kind": "pinyin", "format": "scel", "text": "你好", "bytes_base64": "QQ=="},
			error:  "collections_invalid",
		},
		{
			name:   "细胞词库只带文本",
			action: map[string]any{"operation": "import", "name": "词库", "kind": "pinyin", "format": "scel", "text": "你好\tni'hao\n"},
			error:  "collections_invalid",
		},
		{
			name:   "既没有文本也没有字节",
			action: map[string]any{"operation": "import", "name": "词库", "kind": "pinyin", "format": "standard"},
			error:  "collections_invalid",
		},
		{
			name:   "文本是空串",
			action: map[string]any{"operation": "import", "name": "词库", "kind": "pinyin", "format": "standard", "text": ""},
			error:  "import_empty",
		},
		{
			name:   "多一个成员",
			action: map[string]any{"operation": "import", "name": "词库", "kind": "pinyin", "format": "standard", "text": "你好\tni'hao\n", "extra": 1},
			error:  "collections_invalid",
		},
		{
			name:   "没有 name 的新集合",
			action: map[string]any{"operation": "import", "kind": "pinyin", "format": "standard", "text": "你好\tni'hao\n"},
			error:  "collections_name_invalid",
		},
		{
			name:   "id 不是 uuid",
			action: map[string]any{"operation": "import", "id": "not-a-uuid", "kind": "pinyin", "format": "standard", "text": "你好\tni'hao\n"},
			error:  "collections_invalid",
		},
		{
			name:   "base64 不是标准编码",
			action: map[string]any{"operation": "import", "name": "词库", "kind": "pinyin", "format": "scel", "bytes_base64": "不是 base64!"},
			error:  "collections_invalid",
		},
		{
			name:   "base64 解出来不是细胞词库",
			action: map[string]any{"operation": "import", "name": "词库", "kind": "pinyin", "format": "scel", "bytes_base64": "QUJD"},
			error:  "unsupported_format",
		},
		{
			name:   "细胞词库是空的",
			action: map[string]any{"operation": "import", "name": "词库", "kind": "pinyin", "format": "scel", "bytes_base64": base64.StdEncoding.EncodeToString(sceltest.Empty())},
			error:  "import_empty",
		},
		{
			name:   "细胞词库只能导成拼音",
			action: map[string]any{"operation": "import", "name": "词库", "kind": "wubi", "format": "scel", "bytes_base64": sceltest.Base64([]sceltest.Group{{Reading: []string{"ni"}, Words: []string{"你"}}})},
			error:  "collections_invalid",
		},
		{
			name:   "字节的 base64 超过上限",
			action: map[string]any{"operation": "import", "name": "词库", "kind": "pinyin", "format": "scel", "bytes_base64": strings.Repeat("A", scel.Base64Limit+1)},
			error:  "collections_too_large",
		},
		{
			name:   "create 多一个成员",
			action: map[string]any{"operation": "create", "name": "词库", "kind": "pinyin", "extra": 1},
			error:  "collections_invalid",
		},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			raw := dictionaryCollectionsCall(t, c, directory, test.action)
			if bytes.Contains(raw, []byte(`"from":"rust"`)) || string(raw) != `{"error":"`+test.error+`","ok":false}` {
				t.Fatalf("answer = %s", raw)
			}
		})
	}
	// load 的枚举单元变体在 Rust 里忽略多余成员，Go 的路由也必须照样接受。
	raw := dictionaryCollectionsCall(t, c, directory, map[string]any{"operation": "load", "extra": 1})
	if !bytes.Contains(raw, []byte(`"ok":true`)) {
		t.Fatalf("load with extra member = %s", raw)
	}
}

func TestDictionaryCollectionsRequestLimitMatchesRust(t *testing.T) {
	if dictionaryCollectionsRequestLimit != 17<<20 {
		t.Fatalf("request limit = %d", dictionaryCollectionsRequestLimit)
	}
}

func TestDictionaryCollectionsImportGboardUsesGo(t *testing.T) {
	directory := t.TempDir()
	c := wire.New(wire.Options{})
	defer c.Close()
	fallback := &dictionaryCollectionsRustRecorder{}
	dictionaryCollectionsRegister(c, &Deps{Rust: fallback})
	raw := dictionaryCollectionsCall(t, c, directory, map[string]any{
		"operation": "import", "name": "Gboard 词库", "kind": "pinyin", "format": "gboard",
		"text": "hecheng\t合成\tzh-CN\n",
	})
	if fallback.called || !bytes.Contains(raw, []byte(`"format":"gboard"`)) || !bytes.Contains(raw, []byte(`"imported":1`)) {
		t.Fatalf("gboard import = %s, fallback=%v", raw, fallback.called)
	}
}

func TestDictionaryCollectionsUnknownTextFormatDoesNotUseRust(t *testing.T) {
	directory := t.TempDir()
	c := wire.New(wire.Options{})
	defer c.Close()
	fallback := &dictionaryCollectionsRustRecorder{}
	dictionaryCollectionsRegister(c, &Deps{Rust: fallback})
	raw := dictionaryCollectionsCall(t, c, directory, map[string]any{
		"operation": "import", "name": "未知格式", "kind": "pinyin", "format": "legacy", "text": "你好\tni'hao\n",
	})
	if string(raw) != `{"error":"unsupported_format","ok":false}` || fallback.called {
		t.Fatalf("unknown format = %s, fallback=%v", raw, fallback.called)
	}
}
