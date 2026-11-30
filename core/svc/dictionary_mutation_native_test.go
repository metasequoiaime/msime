//go:build engine && bridge && (darwin || (linux && !android))

package svc

import (
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"path/filepath"
	"testing"

	"msime/core/edition"
	"msime/core/engine"
	"msime/core/wire"
	msimeengine "msime/engine-go"
)

func dictionaryWriteCall(t *testing.T, selected *engine.Engine, request []byte) ([]byte, bool) {
	t.Helper()
	c := wire.New(wire.Options{})
	defer c.Close()
	rust := &personalDictionaryRustRecorder{}
	dictionaryRegister(c, &Deps{DictionaryRequestEngine: selected, DictionaryMutationEngine: selected, Rust: rust})
	response, err := c.Call(context.Background(), "dictionary", request)
	if err != nil {
		t.Fatal(err)
	}
	return response, rust.called
}

func dictionaryFixturePython(t *testing.T, script string, args ...string) []byte {
	t.Helper()
	command := exec.CommandContext(t.Context(), "python3", append([]string{"-c", script}, args...)...)
	output, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("dictionary fixture: %v %s", err, output)
	}
	return output
}

func dictionaryWriteState(t *testing.T, root string) []byte {
	t.Helper()
	// 只规范引擎日志的两个时间列和集合生成的随机回执；其余数据库行、JSON 内容与文件存在性保留。
	const script = `import base64,json,pathlib,re,sqlite3,sys
root=pathlib.Path(sys.argv[1]);result={};ids={}
def normalized(v):
 if isinstance(v,dict): return {k:normalized(x) for k,x in v.items()}
 if isinstance(v,list): return [normalized(x) for x in v]
 if isinstance(v,str) and re.fullmatch(r'collections-[0-9a-f-]{36}(?:-[0-9]+)?',v):
  if v not in ids: ids[v]='synthetic-receipt-'+str(len(ids))
  return ids[v]
 return v
for file in sorted(root.rglob('*')):
 if not file.is_file() or file.name.endswith(('-wal','-shm','.lock')): continue
 relative=str(file.relative_to(root))
 if file.suffix=='.db':
  db=sqlite3.connect('file:'+str(file)+'?mode=ro',uri=True);tables={}
  for name,ddl in db.execute("SELECT name,sql FROM sqlite_master WHERE type='table' ORDER BY name").fetchall():
   quoted='"'+name.replace('"','""')+'"';cols=[row[1] for row in db.execute('PRAGMA table_info('+quoted+')')]
   rows=[]
   for row in db.execute('SELECT * FROM '+quoted):
    row=[0 if col in ('updated_at','created_at') else base64.b64encode(value).decode() if isinstance(value,bytes) else value for col,value in zip(cols,row)]
    rows.append(row)
   tables[name]={'schema':ddl,'columns':cols,'rows':sorted(rows,key=lambda row:json.dumps(row,ensure_ascii=False,sort_keys=True))}
  result[relative]=tables;db.close()
 elif file.suffix=='.json':
  try: result[relative]=normalized(json.loads(file.read_text()))
  except (ValueError,UnicodeError): result[relative]=base64.b64encode(file.read_bytes()).decode()
 elif file.name.startswith('pending-'):result[relative]=base64.b64encode(file.read_bytes()).decode()
print(json.dumps(result,ensure_ascii=False,sort_keys=True,separators=(',',':')))
`
	return bytes.TrimSpace(dictionaryFixturePython(t, script, root))
}

func TestDictionaryMutationsMatchRustHostAPIAndState(t *testing.T) {
	selected, options := dictionaryNativeFixture(t)
	root := filepath.Dir(options["resources"].(string))
	lib, err := msimeengine.Open(selected.Path())
	if err != nil {
		t.Fatal(err)
	}
	if err := lib.CloseDatabases(); err != nil {
		t.Fatal(err)
	}
	baseline := filepath.Join(t.TempDir(), "baseline")
	dictionaryFixturePython(t, `import shutil,sys;shutil.copytree(sys.argv[1],sys.argv[2],symlinks=True)`, root, baseline)
	restore := func() {
		t.Helper()
		if err := lib.CloseDatabases(); err != nil {
			t.Fatal(err)
		}
		dictionaryFixturePython(t, `import pathlib,shutil,sys
root,baseline=map(pathlib.Path,sys.argv[1:]);shutil.rmtree(root);shutil.copytree(baseline,root,symlinks=True)`, root, baseline)
	}
	entry := func(kind, key, value string, weight int64, source string) map[string]any {
		row := map[string]any{"kind": kind, "key": key, "value": value, "weight": weight}
		if source != "" {
			row["source"] = source
		}
		return row
	}
	type scenario struct {
		name    string
		edition string
		actions []any
		prepare func()
	}
	var cases []scenario
	for _, kind := range []string{"pinyin", "english", "quick_phrase", "wubi", "wubi98", "wubixsj", "cantonese"} {
		key, value := "ab", "合成词"
		switch kind {
		case "pinyin":
			key, value = "NIHAO", "你好"
		case "english":
			key, value = "Synthetic-Word", "synthetic word"
		case "quick_phrase":
			key, value = "QQ", "合成\n短语\t"
		case "cantonese":
			key, value = "NEI5 HOU2", "你好"
		}
		newRow := entry(kind, key, value, 17, "")
		cases = append(cases, scenario{name: "edit-" + kind, actions: []any{map[string]any{"operation": "edit", "replacement": newRow, "request_id": "synthetic-add"}, map[string]any{"operation": "edit", "replacement": newRow, "request_id": "synthetic-add"}}})
	}
	for _, e := range edition.All() {
		cases = append(cases, scenario{name: "edition-" + e.ID, edition: e.ID, actions: []any{map[string]any{"operation": "edit", "replacement": entry("pinyin", "nihao", "你好", 0, ""), "request_id": "edition"}, map[string]any{"operation": "import", "kind": "quick_phrase", "format": "standard", "text": "合成\tab\n", "request_id": "edition-import"}}})
	}
	for _, row := range []map[string]any{
		entry("quick_phrase", "ab1", "合成", 1, ""), entry("english", "a b", "synthetic", 1, ""), entry("pinyin", "nh", "你好", 1, ""), entry("pinyin", "nihao", "你好", 100000001, ""), entry("english", "ok", "合成\u0085", 1, ""), entry("pinyin", "nihao", "〇你好", 1, ""),
	} {
		cases = append(cases, scenario{name: fmt.Sprintf("invalid-%d", len(cases)), actions: []any{map[string]any{"operation": "edit", "replacement": row, "request_id": "invalid"}}})
	}
	cases = append(cases,
		scenario{name: "delete-stored-quick-digit", prepare: func() {
			dictionaryFixturePython(t, `import sqlite3,sys
with sqlite3.connect(sys.argv[1]) as db: db.execute("INSERT INTO user_dictionary_operations(dictionary,key,value,operation,weight,user_inserted) VALUES('quick','ab1','合成旧词','upsert',0,1)")`, filepath.Join(options["user_data"].(string), "msime_user.db"))
		}, actions: []any{map[string]any{"operation": "edit", "previous": entry("quick_phrase", "AB1", "合成旧词", 0, "user"), "request_id": "remove-old"}}},
		scenario{name: "bundled-weight-delete", actions: []any{map[string]any{"operation": "edit", "previous": entry("pinyin", "ni'hao", "你好", 2000, "bundled"), "replacement": entry("pinyin", "ni'hao", "你好", 2111, "bundled"), "request_id": "bundled-weight"}, map[string]any{"operation": "edit", "previous": entry("pinyin", "ni'hao", "你好", 2111, "bundled"), "request_id": "bundled-delete"}}},
		scenario{name: "bundled-identity-refused", actions: []any{map[string]any{"operation": "edit", "previous": entry("pinyin", "ni'hao", "你好", 2000, "bundled"), "replacement": entry("pinyin", "ni'hao", "合成", 1, "user"), "request_id": "bundled-invalid"}}},
		scenario{name: "import-partial", actions: []any{map[string]any{"operation": "import", "kind": "pinyin", "format": "standard", "text": "你好\tnihao\t7\n坏行\n世界\tsj\t9\n你好啊\tnihao\t11\n", "request_id": "partial"}}},
		scenario{name: "import-english-hyphen", actions: []any{map[string]any{"operation": "import", "kind": "english", "format": "standard", "text": "synthetic\tsynthetic-word\t7\ncan't\tcan't\t9\n", "request_id": "english-import"}}},
		scenario{name: "import-rime-percent", actions: []any{map[string]any{"operation": "import", "kind": "pinyin", "format": "rime", "text": "你好\tnǐ hǎo\t0.015%\n世界\tshijie\tNaN%\n", "request_id": "rime"}}},
		scenario{name: "import-hans", actions: []any{map[string]any{"operation": "import", "kind": "pinyin", "format": "hans", "text": "# 合成\n你好\n世界\n", "request_id": "hans"}}},
		scenario{name: "import-invalid-id-order", actions: []any{map[string]any{"operation": "import", "kind": "pinyin", "format": "future", "text": "bad", "request_id": ""}, map[string]any{"operation": "import", "kind": "english", "format": "standard", "text": "synthetic\tsynthetic\n", "request_id": "bad id"}}},
		scenario{name: "reset", actions: []any{map[string]any{"operation": "reset"}}},
	)
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			restore()
			if tc.prepare != nil {
				tc.prepare()
			}
			if tc.edition != "" {
				options["edition"] = tc.edition
			} else {
				delete(options, "edition")
			}
			var requests [][]byte
			for _, action := range tc.actions {
				requests = append(requests, dictionaryTestJSON(t, map[string]any{"options": options, "action": action}))
			}
			want := dictionaryOracle(t, requests)
			wantState := dictionaryWriteState(t, root)
			restore()
			if tc.prepare != nil {
				tc.prepare()
			}
			for i, request := range requests {
				got, rust := dictionaryWriteCall(t, selected, request)
				if rust || !bytes.Equal(got, want[i]) {
					t.Fatalf("frame=%d Go=%s Rust=%s fallback=%v", i, got, want[i], rust)
				}
			}
			if err := lib.CloseDatabases(); err != nil {
				t.Fatal(err)
			}
			if got := dictionaryWriteState(t, root); !bytes.Equal(got, wantState) {
				i := 0
				for i < len(got) && i < len(wantState) && got[i] == wantState[i] {
					i++
				}
				start := max(0, i-80)
				t.Fatalf("state differs for %s at %d: Go=%s Rust=%s", tc.name, i, got[start:min(len(got), i+200)], wantState[start:min(len(wantState), i+200)])
			}
		})
	}
}
