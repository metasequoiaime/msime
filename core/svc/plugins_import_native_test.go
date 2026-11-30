//go:build bridge

package svc

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"msime/core/wire"
)

// 明确启用 bridge 时必须提供真实 Rust 库；通过现有 C ABI 对照完整应答。
func TestPluginsImportMatchesRustHostAPI(t *testing.T) {
	library := os.Getenv("MSIME_PLUGIN_RUST_LIBRARY")
	if library == "" {
		t.Fatal("MSIME_PLUGIN_RUST_LIBRARY must name the built Rust Host API library")
	}
	const native = `import ctypes,json,sys
lib=ctypes.CDLL(sys.argv[1])
lib.msime_client_plugins.argtypes=[ctypes.c_char_p,ctypes.c_size_t]
lib.msime_client_plugins.restype=ctypes.c_void_p
lib.msime_client_string_free.argtypes=[ctypes.c_void_p]
request=json.dumps({"state_root":sys.argv[2],"action":{"operation":"import","source":sys.argv[3]}}).encode()
answer=lib.msime_client_plugins(request,len(request))
try:
 print(ctypes.string_at(answer).decode())
finally:
 lib.msime_client_string_free(answer)
`
	sources := []string{}
	for _, kind := range []string{"phrase_table", "helpcode", "wordbook", "symbol_set"} {
		for _, validity := range []string{"valid", "invalid"} {
			paths, err := filepath.Glob(filepath.Join("..", "..", "crates", "client-services", "tests", "fixtures", "plugin-packs", validity, kind+"-*"))
			if err != nil || len(paths) == 0 {
				t.Fatalf("shared fixtures missing: %v", err)
			}
			sources = append(sources, paths...)
		}
	}
	for _, extra := range []string{"", "intensity=101", "colors=[]", "duration_ms=60\nparticles=64\ncolors=[\"#ffA010\"]", "particles=true", "unknown=0"} {
		sources = append(sources, pluginImportSource(t, extra))
	}
	manifest, err := os.ReadFile(filepath.Join(pluginImportSource(t, ""), "plugin.toml"))
	if err != nil {
		t.Fatal(err)
	}
	for _, names := range [][]string{{"wrapper/plugin.toml"}, {"../plugin.toml"}, {"/plugin.toml"}, {"plugin.toml", "other/NOTICE.md"}, {"wrapper/deep/"}, {"__MACOSX/ignored", "wrapper/plugin.toml"}} {
		var buffer bytes.Buffer
		writer := zip.NewWriter(&buffer)
		for _, name := range names {
			member, err := writer.Create(name)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.HasSuffix(name, "/") {
				if _, err := member.Write(manifest); err != nil {
					t.Fatal(err)
				}
			}
		}
		if err := writer.Close(); err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(t.TempDir(), "source.zip")
		if err := os.WriteFile(path, buffer.Bytes(), 0600); err != nil {
			t.Fatal(err)
		}
		sources = append(sources, path)
	}
	for _, tc := range []struct {
		kind, content string
		files         map[string][]byte
	}{
		{"sound", "[sounds]\ndefault=\"key.wav\"", map[string][]byte{"key.wav": []byte("RIFF0000WAVE")}},
		{"sound", "mode=\"sequence\"\n[sequence]\nsample=\"key.wav\"\nsemitones=[-24,0,24]", map[string][]byte{"key.wav": []byte("RIFF0000WAVE")}},
		{"music", "[music]\ntracks=[\"one.ogg\"]", map[string][]byte{"one.ogg": []byte("OggS00000000")}},
		{"sound", "[sounds]\ndefault=\"key.wav\"", map[string][]byte{"key.wav": []byte("invalid header")}},
	} {
		source := t.TempDir()
		manifest := "schema_version=1\nkind=\"" + tc.kind + "\"\nid=\"synthetic\"\nname=\"合成插件\"\nversion=\"1\"\nlicense=\"MIT\"\n" + tc.content
		if err := os.WriteFile(filepath.Join(source, "plugin.toml"), []byte(manifest), 0600); err != nil {
			t.Fatal(err)
		}
		for name, data := range tc.files {
			if err := os.WriteFile(filepath.Join(source, name), data, 0600); err != nil {
				t.Fatal(err)
			}
		}
		sources = append(sources, source)
	}
	for i, source := range sources {
		t.Run(filepath.Base(source), func(t *testing.T) {
			source, err := filepath.Abs(source)
			if err != nil {
				t.Fatal(err)
			}
			expected, err := exec.Command("python3", "-c", native, library, t.TempDir(), source).CombinedOutput()
			if err != nil {
				t.Fatalf("native call failed: %s (%v)", expected, err)
			}
			c := wire.New(wire.Options{})
			defer c.Close()
			pluginsRegister(c, &Deps{Rust: skinResourcesRustMustNotRun{}})
			request, err := json.Marshal(map[string]any{"state_root": t.TempDir(), "action": map[string]any{"operation": "import", "source": source}})
			if err != nil {
				t.Fatal(err)
			}
			actual, err := c.Call(context.Background(), "plugins", request)
			if err != nil {
				t.Fatal(err)
			}
			var a, b any
			if json.Unmarshal(actual, &a) != nil || json.Unmarshal(expected, &b) != nil || !reflect.DeepEqual(a, b) {
				t.Fatalf("case %d mismatch\nGo: %s\nRust: %s", i, actual, strings.TrimSpace(string(expected)))
			}
		})
	}
	if !t.Failed() {
		t.Logf("%d 个来源的完整 JSON 应答与 Rust 相同", len(sources))
	}
}
