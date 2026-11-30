//go:build bridge

package plugins

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func minimalScriptModule() []byte {
	module := []byte("\x00asm\x01\x00\x00\x00")
	section := func(id byte, content []byte) {
		module = append(module, id, byte(len(content)))
		module = append(module, content...)
	}
	section(1, []byte{2, 0x60, 0, 1, 0x7f, 0x60, 1, 0x7f, 1, 0x7f})
	section(3, []byte{2, 0, 1})
	section(5, []byte{1, 0, 1})
	exports := []byte{3}
	for i, name := range []string{"memory", "msime_abi", "msime_on_event"} {
		exports = append(exports, byte(len(name)))
		exports = append(exports, []byte(name)...)
		if i == 0 {
			exports = append(exports, 2, 0)
		} else {
			exports = append(exports, 0, byte(i-1))
		}
	}
	section(7, exports)
	section(10, []byte{2, 4, 0, 0x41, 1, 0x0b, 4, 0, 0x41, 0, 0x0b})
	return module
}

func TestScriptManifestMatchesRustHostAPI(t *testing.T) {
	if !Script.Supported() {
		t.Skip("此平台没有脚本插件")
	}
	library := os.Getenv("MSIME_PLUGIN_RUST_LIBRARY")
	if library == "" {
		t.Fatal("MSIME_PLUGIN_RUST_LIBRARY must name the built Rust Host API library")
	}
	type result struct {
		name     string
		pack     *Package
		err      error
		manifest []byte
		module   []byte
		data     [][]byte
	}
	var cases []result
	var requests []map[string]any
	base := "abi=1\nmodule='main.wasm'\nhooks=['commit']\n"
	quote := func(value any) string {
		raw, err := json.Marshal(value)
		if err != nil {
			t.Fatal(err)
		}
		return string(raw)
	}
	add := func(name, permissions, body string, files map[string][]byte) {
		t.Helper()
		manifest := []byte("schema_version=2\nkind='script'\nid='synthetic'\nname='合成'\nversion='1'\nlicense='MIT'\npermissions=" + permissions + "\n[script]\n" + body)
		module := minimalScriptModule()
		if files == nil {
			files = map[string][]byte{}
		}
		files[ManifestName] = manifest
		files["main.wasm"] = module
		sizes := map[string]int64{}
		source := t.TempDir()
		for name, data := range files {
			sizes[name] = int64(len(data))
			if err := os.WriteFile(filepath.Join(source, name), data, 0600); err != nil {
				t.Fatal(err)
			}
		}
		pack, err := checkManifest(manifest, sizes, func(string) ([]byte, error) { return nil, nil })
		var data [][]byte
		if err == nil {
			if names, ok := pack.Summary["data"].([]string); ok {
				for _, name := range names {
					data = append(data, files[name])
				}
			}
		}
		cases = append(cases, result{name: name, pack: pack, err: err, manifest: manifest, module: module, data: data})
		requests = append(requests, map[string]any{"state_root": t.TempDir(), "script_page": true, "action": map[string]any{"operation": "import", "source": source}})
	}
	add("base", "[]", base, nil)
	for bits := 0; bits < 1<<len(scriptCapabilities); bits++ {
		permissions := []string{}
		for i, name := range scriptCapabilities {
			if bits&(1<<i) != 0 {
				permissions = append(permissions, name)
			}
		}
		add(fmt.Sprintf("capabilities-%d", bits), quote(permissions), base, nil)
	}
	for _, permissions := range []string{"1", "[1]", "['future']", "['read_commit','read_commit']"} {
		add("bad permissions "+permissions, permissions, base, nil)
	}
	for _, body := range []string{
		"abi=2\nmodule='main.wasm'\nhooks=['commit']", "abi=1\nhooks=['commit']", "abi=1\nmodule='../main.wasm'\nhooks=['commit']", "abi=1\nmodule='other.txt'\nhooks=['commit']", "abi=1\nmodule='missing.wasm'\nhooks=['commit']",
		strings.Replace(base, "['commit']", "[]", 1), strings.Replace(base, "['commit']", "1", 1), strings.Replace(base, "['commit']", "[1]", 1), strings.Replace(base, "['commit']", "['future']", 1), strings.Replace(base, "['commit']", "['commit','commit']", 1),
		base + "memory_pages=0", base + "memory_pages=65", base + "memory_pages=1.5", base + "memory_pages=64", base + "unknown=1", base + "commands=[]", base + "commands=1", base + "settings=[]", base + "settings=1", base + "data=[]", base + "data=1", base + "data=[1]", base + "data=['../x.bin']", base + "data=['main.wasm']", base + "data=['missing.bin']",
	} {
		add("body "+body, "[]", body, nil)
	}
	for _, trigger := range []string{"a", "A", "rq", "riq", "datex", "uuid", "uuidx", strings.Repeat("z", 17), "zz"} {
		body := strings.Replace(base, "['commit']", "['command']", 1) + "commands=[{trigger=" + quote(trigger) + ",title='合成'}]"
		add("trigger "+trigger, "['provide_commands']", body, nil)
	}
	for _, title := range []string{"", "日期", " 合成", "合成 ", "😀😀😀😀😀😀😀😀", "😀😀😀😀😀😀😀😀😀", "a\n", "a\u200b", "a\ufe0f", "a\ufe0e", "a\ufe00", "a\u2800", "a\U000e0100"} {
		body := strings.Replace(base, "['commit']", "['command']", 1) + "commands=[{trigger='zz',title=" + quote(title) + "}]"
		add("command title "+quote(title), "['provide_commands']", body, nil)
	}
	for _, extra := range []string{
		"commands=[{trigger='zz',title='合成',arguments='extended'}]", "commands=[{trigger='zz',title='合成',arguments='bad'}]", "commands=[{trigger='zz',title='合成'},{trigger='zzq',title='另一个'}]", "commands=[{trigger='zz',title='合成'},{trigger='zz',title='另一个'}]", "commands=[{trigger='zz',title='合成',extra=1}]",
	} {
		add(extra, "['provide_commands']", strings.Replace(base, "['commit']", "['command']", 1)+extra, nil)
	}
	settings := []string{"type='bool'\ndefault=true", "type='bool'\ndefault=1", "type='bool'", "type='bool'\ndefault=true\nmin=1", "type='future'\ndefault=1", "default=true", "type='number'\nmin=-5\nmax=100\ndefault=7", "type='number'\nmin=5\nmax=1\ndefault=3", "type='number'\nmin=0\nmax=3000000000\ndefault=1", "type='number'\nmin=0.5\nmax=3\ndefault=1", "type='text'\nmax_length=4\ndefault='😀ab'", "type='text'\nmax_length=2\ndefault='😀x'", "type='text'\nmax_length=0\ndefault=''", "type='text'\nmax_length=257\ndefault=''", "type='choice'\noptions=[{value='a',title='A'},{value='b',title='B'}]\ndefault='b'", "type='choice'\noptions=[{value='a',title='A'}]\ndefault='a'", "type='choice'\noptions=[{value='a',title='A'},{value='a',title='B'}]\ndefault='a'", "type='choice'\noptions=[{value='a',title='A'},{value='b',title='B'}]\ndefault='c'", "type='choice'\noptions=[{value='a',title='A',extra=1},{value='b',title='B'}]\ndefault='b'"}
	for _, setting := range settings {
		add("setting "+setting, "[]", base+"[[script.settings]]\nkey='k'\ntitle='标题'\n"+setting, nil)
	}
	for _, title := range []string{" 标题", strings.Repeat("字", 25), "a\u034f", "a\ufe0f", "a\u2029"} {
		add("setting title "+quote(title), "[]", base+"[[script.settings]]\nkey='k'\ntitle="+quote(title)+"\ntype='bool'\ndefault=true", nil)
	}
	add("ordered data", "[]", base+"data=['a.bin','b.bin']", map[string][]byte{"a.bin": []byte("synthetic-a"), "b.bin": []byte("synthetic-b")})
	add("data extension", "[]", base+"data=['a.txt']", map[string][]byte{"a.txt": []byte("synthetic")})
	add("data duplicate", "[]", base+"data=['a.bin','a.bin']", map[string][]byte{"a.bin": []byte("synthetic")})
	const script = `import ctypes,json,sys
lib=ctypes.CDLL(sys.argv[1])
lib.msime_client_plugins.argtypes=[ctypes.c_char_p,ctypes.c_size_t]
lib.msime_client_plugins.restype=ctypes.c_void_p
lib.msime_client_string_free.argtypes=[ctypes.c_void_p]
results=[]
for request in json.load(sys.stdin):
 data=json.dumps(request).encode()
 answer=lib.msime_client_plugins(data,len(data))
 if not answer: raise RuntimeError("native response missing")
 try: results.append(json.loads(ctypes.string_at(answer)))
 finally: lib.msime_client_string_free(answer)
print(json.dumps(results))
`
	input, _ := json.Marshal(requests)
	command := exec.CommandContext(context.Background(), "python3", "-c", script, library)
	command.Stdin = bytes.NewReader(input)
	output, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("Rust script oracle: %v %s", err, output)
	}
	var responses []map[string]any
	if err := json.Unmarshal(output, &responses); err != nil || len(responses) != len(cases) {
		t.Fatalf("invalid Rust response: %v", err)
	}
	accepted, boundary := 0, 0
	for i, tc := range cases {
		response := responses[i]
		if tc.err != nil {
			failure, ok := tc.err.(*Error)
			if !ok {
				t.Fatalf("unexpected Go boundary: %v", tc.err)
			}
			expected := map[string]any{"ok": false, "error": failure.Code, "detail": failure.Detail}
			if !reflect.DeepEqual(expected, response) {
				t.Errorf("%s\nGo:%#v\nRust:%#v", tc.name, expected, response)
			}
			continue
		}
		if response["ok"] != true {
			if response["error"] != "plugin_invalid" || !strings.HasPrefix(fmt.Sprint(response["detail"]), "main.wasm 不是有效的脚本模块：") {
				t.Errorf("Go missed manifest rule %s: %#v", tc.name, response)
			} else {
				boundary++
			}
			continue
		}
		tc.pack.Summary["content_hash"] = ScriptContentHash(tc.manifest, tc.module, tc.data)
		encoded, _ := json.Marshal(tc.pack.Summary)
		var actual any
		if err := json.Unmarshal(encoded, &actual); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(actual, response["value"]) {
			t.Errorf("%s summary\nGo:%#v\nRust:%#v", tc.name, actual, response["value"])
		}
		accepted++
	}
	t.Logf("%d 个脚本清单对照，%d 个完整摘要与哈希，%d 个模块边界", len(cases), accepted, boundary)
}
