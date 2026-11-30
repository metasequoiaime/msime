// SPDX-License-Identifier: MPL-2.0

//go:build msime_engine_lib

package msimeengine

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestDictionaryExportReadPrimitives(t *testing.T) {
	f := newFixture(t)
	paths := DictionaryReadPaths{DictionaryRequestPaths: DictionaryRequestPaths{Resources: f.paths.Resources, UserData: f.paths.UserData, Cache: f.paths.Cache, Dictionaries: f.paths.Dictionaries, EnabledSchemes: []string{"quanpin"}}}
	if raw, err := f.lib.DictionaryExportRead(paths, true, 0, 10); err != nil || !bytes.Contains(raw, []byte(`"entries":[]`)) {
		t.Fatalf("empty journal: %s %v", raw, err)
	}
	if err := f.lib.UserDictEdit(f.paths, UserDictEdit{Replacement: &Entry{Kind: "english", Key: "synthetic", Value: "synthetic", Weight: 17}, RequestID: "synthetic-export-all"}); err != nil {
		t.Fatal(err)
	}
	runPython(t, "-c", `import sqlite3,sys
with sqlite3.connect(sys.argv[1]) as db:
 db.executemany('INSERT INTO user_dictionary_operations(dictionary,key,value,operation,weight,user_inserted) VALUES(?,?,?,?,?,?)',[('pinyin',"ni'hao",'你好','upsert',23,0),('pinyin','ni','你','upsert',29,0)])`, filepath.Join(f.paths.UserData, "msime_user.db"))
	for _, learned := range []bool{false, true} {
		raw, err := f.lib.DictionaryExportRead(paths, learned, 0, 10)
		var page struct {
			Entries []struct {
				Kind  string `json:"kind"`
				Value string `json:"value"`
			} `json:"entries"`
			HasMore   bool `json:"has_more"`
			Available bool `json:"available"`
		}
		if err != nil || json.Unmarshal(raw, &page) != nil || page.Entries == nil || page.HasMore || !page.Available || bytes.Contains(raw, []byte("user_inserted")) {
			t.Fatalf("learned=%v raw=%s err=%v", learned, raw, err)
		}
		want := 1
		if learned {
			want = 2
		}
		if len(page.Entries) != want || page.Entries[0].Kind != "english" || page.Entries[0].Value != "synthetic" {
			t.Fatal(string(raw))
		}
		if learned && page.Entries[1].Value != "你好" {
			t.Fatal(string(raw))
		}
	}
	raw, err := f.lib.DictionaryExportRead(paths, true, 0, 1)
	if err != nil || !bytes.Contains(raw, []byte(`"has_more":true`)) {
		t.Fatal(string(raw), err)
	}
	raw, err = f.lib.DictionaryExportRead(paths, true, 1, 1)
	if err != nil || !bytes.Contains(raw, []byte(`"value":"你好"`)) || !bytes.Contains(raw, []byte(`"has_more":false`)) {
		t.Fatal(string(raw), err)
	}
	if _, err := f.lib.DictionaryExportRead(paths, true, 0, 0); err == nil {
		t.Fatal("invalid page accepted")
	}
}

func TestDictionaryExportReadActualOldABI(t *testing.T) {
	if staticVariant {
		t.Skip("old library loading uses the dynamic variant")
	}
	path := os.Getenv("MSIME_ENGINE_OLD_COUNT_LIB")
	if path == "" {
		t.Skip("requires the frozen real ABI 1.19 image")
	}
	if os.Getenv("MSIME_ENGINE_OLD_COUNT_CHILD") == "" {
		executable, err := os.Executable()
		if err != nil {
			t.Fatal(err)
		}
		command := exec.CommandContext(t.Context(), executable, "-test.run=^TestDictionaryExportReadActualOldABI$", "-test.v")
		command.Env = append(os.Environ(), "MSIME_ENGINE_OLD_COUNT_CHILD=1")
		if output, err := command.CombinedOutput(); err != nil {
			t.Fatalf("old count ABI child: %v %s", err, output)
		}
		return
	}
	library, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if library.ABIVersion() != 1<<16|19 {
		t.Fatal("fixture is not ABI 1.19")
	}
	if _, err := library.DictionaryExportRead(DictionaryReadPaths{}, true, 0, 10); !errors.Is(err, StatusUnsupported) {
		t.Fatal(err)
	}
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	paths := DictionaryReadPaths{DictionaryRequestPaths: DictionaryRequestPaths{EnabledSchemes: []string{"quanpin"}}}
	for i, field := range []*string{&paths.Resources, &paths.UserData, &paths.Cache, &paths.Dictionaries} {
		*field = filepath.Join(root, string(rune('a'+i)))
		if err := os.Mkdir(*field, 0700); err != nil {
			t.Fatal(err)
		}
	}
	raw, err := library.DictionaryRead(paths, []byte(`{"operation":"resource","kind":"korean_hanja","query":"","offset":0,"limit":1}`))
	if err != nil || !bytes.Contains(raw, []byte(`"available":true`)) {
		t.Fatal(string(raw), err)
	}
}
