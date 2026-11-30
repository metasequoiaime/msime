//go:build engine && bridge && (darwin || (linux && !android))

package svc

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"msime/core/edition"
	"msime/core/engine"
)

func dictionaryReadNativeFixture(t *testing.T) (*engine.Engine, map[string]any, string) {
	t.Helper()
	selected, options := dictionaryNativeFixture(t)
	resources := options["resources"].(string)
	dictionaries := options["dictionaries"].(string)
	languages := filepath.Join(filepath.Dir(resources), "languages")
	// 仅新增对照用例扩展自己的合成数据；原个人分页回归的夹具不变。
	const script = `import pathlib,sqlite3,struct,sys
resources,working,languages=map(pathlib.Path,sys.argv[1:])
languages.mkdir()
for name,key in [('cantonese','nei hou'),('zhuyin','ㄋㄧ'),('stroke','123')]:
 with sqlite3.connect(languages/('msime-'+name+'.db')) as db:
  db.executescript("CREATE TABLE metadata(name TEXT PRIMARY KEY,value TEXT NOT NULL);CREATE TABLE syllables(syllable TEXT PRIMARY KEY);CREATE TABLE entries(key TEXT,text TEXT,weight INTEGER,PRIMARY KEY(key,text));INSERT INTO metadata VALUES('format_version','1');")
  db.executemany('INSERT INTO entries VALUES(?,?,?)',[(key,'合成甲',10),(key+'a','合成乙',20),('other','合成丙',30)])
with sqlite3.connect(working/'msime-pinyin.db') as db:
 for table in ('wubi86','wubi98','wubixsj'):
  db.executemany('INSERT INTO '+table+' VALUES(?,?,?)',[('ab','合成内置甲',13),('ac','合成内置乙',19)])
tokens=bytearray();strings=bytearray()
for reading,surface,cost in [('かな','仮名',400),('にほん','日本',-10),('にほんご','日本語',600)]:
 r=reading.encode();s=surface.encode();ro=len(strings);strings+=r;so=len(strings);strings+=s
 tokens+=struct.pack('<IHIHHHi',ro,len(r),so,len(s),0,0,cost)
header=b'MSJPDT1\0'+struct.pack('<IIIIQQQQ',1,3,1,0,56,56+len(tokens),58+len(tokens),len(strings))
(resources/'msime-japanese.dat').write_bytes(header+tokens+b'\0\0'+strings)
`
	command := exec.CommandContext(t.Context(), "python3", "-c", script, resources, dictionaries, languages)
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("read fixtures: %v %s", err, output)
	}
	options["language_dictionaries"] = languages
	return selected, options, languages
}

func TestDictionaryReadPathCompatibility(t *testing.T) {
	selected, options, _ := dictionaryReadNativeFixture(t)
	cache := options["cache"].(string)
	alias := filepath.Join(filepath.Dir(cache), "cache-alias")
	if err := os.Symlink(cache, alias); err != nil {
		t.Fatal(err)
	}
	for _, variant := range []struct {
		name, field, value string
	}{
		{"cache-symlink", "cache", alias},
		{"cache-relative", "cache", "synthetic-relative-cache"},
		{"resources-relative", "resources", "synthetic-relative-resources"},
		{"dictionaries-relative", "dictionaries", "synthetic-relative-dictionaries"},
		{"user-relative", "user_data", "synthetic-relative-user"},
	} {
		t.Run(variant.name, func(t *testing.T) {
			previous := options[variant.field]
			options[variant.field] = variant.value
			defer func() { options[variant.field] = previous }()
			for _, operation := range []string{"list", "browse", "export"} {
				for _, kind := range []string{"pinyin", "cantonese"} {
					action := map[string]any{"operation": operation, "kind": kind, "offset": 0, "limit": 10}
					if operation == "export" {
						action["format"] = "standard"
					}
					request := dictionaryTestJSON(t, map[string]any{"options": options, "action": action})
					want := dictionaryOracle(t, [][]byte{request})[0]
					if variant.name == "cache-symlink" && !bytes.Contains(want, []byte(`"ok":true`)) {
						t.Fatalf("original Host API rejected cache alias: %s", want)
					}
					got, rust := dictionaryTestCall(t, selected, request)
					if rust || !bytes.Equal(got, want) {
						t.Errorf("%s/%s Go=%s Rust=%s fallback=%v", operation, kind, got, want, rust)
					}
				}
			}
		})
	}
}

func TestDictionaryReadOperationsMatchRustHostAPI(t *testing.T) {
	selected, options, languages := dictionaryReadNativeFixture(t)
	resources := options["resources"].(string)
	dictionaries := options["dictionaries"].(string)
	for i, entry := range []engine.UserDictionaryEntry{
		{Kind: "wubi", Key: "ad", Value: "合成五笔甲", Weight: 41},
		{Kind: "wubi98", Key: "cd", Value: "合成五笔乙", Weight: 43},
		{Kind: "wubixsj", Key: "ef", Value: "合成五笔丙", Weight: 47},
	} {
		if err := selected.UserDictionaryEdit(resources, options["user_data"].(string), options["cache"].(string), dictionaries, nil, &entry, fmt.Sprintf("synthetic-read-%d", i)); err != nil {
			t.Fatal(err)
		}
	}
	// 旧编辑 ABI 不支持粤语，使用原 Host API 建立真实个人粤语词条，保留读取覆盖。
	seed := dictionaryTestJSON(t, map[string]any{"options": options, "action": map[string]any{"operation": "edit", "replacement": map[string]any{"kind": "cantonese", "key": "nei hou", "value": "你好", "weight": 53}, "request_id": "synthetic-cantonese-read"}})
	if answer := dictionaryOracle(t, [][]byte{seed})[0]; !bytes.Equal(answer, []byte(`{"ok":true,"value":{"applied":true}}`)) {
		t.Fatalf("cantonese fixture: %s", answer)
	}
	// 给内置拼音行改权重，保留 user_inserted=false，验证导出与个人列表的不同口径。
	previous := map[string]any{"kind": "pinyin", "key": "ni", "value": "你", "weight": 1000, "source": "bundled"}
	replacement := map[string]any{"kind": "pinyin", "key": "ni", "value": "你", "weight": 1200, "source": "bundled"}
	seed = dictionaryTestJSON(t, map[string]any{"options": options, "action": map[string]any{"operation": "edit", "previous": previous, "replacement": replacement, "request_id": "synthetic-learned-export"}})
	if answer := dictionaryOracle(t, [][]byte{seed})[0]; !bytes.Equal(answer, []byte(`{"ok":true,"value":{"applied":true}}`)) {
		t.Fatalf("learned row fixture: %s", answer)
	}
	previous = map[string]any{"kind": "pinyin", "key": "ni'hao", "value": "你好", "weight": 2000, "source": "bundled"}
	replacement = map[string]any{"kind": "pinyin", "key": "ni'hao", "value": "你好", "weight": 2200, "source": "bundled"}
	seed = dictionaryTestJSON(t, map[string]any{"options": options, "action": map[string]any{"operation": "edit", "previous": previous, "replacement": replacement, "request_id": "synthetic-learned-word-export"}})
	if answer := dictionaryOracle(t, [][]byte{seed})[0]; !bytes.Equal(answer, []byte(`{"ok":true,"value":{"applied":true}}`)) {
		t.Fatalf("learned word fixture: %s", answer)
	}
	var requests [][]byte
	appendAction := func(action map[string]any) {
		requests = append(requests, dictionaryTestJSON(t, map[string]any{"options": options, "action": action}))
	}
	for _, action := range []map[string]any{
		{"operation": "export", "kind": "pinyin", "format": "standard", "offset": 0, "limit": 1000},
		{"operation": "list", "kind": "pinyin", "user_only": true, "offset": 0, "limit": 1000},
	} {
		request := dictionaryTestJSON(t, map[string]any{"options": options, "action": action})
		answer := dictionaryOracle(t, [][]byte{request})[0]
		if action["operation"] == "export" && (!bytes.Contains(answer, []byte(`你好\tni'hao\t2200\n`)) || bytes.Contains(answer, []byte(`你\tni\t1200\n`))) {
			t.Fatalf("learned row omitted from export: %s", answer)
		}
		if action["operation"] == "list" && (bytes.Contains(answer, []byte(`"value":"你"`)) || bytes.Contains(answer, []byte(`"value":"你好"`))) {
			t.Fatalf("learned bundled row leaked into personal list: %s", answer)
		}
		requests = append(requests, request)
	}
	for _, e := range edition.All() {
		options["edition"] = e.ID
		for _, kind := range []any{nil, "pinyin", "english", "wubi", "wubi98", "wubixsj", "quick_phrase", "cantonese"} {
			for _, prefix := range []string{"", "ni", "NI H", "' \t", "\v", " ", "\u00a0", "合成", "你好"} {
				for _, userOnly := range []bool{false, true} {
					for _, offset := range []uint64{0, 1, 1000001} {
						appendAction(map[string]any{"operation": "list", "kind": kind, "query": prefix, "offset": offset, "limit": 1, "user_only": userOnly})
					}
				}
			}
		}
		for _, kind := range []string{"pinyin", "english", "wubi", "wubi98", "wubixsj", "quick_phrase", "cantonese", "japanese", "zhuyin", "stroke", "korean_hanja"} {
			for _, prefix := range []string{"", "ni", "a", "合成", "\u00a0日本\u3000"} {
				for _, offset := range []uint64{0, 1, 1000001} {
					appendAction(map[string]any{"operation": "browse", "kind": kind, "query": prefix, "offset": offset, "limit": 1})
				}
			}
		}
		for _, kind := range []string{"pinyin", "english", "wubi", "wubi98", "wubixsj", "quick_phrase", "cantonese"} {
			for _, format := range []string{"standard", "windows", "future"} {
				for _, offset := range []uint64{0, 1, 1000001} {
					appendAction(map[string]any{"operation": "export", "kind": kind, "format": format, "offset": offset, "limit": 1})
				}
			}
		}
	}
	delete(options, "edition")
	for _, operation := range []string{"list", "browse", "export"} {
		for _, kind := range []string{"pinyin", "cantonese", "japanese", "future"} {
			action := map[string]any{"operation": operation, "kind": map[string]any{kind: nil}, "offset": 0, "limit": 10}
			if operation == "export" {
				action["format"] = "standard"
			}
			appendAction(action)
		}
	}
	for _, limit := range []uint64{0, 1001} {
		for _, operation := range []string{"list", "browse", "export"} {
			appendAction(map[string]any{"operation": operation, "kind": "pinyin", "offset": 0, "limit": limit})
		}
	}
	for _, operation := range []string{"list", "browse"} {
		appendAction(map[string]any{"operation": operation, "kind": "pinyin", "offset": 0, "limit": 10, "query": strings.Repeat("界", 86)})
	}
	expected := dictionaryOracle(t, requests)
	for i, request := range requests {
		got, rust := dictionaryTestCall(t, selected, request)
		if rust || !bytes.Equal(got, expected[i]) {
			t.Fatalf("frame=%d request=%s Go=%s Rust=%s fallback=%v", i, request, got, expected[i], rust)
		}
	}
	// 路径已经存在但文件损坏时拒绝；文件不在时资源页仍返回 available:false。
	bad := filepath.Join(filepath.Dir(resources), "bad-languages")
	if err := os.Mkdir(bad, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bad, "msime-cantonese.db"), []byte("synthetic-damage"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, directory := range []string{bad, filepath.Join(bad, "missing")} {
		options["language_dictionaries"] = directory
		request := dictionaryTestJSON(t, map[string]any{"options": options, "action": map[string]any{"operation": "browse", "kind": "cantonese", "query": "", "offset": 0, "limit": 10}})
		want := dictionaryOracle(t, [][]byte{request})[0]
		got, rust := dictionaryTestCall(t, selected, request)
		if rust || !bytes.Equal(got, want) {
			t.Fatalf("resource availability Go=%s Rust=%s fallback=%v", got, want, rust)
		}
	}
	options["language_dictionaries"] = languages
	held, err := selected.AcquireMaintenanceLease(options["user_data"].(string), dictionaries, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = held.Close() })
	for _, operation := range []string{"list", "browse", "export"} {
		for _, limit := range []uint64{0, 10} {
			request := dictionaryTestJSON(t, map[string]any{"options": options, "action": map[string]any{"operation": operation, "kind": "pinyin", "format": "standard", "offset": 0, "limit": limit}})
			// format 只属于 export；其余动作仍保持原始严格字段契约。
			if operation != "export" {
				request = dictionaryTestJSON(t, map[string]any{"options": options, "action": map[string]any{"operation": operation, "kind": "pinyin", "offset": 0, "limit": limit}})
			}
			want := dictionaryOracle(t, [][]byte{request})[0]
			got, rust := dictionaryTestCall(t, selected, request)
			if rust || !bytes.Equal(got, want) {
				t.Fatalf("busy %s limit=%d Go=%s Rust=%s fallback=%v", operation, limit, got, want, rust)
			}
		}
	}
	if err := held.Close(); err != nil {
		t.Fatal(err)
	}
	t.Logf("%d read frames plus availability and busy/error ordering", len(requests))
}
