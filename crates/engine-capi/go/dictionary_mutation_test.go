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
	"sync"
	"testing"
)

func TestDictionaryMutationPrimitivesAndWriterLifetime(t *testing.T) {
	f := newFixture(t)
	paths := DictionaryReadPaths{DictionaryRequestPaths: DictionaryRequestPaths{Resources: f.paths.Resources, UserData: f.paths.UserData, Cache: f.paths.Cache, Dictionaries: f.paths.Dictionaries, EnabledSchemes: []string{"quanpin"}}}
	for _, request := range []string{
		`{"operation":"validate","previous":false,"entry":{"kind":"cantonese","key":"NEI5 HOU2","value":"你好","weight":7}}`,
		`{"operation":"validate","previous":true,"entry":{"kind":"english","key":"synthetic","value":"synthetic","weight":9223372036854775807}}`,
	} {
		raw, err := f.lib.DictionaryEntryPrimitive([]byte(request))
		if err != nil || !bytes.Contains(raw, []byte(`"problem":null`)) {
			t.Fatal(string(raw), err)
		}
	}
	raw, err := f.lib.DictionaryEntryPrimitive([]byte(`{"operation":"normalize","key":"nihao","syllables":2}`))
	if err != nil || string(raw) != `"ni'hao"` {
		t.Fatal(string(raw), err)
	}
	// 随包预览不含此词，实际导入的读音必须取自工作代次。
	runPython(t, "-c", `import sqlite3,sys
with sqlite3.connect(sys.argv[1]) as db: db.execute("INSERT INTO tbl_2_h VALUES(\"he'cheng\",'hc','合成',10000)")`, filepath.Join(f.paths.Dictionaries, "msime-pinyin.db"))
	request, _ := json.Marshal(map[string]any{"operation": "pronunciation", "paths": paths, "word": "合成"})
	raw, err = f.lib.DictionaryEntryPrimitive(request)
	if err != nil || string(raw) != `"he'cheng"` {
		t.Fatal(string(raw), err)
	}
	writer, err := f.lib.OpenDictionaryWriter(paths)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = writer.Close() })
	if lease, err := f.lib.AcquireLease(f.paths, LeaseSession, 0); !errors.Is(err, StatusBusy) {
		if lease != nil {
			_ = lease.Release()
		}
		t.Fatalf("writer did not exclude readers: %v", err)
	}
	edit := []byte(`{"operation":"edit","edit":{"previous":null,"replacement":{"kind":"english","key":"synthetic","value":"synthetic","weight":7},"request_id":"synthetic-write"}}`)
	for i := 0; i < 2; i++ {
		raw, err = writer.Apply(edit)
		if err != nil || string(raw) != "true" {
			t.Fatal(string(raw), err)
		}
	}
	batch := []byte(`{"operation":"batch","edits":[{"previous":null,"replacement":{"kind":"english","key":"synthetic-batch","value":"synthetic batch","weight":9},"request_id":"synthetic-batch-1"},{"previous":null,"replacement":{"kind":"wubi","key":"abcde","value":"合成","weight":11},"request_id":"synthetic-batch-2"}]}`)
	raw, err = writer.Apply(batch)
	if err != nil || string(raw) != `[true,false]` {
		t.Fatal(string(raw), err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := writer.Apply(edit); !errors.Is(err, StatusInvalidArgument) {
		t.Fatal("closed writer accepted request", err)
	}
	lease, err := f.lib.AcquireLease(f.paths, LeaseSession, 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := lease.Release(); err != nil {
		t.Fatal(err)
	}
	writer, err = f.lib.OpenDictionaryWriter(paths)
	if err != nil {
		t.Fatal(err)
	}
	var wait sync.WaitGroup
	for i := 0; i < 4; i++ {
		wait.Add(1)
		go func() { defer wait.Done(); _ = writer.Close() }()
	}
	wait.Wait()
}

func TestDictionaryMutationRejectsRealOldABI(t *testing.T) {
	if staticVariant {
		t.Skip("old library loading uses the dynamic variant")
	}
	path := os.Getenv("MSIME_ENGINE_OLD_WRITE_LIB")
	if path == "" {
		t.Skip("requires the frozen real ABI 1.20 image")
	}
	if os.Getenv("MSIME_ENGINE_OLD_WRITE_CHILD") == "" {
		executable, err := os.Executable()
		if err != nil {
			t.Fatal(err)
		}
		command := exec.CommandContext(t.Context(), executable, "-test.run=^TestDictionaryMutationRejectsRealOldABI$", "-test.v")
		command.Env = append(os.Environ(), "MSIME_ENGINE_OLD_WRITE_CHILD=1")
		if output, err := command.CombinedOutput(); err != nil {
			t.Fatalf("old write ABI: %v %s", err, output)
		}
		return
	}
	library, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if library.ABIVersion() != 1<<16|20 {
		t.Fatal("not ABI 1.20")
	}
	if _, err := library.DictionaryEntryPrimitive([]byte(`{"operation":"normalize","key":"nihao","syllables":2}`)); !errors.Is(err, StatusUnsupported) {
		t.Fatal(err)
	}
	if _, err := library.OpenDictionaryWriter(DictionaryReadPaths{}); !errors.Is(err, StatusUnsupported) {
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
	raw, err := library.DictionaryExportRead(paths, true, 0, 10)
	if err != nil || !bytes.Contains(raw, []byte(`"entries":[]`)) {
		t.Fatal(string(raw), err)
	}
}
