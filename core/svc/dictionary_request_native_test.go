//go:build engine && bridge && (darwin || (linux && !android))

package svc

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"msime/core/edition"
	"msime/core/engine"
	"msime/core/prefs"
	msimeengine "msime/engine-go"
)

func dictionaryOracle(t *testing.T, requests [][]byte) []json.RawMessage {
	t.Helper()
	library := os.Getenv("MSIME_DICTIONARY_RUST_LIBRARY")
	if library == "" {
		t.Fatal("MSIME_DICTIONARY_RUST_LIBRARY must name the Rust Host API library")
	}
	const script = `import ctypes,json,sys
lib=ctypes.CDLL(sys.argv[1])
lib.msime_client_dictionary.argtypes=[ctypes.c_char_p,ctypes.c_size_t]
lib.msime_client_dictionary.restype=ctypes.c_void_p
lib.msime_client_string_free.argtypes=[ctypes.c_void_p]
results=[]
for raw in json.load(sys.stdin):
 data=raw.encode()
 answer=lib.msime_client_dictionary(data,len(data))
 if not answer: raise RuntimeError("native response missing")
 try: results.append(ctypes.string_at(answer).decode())
 finally: lib.msime_client_string_free(answer)
print(json.dumps(results))
`
	frames := make([]string, len(requests))
	for i, request := range requests {
		frames[i] = string(request)
	}
	input, _ := json.Marshal(frames)
	command := exec.CommandContext(t.Context(), "python3", "-c", script, library)
	command.Stdin = bytes.NewReader(input)
	output, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("dictionary oracle: %v %s", err, output)
	}
	var framesOut []string
	if err := json.Unmarshal(output, &framesOut); err != nil || len(framesOut) != len(requests) {
		t.Fatalf("dictionary oracle replies: %v", err)
	}
	replies := make([]json.RawMessage, len(framesOut))
	for i, frame := range framesOut {
		replies[i] = json.RawMessage(frame)
	}
	return replies
}

func dictionaryNativeFixture(t *testing.T) (*engine.Engine, map[string]any) {
	t.Helper()
	selected, err := engine.Open(os.Getenv("MSIME_ENGINE_LIB"))
	if err != nil {
		t.Fatal(err)
	}
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	resources := filepath.Join(root, "resources")
	command := exec.CommandContext(t.Context(), "python3", "../../crates/engine-capi/tests/fixture/make_fixture.py", resources)
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("dictionary fixture: %v %s", err, output)
	}
	const extra = `import sqlite3,sys
with sqlite3.connect(sys.argv[1]) as db:
 for name in ('quick_parases','wubi86','wubi98','wubixsj'):
  db.execute('CREATE TABLE '+name+'(key TEXT,value TEXT,weight INTEGER)')
 db.execute("INSERT INTO quick_parases VALUES('bundled','合成内置短语',10)")
`
	command = exec.CommandContext(t.Context(), "python3", "-c", extra, filepath.Join(resources, "msime-pinyin.db"))
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("dictionary table fixture: %v %s", err, output)
	}
	options := dictionaryTestOptions(t)
	options["resources"] = resources
	for _, field := range []string{"user_data", "cache"} {
		path := filepath.Join(root, field)
		if err := os.Mkdir(path, 0700); err != nil {
			t.Fatal(err)
		}
		options[field] = path
	}
	// 仅夹具准备使用底层绑定，路径取自已选中的同一 Engine 文件，不加载另一份引擎。
	library, err := msimeengine.Open(selected.Path())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = library.CloseDatabases() })
	dictionaries, err := library.PrepareRuntime(msimeengine.Paths{Resources: resources, UserData: options["user_data"].(string), Cache: options["cache"].(string)}, "synthetic")
	if err != nil {
		t.Fatal(err)
	}
	options["dictionaries"] = dictionaries
	for i, entry := range []engine.UserDictionaryEntry{
		{Kind: "pinyin", Key: "ni'hao", Value: "妮好", Weight: 17},
		{Kind: "english", Key: "synthetic", Value: "synthetic", Weight: 23},
		{Kind: "quick_phrase", Key: "demo", Value: "合成短语", Weight: 31},
	} {
		if err := selected.UserDictionaryEdit(resources, options["user_data"].(string), options["cache"].(string), dictionaries, nil, &entry, fmt.Sprintf("synthetic-page-%d", i)); err != nil {
			t.Fatalf("entry %d: %v", i, err)
		}
	}
	return selected, options
}

func TestDictionaryPersonalPageMatchesRustHostAPI(t *testing.T) {
	selected, options := dictionaryNativeFixture(t)
	dictionaries := options["dictionaries"].(string)
	var requests [][]byte
	for _, e := range edition.All() {
		options["edition"] = e.ID
		for _, kind := range []any{nil, "pinyin", "english", "quick_phrase", "cantonese", "wubi", "wubi98", "wubixsj"} {
			for _, offset := range []uint64{0, 1, 99} {
				for _, userOnly := range []bool{true, false} {
					if kind == "quick_phrase" && !userOnly {
						continue
					}
					action := map[string]any{"operation": "list", "kind": kind, "offset": offset, "limit": 1, "query": nil}
					if userOnly {
						action["user_only"] = true
					}
					requests = append(requests, dictionaryTestJSON(t, map[string]any{"options": options, "action": action}))
				}
			}
		}
	}
	delete(options, "edition")
	for _, action := range []string{
		`{"operation":"list","offset":0,"limit":10,"kind":"quick_phrase"}`,
		`{"operation":"list","offset":0,"limit":10,"kind":"quick_phrase","user_only":true}`,
	} {
		request := dictionaryTestJSON(t, map[string]any{"options": options, "action": json.RawMessage(action)})
		answer := dictionaryOracle(t, [][]byte{request})[0]
		if !bytes.Contains(answer, []byte(`"source":"user"`)) {
			t.Fatalf("synthetic personal phrase missing: %s", answer)
		}
		got, rust := dictionaryTestCall(t, selected, request)
		bundled := bytes.Contains(answer, []byte(`"source":"bundled"`))
		if rust || !bytes.Equal(got, answer) || bundled != !bytes.Contains([]byte(action), []byte("user_only")) {
			t.Fatalf("bundled phrase fallback=%v response=%s", rust, answer)
		}
	}
	for _, version := range []uint32{1, 2} {
		options["api_version"] = version
		p := prefs.DefaultPreferences()
		p.ClipboardHistoryLimit = ^uint(0)
		options["preferences"] = p
		requests = append(requests, dictionaryTestJSON(t, map[string]any{"options": options, "action": map[string]any{"operation": "list", "offset": 0, "limit": 10}}))
	}
	options["api_version"], options["preferences"] = 1, prefs.DefaultPreferences()
	for _, field := range []string{"resources", "user_data", "cache", "dictionaries", "edition", "preferences", "read_only_state", "voice_provider_socket"} {
		before, exists := options[field]
		for _, value := range []any{nil, 7, "relative", map[string]any{}} {
			options[field] = value
			requests = append(requests, dictionaryTestJSON(t, map[string]any{"options": options, "action": map[string]any{"operation": "list", "offset": 0, "limit": 10}}))
		}
		if exists {
			options[field] = before
		} else {
			delete(options, field)
		}
	}
	for _, action := range []string{
		`{"operation":"list","limit":10}`,
		`{"operation":"list","offset":0,"limit":10,"kind":"future"}`,
		`{"operation":"list","offset":0,"limit":10,"query":false}`,
		`{"operation":"list","offset":0,"offset":0,"limit":10}`,
		`{"operation":"list","offset":0,"limit":10,"user_only":null}`,
		`{"operation":"list","offset":0,"limit":10,"extra":false}`,
	} {
		requests = append(requests, []byte(`{"options":`+string(dictionaryTestJSON(t, options))+`,"action":`+action+`}`))
	}
	compare := func(requests [][]byte) {
		t.Helper()
		expected := dictionaryOracle(t, requests)
		for i, request := range requests {
			got, rust := dictionaryTestCall(t, selected, request)
			if !bytes.Equal(got, expected[i]) || rust {
				t.Fatalf("frame=%d Go=%s Rust=%s fallback=%v", i, got, expected[i], rust)
			}
		}
	}
	compare(requests)
	request := dictionaryTestJSON(t, map[string]any{"options": options, "action": map[string]any{"operation": "list", "offset": 0, "limit": 10}})
	held, err := selected.AcquireMaintenanceLease(options["user_data"].(string), dictionaries, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = held.Close() })
	compare([][]byte{request})
	if err := held.Close(); err != nil {
		t.Fatal(err)
	}
	compare([][]byte{request})
	t.Logf("%d real-library frames, plus maintenance busy and release", len(requests))
}
