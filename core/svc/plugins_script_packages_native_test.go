//go:build bridge

package svc

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"testing"
	"time"

	"msime/core/engine"
	"msime/core/plugins"
	"msime/core/wire"
)

func scriptPackageEngine(t *testing.T) *engine.Engine {
	t.Helper()
	if !plugins.Script.Supported() {
		t.Skip("此平台没有脚本插件")
	}
	path := os.Getenv("MSIME_ENGINE_LIB")
	if path == "" {
		t.Fatal("MSIME_ENGINE_LIB must name ABI 1.16 with scripts")
	}
	selected, err := engine.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, known, err := selected.ScriptImportWithoutPage(); err != nil || !known {
		t.Fatalf("build info was required: known=%v err=%v", known, err)
	}
	return selected
}

func scriptPackageBinary(t *testing.T, variant string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "crates", "engine-capi", "tests", "fixtures", "script-validation-"+variant+".wasm"))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func scriptPackageRequest(t *testing.T, request map[string]any, validator plugins.ScriptModuleValidator) any {
	t.Helper()
	core := wire.New(wire.Options{})
	defer core.Close()
	pluginsRegister(core, &Deps{ScriptModuleValidator: validator, Rust: skinResourcesRustMustNotRun{}})
	input, err := json.Marshal(request)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := core.Call(context.Background(), "plugins", input)
	if err != nil {
		t.Fatal(err)
	}
	var result any
	if err := json.Unmarshal(raw, &result); err != nil {
		t.Fatal(err)
	}
	return result
}

func nativeScriptSource(t *testing.T, variant string) (string, string) {
	t.Helper()
	permissions, binary := "[]", scriptPackageBinary(t, "trap-init")
	if variant == "storage" {
		permissions, binary = "['read_commit','persist_data']", scriptPackageBinary(t, "storage")
	}
	if variant == "rewrite" {
		permissions, binary = "['read_commit','rewrite_commit']", scriptPackageBinary(t, "rewrite")
	}
	if variant == "invalid" {
		binary = []byte("synthetic-invalid-module")
	}
	root, hash := grantSetFixture(t, t.TempDir(), "synthetic", permissions, binary)
	return filepath.Join(root, "script", "synthetic"), hash
}

func TestScriptImportAndCatalogMatchRust(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("目录权限与链接事务矩阵在 Unix 上对照")
	}
	validator := scriptPackageEngine(t)
	type comparison struct {
		name     string
		newKind  bool
		response any
		root     string
		state    removalState
		files    map[string]removalFileState
	}
	var cases []comparison
	var requests []map[string]any
	start := time.Now().UnixMicro()
	add := func(name, variant, document, target string, page bool) {
		t.Helper()
		source, hash := nativeScriptSource(t, variant)
		var pair []map[string]any
		var roots []string
		for range 2 {
			state := t.TempDir()
			root := filepath.Join(state, "plugins")
			pack := filepath.Join(root, "script", "synthetic")
			switch target {
			case "directory", "readonly kind":
				writeScriptTestFile(t, filepath.Join(pack, "old.txt"), []byte("synthetic-old"))
			case "file":
				writeScriptTestFile(t, pack, []byte("synthetic-stray"))
			case "link":
				outside := t.TempDir()
				marker := filepath.Join(outside, "marker")
				writeScriptTestFile(t, marker, []byte("synthetic-outside"))
				if err := os.MkdirAll(filepath.Dir(pack), 0700); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(outside, pack); err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() {
					data, err := os.ReadFile(marker)
					if err != nil || string(data) != "synthetic-outside" {
						t.Error("script replacement followed outside target")
					}
				})
			}
			writeScriptTestFile(t, filepath.Join(root, plugins.ScriptSettingsFile), []byte(`{"format_version":1,"revision":7,"plugins":{"synthetic":{"values":{"number":5},"storage_epoch":2}}}`))
			writeScriptTestFile(t, filepath.Join(root, plugins.ScriptDataDirectory, "synthetic.bin"), []byte("synthetic-storage"))
			switch document {
			case "broken":
				writeScriptTestFile(t, filepath.Join(root, plugins.ScriptGrantsFile), []byte("broken"))
			case "unknown":
				writeScriptTestFile(t, filepath.Join(root, plugins.ScriptGrantsFile), []byte(`{"format_version":2,"plugins":true}`))
			case "other":
				writeGrantDocument(t, root, 7, []any{scriptGrantRow("other", false)})
			case "same", "changed", "wrap":
				row := scriptGrantRow("synthetic", true, "persist_data")
				row["hash"] = hash
				if document == "changed" {
					row["hash"] = syntheticGrantHash
				}
				revision := uint64(plugins.MaxScriptRevision - 2)
				if document == "wrap" {
					revision = plugins.MaxScriptRevision - 1
				}
				writeGrantDocument(t, root, revision, []any{row, scriptGrantRow("other", false)})
			}
			if target == "readonly kind" {
				parent := filepath.Dir(pack)
				if err := os.Chmod(parent, 0500); err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() { _ = os.Chmod(parent, 0700) })
			}
			pair = append(pair, map[string]any{"state_root": state, "script_page": page, "action": map[string]string{"operation": "import", "source": source}})
			roots = append(roots, root)
		}
		result := scriptPackageRequest(t, pair[0], validator)
		cases = append(cases, comparison{name: name, newKind: target == "missing", response: result, root: roots[1], state: removalSnapshot(roots[0], "script", "synthetic"), files: scriptInstalledFiles(roots[0])})
		requests = append(requests, pair[1])
	}
	for _, document := range []string{"missing", "broken", "unknown", "other", "same", "changed", "wrap"} {
		for _, target := range []string{"missing", "directory", "file", "link", "readonly kind"} {
			add(document+" / "+target, "plain", document, target, true)
		}
	}
	for _, variant := range []string{"storage", "rewrite"} {
		for _, document := range []string{"missing", "same", "changed"} {
			add(variant+" / "+document, variant, document, "directory", true)
		}
	}
	allow, _, _ := validator.ScriptImportWithoutPage()
	if allow {
		add("development without page", "plain", "changed", "directory", false)
	}
	expected := nativePluginResponses(t, requests)
	end := time.Now().UnixMicro()
	probe := filepath.Join(t.TempDir(), "ordinary-directory")
	if err := os.Mkdir(probe, 0777); err != nil {
		t.Fatal(err)
	}
	probeInfo, err := os.Stat(probe)
	if err != nil {
		t.Fatal(err)
	}
	normalize := func(file removalFileState) removalFileState {
		var document struct {
			Revision uint64 `json:"revision"`
		}
		if file.Readable && json.Unmarshal(file.Data, &document) == nil && document.Revision >= uint64(start) && document.Revision <= uint64(end) {
			file.Data = bytes.Replace(file.Data, []byte(fmt.Sprintf(`"revision": %d`, document.Revision)), []byte(`"revision": 0`), 1)
		}
		return file
	}
	for i, tc := range cases {
		if !reflect.DeepEqual(tc.response, expected[i]) {
			t.Errorf("%s\nGo: %#v\nRust: %#v", tc.name, tc.response, expected[i])
		}
		native := removalSnapshot(tc.root, "script", "synthetic")
		actual := tc.state
		actual.Grants, native.Grants = normalize(actual.Grants), normalize(native.Grants)
		if tc.newKind {
			// 保留 Go 存储原语的私有目录规则；Rust 的 create_dir_all 则跟随 umask，分别断言后比较其余状态。
			if actual.Kind.Mode != 0700 || native.Kind.Mode != uint32(probeInfo.Mode().Perm()) {
				t.Errorf("%s new kind modes: Go=%o Rust=%o ordinary mkdir=%o", tc.name, actual.Kind.Mode, native.Kind.Mode, probeInfo.Mode().Perm())
			}
			native.Kind.Mode = actual.Kind.Mode
		}
		if !reflect.DeepEqual(actual, native) {
			t.Errorf("%s state differs: grants=%v settings=%v data=%v pack=%v kind=%v leftovers=%v lock=%v", tc.name, reflect.DeepEqual(actual.Grants, native.Grants), reflect.DeepEqual(actual.Settings, native.Settings), reflect.DeepEqual(actual.Data, native.Data), reflect.DeepEqual(actual.Pack, native.Pack), reflect.DeepEqual(actual.Kind, native.Kind), actual.OldDirectories == native.OldDirectories, actual.Lock == native.Lock)
		}
		if files := scriptInstalledFiles(tc.root); !reflect.DeepEqual(tc.files, files) {
			t.Errorf("%s package files differ\nGo: %#v\nRust: %#v", tc.name, tc.files, files)
		}
	}
	t.Logf("%d 个导入应答、授权、设置、存储、包内容及权限与 Rust 对照", len(cases))
	t.Log("新建类别目录分别验证 Go 0700 与 Rust 的 umask 结果；未修改既有输入条件或放宽文件、已有目录的权限比较")
}

func scriptInstalledFiles(root string) map[string]removalFileState {
	path := filepath.Join(root, "script", "synthetic")
	info, err := os.Lstat(path)
	if err != nil || !info.IsDir() {
		return nil
	}
	names, err := os.ReadDir(path)
	if err != nil {
		return nil
	}
	files := make(map[string]removalFileState)
	for _, entry := range names {
		files[entry.Name()] = removalFile(filepath.Join(path, entry.Name()))
	}
	return files
}

func TestScriptSourceZIPAndCatalogResponsesMatchRust(t *testing.T) {
	validator := scriptPackageEngine(t)
	var requests []map[string]any
	var responses []any
	var names []string
	add := func(name string, request map[string]any) {
		names = append(names, name)
		responses = append(responses, scriptPackageRequest(t, request, validator))
		requests = append(requests, request)
	}
	for _, variant := range []string{"plain", "storage", "rewrite", "invalid"} {
		for _, zipSource := range []bool{false, true} {
			source, _ := nativeScriptSource(t, variant)
			if zipSource {
				var output bytes.Buffer
				writer := zip.NewWriter(&output)
				for _, name := range []string{"plugin.toml", "main.wasm"} {
					body, err := os.ReadFile(filepath.Join(source, name))
					if err != nil {
						t.Fatal(err)
					}
					member, err := writer.Create("wrapped/" + name)
					if err != nil {
						t.Fatal(err)
					}
					if _, err := member.Write(body); err != nil {
						t.Fatal(err)
					}
				}
				if err := writer.Close(); err != nil {
					t.Fatal(err)
				}
				source = filepath.Join(t.TempDir(), "source.zip")
				writeScriptTestFile(t, source, output.Bytes())
			}
			for _, page := range []bool{false, true} {
				add(fmt.Sprintf("source %s zip=%v page=%v", variant, zipSource, page), map[string]any{"state_root": t.TempDir(), "script_page": page, "action": map[string]string{"operation": "import", "source": source}})
			}
		}
	}
	for _, variant := range []string{"plain", "storage", "rewrite", "invalid", "wrong id", "wrong kind", "missing module", "official"} {
		state := t.TempDir()
		root := filepath.Join(state, "plugins")
		body := scriptPackageBinary(t, "trap-init")
		permissions := "[]"
		if variant == "storage" {
			body, permissions = scriptPackageBinary(t, "storage"), "['read_commit','persist_data']"
		}
		if variant == "rewrite" {
			body, permissions = scriptPackageBinary(t, "rewrite"), "['read_commit','rewrite_commit']"
		}
		if variant == "invalid" {
			body = []byte("invalid-module")
		}
		grantSetFixture(t, state, "synthetic", permissions, body)
		pack := filepath.Join(root, "script", "synthetic")
		if variant == "wrong id" {
			manifest, err := os.ReadFile(filepath.Join(pack, "plugin.toml"))
			if err != nil {
				t.Fatal(err)
			}
			writeScriptTestFile(t, filepath.Join(pack, "plugin.toml"), bytes.Replace(manifest, []byte("id='synthetic'"), []byte("id='other'"), 1))
		}
		if variant == "wrong kind" {
			destination := filepath.Join(root, "wordbook")
			if err := os.MkdirAll(destination, 0700); err != nil {
				t.Fatal(err)
			}
			if err := os.Rename(pack, filepath.Join(destination, "synthetic")); err != nil {
				t.Fatal(err)
			}
		}
		if variant == "missing module" {
			if err := os.Remove(filepath.Join(pack, "main.wasm")); err != nil {
				t.Fatal(err)
			}
		}
		for _, page := range []bool{false, true} {
			request := map[string]any{"state_root": state, "script_page": page, "action": map[string]string{"operation": "catalog"}}
			if variant == "official" {
				official := t.TempDir()
				grantSetFixture(t, official, "uuid", "[]", body)
				request["plugin_packs"] = filepath.Join(official, "plugins")
			}
			add(fmt.Sprintf("catalog %s page=%v", variant, page), request)
		}
	}
	expected := nativePluginResponses(t, requests)
	for i, got := range responses {
		if !reflect.DeepEqual(got, expected[i]) {
			t.Errorf("%s\nGo: %#v\nRust: %#v", names[i], got, expected[i])
		}
	}
	t.Logf("%d 个目录、ZIP、模块问题及授权页过滤应答与 Rust 对照", len(requests))
}
