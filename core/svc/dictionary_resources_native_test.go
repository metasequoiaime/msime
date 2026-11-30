//go:build engine && bridge && (darwin || (linux && !android))

package svc

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"msime"
	"msime/core/base/sjson"
	"msime/core/edition"
	"msime/core/resources"
)

func TestDictionaryResourceSelectionMatchesRustHostAPI(t *testing.T) {
	selected, options, recorded := dictionaryReadNativeFixture(t)
	root := filepath.Dir(options["resources"].(string))
	state := filepath.Join(root, "state")
	if err := os.Mkdir(state, 0700); err != nil {
		t.Fatal(err)
	}
	options["preferences_directory"] = state
	baseline, err := edition.Full().ResourceSet()
	if err != nil {
		t.Fatal(err)
	}
	lock, err := fs.ReadFile(msime.ResourceLocks, "resources/language-dictionaries.lock.json")
	if err != nil {
		t.Fatal(err)
	}
	languageSet, err := resources.DecodeResourceSet(lock)
	if err != nil {
		t.Fatal(err)
	}
	contents := map[string][]byte{}
	// 其他上游固定发布的模型不能随词库更新改摘要；测试也使用锁定的真实字节。
	pinned := os.Getenv("MSIME_DICTIONARY_SENTENCE_MODEL")
	if pinned == "" {
		pinned = "../../target/fixtures/dictionary-read/sentence-model.safetensors"
	}
	model, err := os.ReadFile(pinned)
	if os.IsNotExist(err) {
		t.Skip("requires the pinned sentence-model fixture for full-edition update validation")
	}
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range baseline.Artifacts {
		if a.Name == "sentence-model.safetensors" {
			hash := sha256.Sum256(model)
			if uint64(len(model)) != a.Size || hex.EncodeToString(hash[:]) != a.SHA256 {
				t.Fatal("sentence-model fixture does not match the compiled lock")
			}
		}
	}
	contents["sentence-model.safetensors"] = model
	for _, name := range []string{"msime-cantonese.db", "msime-zhuyin.db", "msime-stroke.db"} {
		data, err := os.ReadFile(filepath.Join(recorded, name))
		if err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(root, "updated-"+name)
		if err := os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
		command := exec.CommandContext(t.Context(), "python3", "-c", `import sqlite3,sys
with sqlite3.connect(sys.argv[1]) as db: db.execute("UPDATE entries SET text=replace(text,'合成','更新')")`, path)
		if output, err := command.CombinedOutput(); err != nil {
			t.Fatalf("updated language fixture: %v %s", err, output)
		}
		contents[name], err = os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
	}
	contents["msime-japanese.dat"], err = os.ReadFile(filepath.Join(options["resources"].(string), "msime-japanese.dat"))
	if err != nil {
		t.Fatal(err)
	}
	writeSet := func(original resources.ResourceSet) (resources.ResourceSet, string) {
		t.Helper()
		set := original
		set.Artifacts = append([]resources.Artifact(nil), original.Artifacts...)
		for i := range set.Artifacts {
			a := &set.Artifacts[i]
			data, ok := contents[a.Name]
			if !ok {
				data = []byte("synthetic-" + a.Name)
			}
			hash := sha256.Sum256(data)
			a.SHA256 = hex.EncodeToString(hash[:])
			a.Size = uint64(len(data))
			if strings.HasPrefix(a.URL, "https://github.com/metasequoiaime/msime-dictionary/releases/download/") {
				a.URL = "https://github.com/metasequoiaime/msime-dictionary/releases/download/dict-v9999.0.0/" + a.Name
			}
		}
		generation, err := set.Generation()
		if err != nil {
			t.Fatal(err)
		}
		directory := filepath.Join(state, "dictionary-updates", "generations", generation)
		if err := os.MkdirAll(directory, 0700); err != nil {
			t.Fatal(err)
		}
		for _, a := range set.Artifacts {
			data, ok := contents[a.Name]
			if !ok {
				data = []byte("synthetic-" + a.Name)
			}
			if err := os.WriteFile(filepath.Join(directory, a.Name), data, 0600); err != nil {
				t.Fatal(err)
			}
		}
		return set, directory
	}
	desktop, desktopDir := writeSet(baseline)
	languages, languageDir := writeSet(languageSet)
	baselineGeneration, _ := baseline.Generation()
	selection := map[string]any{"baseline_generation": baselineGeneration, "version": "dict-v9999.0.0", "desktop": desktop, "languages": languages, "bundled_resources": options["resources"]}
	installed := filepath.Join(state, "dictionary-updates", "installed.json")
	if err := os.WriteFile(installed, dictionaryTestJSON(t, map[string]any{"active": selection, "previous": nil}), 0600); err != nil {
		t.Fatal(err)
	}
	options["language_dictionaries"] = languageDir
	frame := func() []byte {
		return dictionaryTestJSON(t, map[string]any{"options": options, "action": map[string]any{"operation": "browse", "kind": "cantonese", "query": "", "offset": 0, "limit": 10}})
	}
	request := frame()
	// 先由 Go 写出校验缓存，再让独立 Rust 进程读取，确认没有因格式不兼容重写。
	got, rust := dictionaryTestCall(t, selected, request)
	if rust || !bytes.Contains(got, []byte("更新甲")) {
		_, _, active := resources.SelectedResources(state, baseline)
		resolution := resources.NewDictionaryResolution(state, func() (resources.ResourceSet, bool) { return baseline, true })
		updated := resolution.UpdatedFile("msime-cantonese.db")
		native := dictionaryOracle(t, [][]byte{request})[0]
		t.Fatalf("updated resources not selected: Go=%s Rust=%s fallback=%v active=%v updated=%q", got, native, rust, active, updated)
	}
	var markers []string
	var identities []os.FileInfo
	for _, directory := range []string{desktopDir, languageDir} {
		path := filepath.Join(state, "dictionary-updates", "verification", filepath.Base(directory), "verified-resources.json")
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		markers = append(markers, path)
		identities = append(identities, info)
	}
	want := dictionaryOracle(t, [][]byte{request})[0]
	if !bytes.Equal(got, want) {
		t.Fatalf("updated Go=%s Rust=%s", got, want)
	}
	for i, path := range markers {
		info, err := os.Stat(path)
		if err != nil || !os.SameFile(info, identities[i]) {
			t.Fatalf("Rust rewrote Go verification marker: %v", err)
		}
	}
	// 已发布资源包用原来的固定清单描述，读取只要求目标文件在场。
	pack := filepath.Join(state, "resource-packs", "language-dictionaries")
	if err := os.MkdirAll(pack, 0700); err != nil {
		t.Fatal(err)
	}
	artifacts := make([]map[string]any, 0, len(languageSet.Artifacts))
	for _, a := range languageSet.Artifacts {
		artifacts = append(artifacts, map[string]any{"name": a.Name, "sha256": a.SHA256, "size": a.Size})
	}
	manifest := filepath.Join(pack, "msime-model.json")
	if err := os.WriteFile(manifest, dictionaryTestJSON(t, map[string]any{"pack": "language-dictionaries", "artifacts": artifacts}), 0600); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"msime-cantonese.db", "msime-zhuyin.db", "msime-stroke.db"} {
		data, err := os.ReadFile(filepath.Join(recorded, name))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(pack, name), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	path := filepath.Join(languageDir, "msime-cantonese.db")
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, bytes.Repeat([]byte("x"), int(info.Size())), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, info.ModTime().Add(time.Second), info.ModTime().Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	compare := func(label, fragment string) {
		t.Helper()
		request := frame()
		got, rust := dictionaryTestCall(t, selected, request)
		want := dictionaryOracle(t, [][]byte{request})[0]
		if rust || !bytes.Equal(got, want) || !bytes.Contains(got, []byte(fragment)) {
			t.Fatalf("%s Go=%s Rust=%s fallback=%v", label, got, want, rust)
		}
	}
	compare("damaged update falls back to published pack", "合成甲")
	oversized := dictionaryTestJSON(t, map[string]any{"pack": "language-dictionaries", "artifacts": artifacts, "padding": strings.Repeat("x", 64*1024)})
	if err := os.WriteFile(manifest, oversized, 0600); err != nil {
		t.Fatal(err)
	}
	compare("oversized published manifest is refused", `"available":false`)
	if err := os.Remove(manifest); err != nil {
		t.Fatal(err)
	}
	compare("damaged download cannot reenter through recorded directory", `"available":false`)
	options["language_dictionaries"] = recorded
	compare("recorded bundle remains available", "合成甲")
	options["language_dictionaries"] = state + "/dictionary-updates/../../languages"
	compare("download prefix retains parent components", `"available":false`)
	options["language_dictionaries"] = recorded
	if err := os.WriteFile(installed, dictionaryTestJSON(t, map[string]any{"active": nil, "previous": selection}), 0600); err != nil {
		t.Fatal(err)
	}
	compare("previous selection does not become active", "合成甲")
	// 校验标记字节仍使用原 serializer，不通过浮点数中转纳秒。
	marker := resources.ReadVerifiedMarker(markers[0])
	encoded, err := sjson.Marshal(marker)
	if err != nil {
		t.Fatal(err)
	}
	actual, err := os.ReadFile(markers[0])
	if err != nil || !bytes.Equal(encoded, actual) {
		t.Fatal("verification marker bytes changed")
	}
}
