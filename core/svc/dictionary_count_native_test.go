//go:build engine && bridge && (darwin || (linux && !android))

package svc

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"msime/core/edition"
)

func TestDictionaryCountMatchesRustHostAPI(t *testing.T) {
	selected, options := dictionaryNativeFixture(t)
	// 直接建立真实日志行，不改产品或原有读取夹具；跨千行页和学习来源在本用例独立覆盖。
	const seed = `import sqlite3,sys
with sqlite3.connect(sys.argv[1]) as db:
 rows=[('english','synthetic-count-%04d'%i,'synthetic-count-%04d'%i,'upsert',i,1) for i in range(1503)]
 rows += [(kind,'ab','合成计数','upsert',31,1) for kind in ('wubi','wubi98','wubixsj','cantonese')]
 rows += [('pinyin','ni','拟','upsert',41,1),('pinyin','ni','你','upsert',43,0),('pinyin',"ni'hao",'你好','upsert',47,0),('pinyin',"shi'jie",'世界','upsert',53,0),('english','synthetic-learned','synthetic-learned','upsert',59,0),('pinyin',"ni'men",'你们','delete',0,1),('future','ab','合成未知','upsert',61,1)]
 db.executemany('INSERT OR REPLACE INTO user_dictionary_operations(dictionary,key,value,operation,weight,user_inserted) VALUES(?,?,?,?,?,?)',rows)
`
	command := exec.CommandContext(t.Context(), "python3", "-c", seed, filepath.Join(options["user_data"].(string), "msime_user.db"))
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("count fixture: %v %s", err, output)
	}
	var requests [][]byte
	appendAction := func(action any) {
		if raw, ok := action.(json.RawMessage); ok {
			optionsJSON := dictionaryTestJSON(t, options)
			request := append([]byte(`{"options":`), optionsJSON...)
			request = append(request, []byte(`,"action":`)...)
			request = append(request, raw...)
			requests = append(requests, append(request, '}'))
			return
		}
		requests = append(requests, dictionaryTestJSON(t, map[string]any{"options": options, "action": action}))
	}
	for _, e := range edition.All() {
		options["edition"] = e.ID
		for _, kind := range []any{nil, "pinyin", "english", "quick_phrase", "wubi", "wubi98", "wubixsj", "cantonese"} {
			for _, user := range []bool{false, true} {
				appendAction(map[string]any{"operation": "count", "kind": kind, "user_only": user})
			}
		}
	}
	delete(options, "edition")
	for _, version := range []uint32{0, 2} {
		options["api_version"] = version
		appendAction(map[string]any{"operation": "count"})
		appendAction(map[string]any{"operation": "count", "kind": "future"})
	}
	options["api_version"] = uint32(1)
	preferences := options["preferences"]
	options["preferences"] = map[string]any{}
	appendAction(map[string]any{"operation": "count"})
	options["preferences"] = preferences
	for _, action := range []string{
		`{"operation":"count"}`, `{"operation":"count","kind":{"pinyin":null}}`,
		`{"operation":"count","kind":"future"}`, `{"operation":"count","kind":"japanese"}`,
		`{"operation":"count","user_only":null}`, `{"operation":"count","offset":0}`,
		`{"operation":"count","kind":{}}`, `{"operation":"count","kind":null,"kind":"pinyin"}`,
	} {
		appendAction(json.RawMessage(action))
	}
	want := dictionaryOracle(t, requests)
	for i, request := range requests {
		got, rust := dictionaryTestCall(t, selected, request)
		if rust || !bytes.Equal(got, want[i]) {
			t.Fatalf("frame=%d request=%s Go=%s Rust=%s fallback=%v", i, request, got, want[i], rust)
		}
	}
	for _, user := range []bool{false, true} {
		request := dictionaryTestJSON(t, map[string]any{"options": options, "action": map[string]any{"operation": "count", "kind": "pinyin", "user_only": user}})
		response := dictionaryOracle(t, [][]byte{request})[0]
		count := 2
		if !user {
			count = 3
		}
		var result struct {
			OK    bool `json:"ok"`
			Value struct {
				Count int `json:"count"`
			} `json:"value"`
		}
		if json.Unmarshal(response, &result) != nil || !result.OK || result.Value.Count != count {
			t.Fatalf("pinyin learning contract user_only=%v response=%s", user, response)
		}
	}
	requestEnglish := dictionaryTestJSON(t, map[string]any{"options": options, "action": map[string]any{"operation": "count", "kind": "english"}})
	if got := dictionaryOracle(t, [][]byte{requestEnglish})[0]; !bytes.Equal(got, []byte(`{"ok":true,"value":{"complete":true,"count":1504,"kinds":{"english":1504}}}`)) {
		t.Fatalf("cross-page English count: %s", got)
	}
	for _, field := range []string{"resources", "cache", "dictionaries", "user_data"} {
		previous := options[field]
		options[field] = "synthetic-relative"
		request := dictionaryTestJSON(t, map[string]any{"options": options, "action": map[string]any{"operation": "count"}})
		expected := dictionaryOracle(t, [][]byte{request})[0]
		got, rust := dictionaryTestCall(t, selected, request)
		if rust || !bytes.Equal(got, expected) {
			t.Fatalf("path %s Go=%s Rust=%s", field, got, expected)
		}
		options[field] = previous
	}
	alias := filepath.Join(filepath.Dir(options["cache"].(string)), "count-cache-alias")
	if err := os.Symlink(options["cache"].(string), alias); err != nil {
		t.Fatal(err)
	}
	previous := options["cache"]
	options["cache"] = alias
	request := dictionaryTestJSON(t, map[string]any{"options": options, "action": map[string]any{"operation": "count"}})
	expected := dictionaryOracle(t, [][]byte{request})[0]
	got, rust := dictionaryTestCall(t, selected, request)
	if rust || !bytes.Equal(got, expected) {
		t.Fatalf("cache alias Go=%s Rust=%s", got, expected)
	}
	options["cache"] = previous
	held, err := selected.AcquireMaintenanceLease(options["user_data"].(string), options["dictionaries"].(string), 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = held.Close() })
	for _, action := range []string{`{"operation":"count"}`, `{"operation":"count","kind":"future"}`} {
		request := dictionaryTestJSON(t, map[string]any{"options": options, "action": json.RawMessage(action)})
		expected := dictionaryOracle(t, [][]byte{request})[0]
		got, rust := dictionaryTestCall(t, selected, request)
		if rust || !bytes.Equal(got, expected) {
			t.Fatalf("busy Go=%s Rust=%s", got, expected)
		}
	}
	if err := held.Close(); err != nil {
		t.Fatal(err)
	}
	empty := filepath.Join(filepath.Dir(options["user_data"].(string)), "empty-count-user")
	if err := os.Mkdir(empty, 0700); err != nil {
		t.Fatal(err)
	}
	options["user_data"] = empty
	request = dictionaryTestJSON(t, map[string]any{"options": options, "action": map[string]any{"operation": "count"}})
	expected = dictionaryOracle(t, [][]byte{request})[0]
	got, rust = dictionaryTestCall(t, selected, request)
	if rust || !bytes.Equal(got, expected) || !bytes.Equal(got, []byte(`{"ok":true,"value":{"complete":true,"count":0,"kinds":{}}}`)) {
		t.Fatalf("empty journal Go=%s Rust=%s", got, expected)
	}
	t.Logf("%d count frames plus learning, paths and busy ordering", len(requests))
}
