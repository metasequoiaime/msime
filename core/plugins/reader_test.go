package plugins

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

type readerValidator func([]byte, []string, []string, uint32) (string, error)

func (validate readerValidator) ValidateScriptModule(module []byte, permissions, hooks []string, pages uint32) (string, error) {
	return validate(module, permissions, hooks, pages)
}

func readerFixture(t *testing.T) (string, map[string][]byte) {
	t.Helper()
	if !Script.Supported() {
		t.Skip("此平台没有脚本插件")
	}
	manifest := scriptManifest("permissions=[]") + "data=['b.bin','a.bin']\n"
	files := map[string][]byte{ManifestName: []byte(manifest), "main.wasm": []byte("synthetic-module"), "b.bin": []byte("synthetic-b"), "a.bin": []byte("synthetic-a"), "README.txt": []byte("synthetic notice")}
	directory := filepath.Join(t.TempDir(), "script", "synthetic")
	if err := os.MkdirAll(directory, 0700); err != nil {
		t.Fatal(err)
	}
	for name, data := range files {
		if err := os.WriteFile(filepath.Join(directory, name), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	return directory, files
}

func TestReaderScriptSourceAndArchiveUseSameVerifiedSnapshot(t *testing.T) {
	directory, files := readerFixture(t)
	calls := 0
	reader := Reader{ScriptValidator: readerValidator(func(module []byte, permissions, hooks []string, pages uint32) (string, error) {
		calls++
		if string(module) != "synthetic-module" || len(permissions) != 0 || !reflect.DeepEqual(hooks, []string{"commit"}) || pages != 16 {
			t.Fatal("wrong module declaration")
		}
		return "", nil
	})}
	pack, err := reader.ReadSource(directory)
	if err != nil || !reader.CanReadKind(Script) || !reflect.DeepEqual(pack.Files, files) {
		t.Fatalf("snapshot: %#v err=%v", pack, err)
	}
	expected := ScriptContentHash(files[ManifestName], files["main.wasm"], [][]byte{files["b.bin"], files["a.bin"]})
	if pack.Summary["content_hash"] != expected || pack.Summary["data_bytes"] != uint64(len(files["a.bin"])+len(files["b.bin"])) {
		t.Fatalf("script summary: %#v", pack.Summary)
	}
	packed, err := reader.PackCommunity(filepath.Dir(filepath.Dir(directory)), Script, "synthetic")
	if err != nil {
		t.Fatal(err)
	}
	checked, err := reader.ReadArchiveBytes(packed.Archive)
	if err != nil || checked.Summary["content_hash"] != expected || !reflect.DeepEqual(checked.Files, files) {
		t.Fatalf("archive: %#v err=%v", checked, err)
	}
	if calls != 4 {
		t.Fatalf("source, pack, archive recheck and installed recheck calls=%d", calls)
	}
	if _, err := ReadSource(directory); !errors.Is(err, ErrNeedsNative) {
		t.Fatal("missing validator accepted script")
	}
}

func TestReaderScriptCatalogSeparatesModuleProblemsFromEngineFailure(t *testing.T) {
	directory, _ := readerFixture(t)
	root := filepath.Dir(filepath.Dir(directory))
	reader := Reader{ScriptValidator: readerValidator(func([]byte, []string, []string, uint32) (string, error) { return "synthetic-module-problem", nil })}
	catalog, err := reader.Scan(root, "", "", true)
	if err != nil || len(catalog.Packages) != 0 || len(catalog.Issues) != 1 || !strings.Contains(catalog.Issues[0].Reason, "synthetic-module-problem") {
		t.Fatalf("module issue: %#v %v", catalog, err)
	}
	reader.ScriptValidator = readerValidator(func([]byte, []string, []string, uint32) (string, error) {
		return "", errors.New("synthetic-engine-failure")
	})
	_, err = reader.Scan(root, "", "", true)
	assertFailure(t, err, "engine_error", "")
	catalog, err = reader.Scan(root, "", "", false)
	if err != nil || len(catalog.Packages) != 0 || len(catalog.Issues) != 0 {
		t.Fatalf("script filter: %#v %v", catalog, err)
	}
}

func TestReaderModuleFailureDoesNotAlterFiles(t *testing.T) {
	directory, files := readerFixture(t)
	reader := Reader{ScriptValidator: readerValidator(func([]byte, []string, []string, uint32) (string, error) { return "synthetic-rejection", nil })}
	_, err := reader.ReadSource(directory)
	assertFailure(t, err, "plugin_invalid", "main.wasm 不是有效的脚本模块：synthetic-rejection")
	for name, before := range files {
		after, err := os.ReadFile(filepath.Join(directory, name))
		if err != nil || !bytes.Equal(before, after) {
			t.Fatalf("read changed %s", name)
		}
	}
}
