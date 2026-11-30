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

func TestDictionaryReadPrimitives(t *testing.T) {
	f := newFixture(t)
	paths := DictionaryReadPaths{DictionaryRequestPaths: DictionaryRequestPaths{Resources: f.paths.Resources, UserData: f.paths.UserData, Cache: f.paths.Cache, Dictionaries: f.paths.Dictionaries, EnabledSchemes: []string{"quanpin"}}}
	for _, request := range []string{
		`{"operation":"personal","offset":0,"limit":10}`,
		`{"operation":"table","kind":"pinyin","query":"ni","offset":0,"limit":1}`,
		`{"operation":"export","kind":"pinyin","offset":0,"limit":10}`,
		`{"operation":"resource","kind":"korean_hanja","query":"","offset":0,"limit":1}`,
		`{"operation":"resource","kind":"japanese","query":"","offset":0,"limit":1}`,
	} {
		if bytes.Contains([]byte(request), []byte(`"export"`)) {
			if err := f.lib.UserDictEdit(f.paths, UserDictEdit{Replacement: &Entry{Kind: "pinyin", Key: "ni'hao", Value: "妮好", Weight: 17}, RequestID: "synthetic-read-primitives"}); err != nil {
				t.Fatal(err)
			}
		}
		raw, err := f.lib.DictionaryRead(paths, []byte(request))
		var page struct {
			Entries []struct {
				UserInserted bool `json:"user_inserted"`
			}
			HasMore   bool `json:"has_more"`
			Available bool
		}
		if err != nil || json.Unmarshal(raw, &page) != nil || page.Entries == nil {
			t.Fatalf("request=%s response=%s err=%v", request, raw, err)
		}
		if bytes.Contains([]byte(request), []byte(`"table"`)) && (len(page.Entries) != 1 || page.Entries[0].UserInserted || !page.HasMore) {
			t.Fatalf("table page=%s", raw)
		}
		if bytes.Contains([]byte(request), []byte(`"export"`)) && (len(page.Entries) == 0 || bytes.Contains(raw, []byte("user_inserted"))) {
			t.Fatalf("export invented a source: %s", raw)
		}
	}
}

func TestDictionaryReadActualOldABI(t *testing.T) {
	if staticVariant {
		t.Skip("old library loading uses the dynamic variant")
	}
	path := os.Getenv("MSIME_ENGINE_OLD_READ_LIB")
	if path == "" {
		t.Skip("requires the frozen real ABI 1.18 image")
	}
	if os.Getenv("MSIME_ENGINE_OLD_READ_CHILD") == "" {
		executable, err := os.Executable()
		if err != nil {
			t.Fatal(err)
		}
		command := exec.CommandContext(t.Context(), executable, "-test.run=^TestDictionaryReadActualOldABI$", "-test.v")
		command.Env = append(os.Environ(), "MSIME_ENGINE_OLD_READ_CHILD=1")
		if output, err := command.CombinedOutput(); err != nil {
			t.Fatalf("old ABI child: %v %s", err, output)
		}
		return
	}
	library, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if library.ABIVersion() != 1<<16|18 {
		t.Fatal("fixture is not ABI 1.18")
	}
	if _, err := library.DictionaryRead(DictionaryReadPaths{}, []byte(`{"operation":"personal","offset":0,"limit":10}`)); !errors.Is(err, StatusUnsupported) {
		t.Fatalf("new primitive on old library: %v", err)
	}
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	paths := DictionaryRequestPaths{EnabledSchemes: []string{"quanpin"}}
	for i, field := range []*string{&paths.Resources, &paths.UserData, &paths.Cache, &paths.Dictionaries} {
		*field = filepath.Join(root, string(rune('a'+i)))
		if err := os.Mkdir(*field, 0700); err != nil {
			t.Fatal(err)
		}
	}
	page, err := library.DictionaryRequest(paths, []byte(`{"operation":"list","kind":"quick_phrase","offset":0,"limit":10}`))
	if err != nil || !bytes.Contains(page, []byte(`"entries":[]`)) {
		t.Fatalf("old ABI 1.14 call: %s %v", page, err)
	}
}
