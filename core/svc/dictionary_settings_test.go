package svc

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"msime/core/base/sjson"
	"msime/core/dictionary/mutate"
	"msime/core/dictionary/query"
	"msime/core/dictionary/quiesce"
	"msime/core/wire"
)

// 这些是 dispatch/ext/dictionary.rs 的 settings 在 Go 里的行为：HostOptions 文档按 Tauri 设置壳的方式读（绝对路径、常规文件、2 MiB、JSON 对象，丢掉 candidate_skin_catalog），动作交给 settings_dictionary，写动作先让输入宿主放开词库。

func dictionarySettingsTestCore(d *Deps) *wire.Core {
	c := wire.New(wire.Options{})
	dictionarySettingsRegister(c, d)
	return c
}

func dictionarySettingsTestFile(t *testing.T, options map[string]any) string {
	t.Helper()
	raw, err := sjson.Marshal(options)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "runtime-options.json")
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func dictionarySettingsTestCall(t *testing.T, d *Deps, params map[string]any) []byte {
	t.Helper()
	raw, err := sjson.Marshal(params)
	if err != nil {
		t.Fatal(err)
	}
	c := dictionarySettingsTestCore(d)
	defer c.Close()
	response, err := c.Call(context.Background(), "dictionary.settings", raw)
	if err != nil {
		t.Fatal(err)
	}
	return response
}

// TestDictionarySettingsAListUsesTheDocumentAndDropsTheLinuxOnlyCatalog：这份文件是 Tauri 设置壳的 runtime-options.json，Linux 桌面会额外发布 candidate_skin_catalog，宿主在这里丢掉它；留着它，下面的 HostOptions 解析就会以未知字段拒绝。
func TestDictionarySettingsAListUsesTheDocumentAndDropsTheLinuxOnlyCatalog(t *testing.T) {
	options := dictionaryTestOptions(t)
	options["candidate_skin_catalog"] = []any{"synthetic-skin"}
	engine := &dictionaryRequestEngineFake{}
	response := dictionarySettingsTestCall(t, &Deps{DictionaryRequestEngine: engine}, map[string]any{
		"host_options": dictionarySettingsTestFile(t, options),
		"action":       map[string]any{"operation": "list", "offset": 0, "limit": 10},
	})
	if string(response) != `{"ok":true,"value":{"entries":[{"key":"ni'hao","kind":"pinyin","source":"user","value":"你好","weight":10}],"has_more":false}}` || engine.calls != 1 {
		t.Fatalf("response = %s, engine calls %d", response, engine.calls)
	}
}

func TestDictionarySettingsABadHostOptionsPathIsInvalidParams(t *testing.T) {
	for _, path := range []string{"relative.json", "", strings.Repeat("p", dictionarySettingsMaxPathBytes+1)} {
		response := dictionarySettingsTestCall(t, &Deps{}, map[string]any{
			"host_options": path,
			"action":       map[string]any{"operation": "count"},
		})
		if string(response) != `{"detail":"host_options must be absolute","error":"dispatch_invalid_params","method":"dictionary.settings","ok":false}` {
			t.Fatalf("%q: response = %s", path, response)
		}
	}
}

func TestDictionarySettingsAnUnreadableHostOptionsDocumentIsStorage(t *testing.T) {
	directory := t.TempDir()
	regular := filepath.Join(directory, "regular.json")
	if err := os.WriteFile(regular, []byte(`{"api_version":1}`), 0o600); err != nil {
		t.Fatal(err)
	}
	symlink := filepath.Join(directory, "symlink.json")
	if err := os.Symlink(regular, symlink); err != nil {
		t.Fatal(err)
	}
	tooLarge := filepath.Join(directory, "large.json")
	if err := os.WriteFile(tooLarge, []byte(`{"padding":"`+strings.Repeat("a", dictionarySettingsMaxHostOptionsBytes)+`"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	notAnObject := filepath.Join(directory, "array.json")
	if err := os.WriteFile(notAnObject, []byte(`[]`), 0o600); err != nil {
		t.Fatal(err)
	}
	for name, path := range map[string]string{
		"missing":           filepath.Join(directory, "missing.json"),
		"directory":         directory,
		"symlink":           symlink,
		"too large":         tooLarge,
		"not a JSON object": notAnObject,
	} {
		response := dictionarySettingsTestCall(t, &Deps{}, map[string]any{
			"host_options": path,
			"action":       map[string]any{"operation": "count"},
		})
		if string(response) != `{"error":"storage","ok":false}` {
			t.Fatalf("%s: response = %s", name, response)
		}
	}
}

// TestDictionarySettingsTheParamsAreAParsedStruct：形状与 Rust 的 SettingsParams 一致，参数错误逐字回到调用方。
func TestDictionarySettingsTheParamsAreAParsedStruct(t *testing.T) {
	for request, want := range map[string]string{
		`null`:                       `{"detail":"invalid type: null, expected struct SettingsParams at line 1 column 4","error":"dispatch_invalid_params","method":"dictionary.settings","ok":false}`,
		`{}`:                         `{"detail":"missing field ` + "`host_options`" + ` at line 1 column 2","error":"dispatch_invalid_params","method":"dictionary.settings","ok":false}`,
		`{"host_options":"/x.json"}`: `{"detail":"missing field ` + "`action`" + ` at line 1 column 26","error":"dispatch_invalid_params","method":"dictionary.settings","ok":false}`,
		`{"host_options":"/x.json","action":{}, "extra":1}`: `{"detail":"unknown field ` + "`extra`" + `, expected ` + "`host_options`" + ` or ` + "`action`" + ` at line 1 column 46","error":"dispatch_invalid_params","method":"dictionary.settings","ok":false}`,
		`{"host_options":1,"action":{}}`:                    `{"detail":"invalid type: integer ` + "`1`" + `, expected a string at line 1 column 17","error":"dispatch_invalid_params","method":"dictionary.settings","ok":false}`,
	} {
		c := dictionarySettingsTestCore(&Deps{})
		response, err := c.Call(context.Background(), "dictionary.settings", []byte(request))
		c.Close()
		if err != nil || string(response) != want {
			t.Fatalf("%s: response = %s, err=%v", request, response, err)
		}
	}
}

// dictionarySettingsBusyWriterEngine 在第一次打开词库时说词库忙，之后正常：一次写动作于是在租约下重试一次。
type dictionarySettingsBusyWriterEngine struct {
	opens int
	busy  int
}

func (engine *dictionarySettingsBusyWriterEngine) OpenDictionaryWriter(query.Paths) (mutate.Writer, error) {
	engine.opens++
	if engine.opens <= engine.busy {
		return nil, mutate.ErrBusy
	}
	return engine, nil
}

func (engine *dictionarySettingsBusyWriterEngine) ValidateDictionaryEntry(entry mutate.Entry, previous bool) (mutate.Entry, error) {
	return entry, nil
}

func (engine *dictionarySettingsBusyWriterEngine) NormalizeDictionaryPinyin(key string, _ uint32) (string, error) {
	return key, nil
}

func (engine *dictionarySettingsBusyWriterEngine) DictionaryPronunciation(query.Paths, string) (string, error) {
	return "", nil
}

func (engine *dictionarySettingsBusyWriterEngine) Edit(mutate.Edit) error { return nil }

func (engine *dictionarySettingsBusyWriterEngine) Bundled(mutate.Entry, *int64, string) error {
	return nil
}

func (engine *dictionarySettingsBusyWriterEngine) Batch([]mutate.Edit) ([]bool, error) {
	return nil, nil
}

func (engine *dictionarySettingsBusyWriterEngine) Reset() error { return nil }

func (engine *dictionarySettingsBusyWriterEngine) Close() error { return nil }

// dictionarySettingsBusyReaderEngine 是一个读不动词库的读者：一次 list 因此报出宿主的原因，而不是掉成 engine_unavailable。
type dictionarySettingsBusyReaderEngine struct {
	opens int
}

func (engine *dictionarySettingsBusyReaderEngine) OpenDictionaryReader(query.Paths) (query.Reader, error) {
	engine.opens++
	return nil, query.ErrBusy
}

// TestDictionarySettingsABusyWriteRetriesUnderALeaseAndLetsGoAfter：词库忙时挂上租约并重试，成功之后租约撤销；读动作不挂租约，把词库忙原样报成 dictionary_busy。
func TestDictionarySettingsABusyWriteRetriesUnderALeaseAndLetsGoAfter(t *testing.T) {
	userData, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	options := dictionaryTestOptions(t)
	options["user_data"] = userData
	engine := &dictionarySettingsBusyWriterEngine{busy: 1}
	response := dictionarySettingsTestCall(t, &Deps{DictionaryMutationEngine: engine}, map[string]any{
		"host_options": dictionarySettingsTestFile(t, options),
		"action":       map[string]any{"operation": "reset"},
	})
	if string(response) != `{"ok":true,"value":{"collections_requeued":0,"reset":true}}` || engine.opens != 2 {
		t.Fatalf("response = %s, opens %d", response, engine.opens)
	}
	if quiesce.Live(userData, time.Now()) {
		t.Fatal("the lease survived the action")
	}

	read := &dictionarySettingsBusyReaderEngine{}
	response = dictionarySettingsTestCall(t, &Deps{DictionaryRequestEngine: read}, map[string]any{
		"host_options": dictionarySettingsTestFile(t, options),
		"action":       map[string]any{"operation": "list", "offset": 0, "limit": 10},
	})
	if string(response) != `{"error":"dictionary_busy","ok":false}` || read.opens != 1 {
		t.Fatalf("read response = %s, opens %d", response, read.opens)
	}
	if quiesce.Live(userData, time.Now()) {
		t.Fatal("a read took a lease")
	}
}
