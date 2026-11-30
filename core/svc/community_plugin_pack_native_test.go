//go:build bridge

package svc

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"testing"

	"msime/core/plugins"
)

func nativePluginRequest(t *testing.T, symbol string, request any) map[string]any {
	t.Helper()
	response := nativePluginResponse(t, symbol, request)
	if response["ok"] != true {
		t.Fatalf("Rust rejected request: %#v", response)
	}
	return response["value"].(map[string]any)
}

func nativePluginResponse(t *testing.T, symbol string, request any) map[string]any {
	t.Helper()
	library := os.Getenv("MSIME_PLUGIN_RUST_LIBRARY")
	if library == "" {
		t.Fatal("MSIME_PLUGIN_RUST_LIBRARY must name the built Rust Host API library")
	}
	const script = `import ctypes,json,sys
lib=ctypes.CDLL(sys.argv[1])
call=getattr(lib,sys.argv[2])
call.argtypes=[ctypes.c_char_p,ctypes.c_size_t]
call.restype=ctypes.c_void_p
lib.msime_client_string_free.argtypes=[ctypes.c_void_p]
request=sys.stdin.buffer.read()
answer=call(request,len(request))
try:
 print(ctypes.string_at(answer).decode())
finally:
 lib.msime_client_string_free(answer)
`
	data, err := json.Marshal(request)
	if err != nil {
		t.Fatal(err)
	}
	command := exec.Command("python3", "-c", script, library, symbol)
	command.Stdin = bytes.NewReader(data)
	result, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("Rust call failed: %s (%v)", result, err)
	}
	var response map[string]any
	if json.Unmarshal(result, &response) != nil {
		t.Fatalf("invalid Rust response: %s", result)
	}
	return response
}

func TestCommunityPluginGoArchivesInstallThroughRust(t *testing.T) {
	for _, kind := range []plugins.Kind{plugins.Effect, plugins.Sound, plugins.Music, plugins.PhraseTable, plugins.Helpcode, plugins.Wordbook, plugins.SymbolSet, plugins.CommandTable} {
		t.Run(string(kind), func(t *testing.T) {
			state := communityPluginFixture(t, kind)
			packed, err := plugins.PackCommunity(filepath.Join(state, "plugins"), kind, "synthetic")
			if err != nil {
				t.Fatal(err)
			}
			preview := nativePluginRequest(t, "msime_client_community", map[string]any{"directory": t.TempDir(), "state_root": state, "action": map[string]any{"operation": "plugin_pack_preview", "kind": kind, "plugin_id": "synthetic"}})
			goJSON, err := json.Marshal(packed.Preview)
			if err != nil {
				t.Fatal(err)
			}
			var goPreview map[string]any
			if err := json.Unmarshal(goJSON, &goPreview); err != nil {
				t.Fatal(err)
			}
			// 压缩编码可以不同，元数据与解压后的包必须相同。
			t.Logf("归档大小 Go=%v Rust=%v", goPreview["size"], preview["size"])
			delete(goPreview, "size")
			delete(preview, "size")
			if !reflect.DeepEqual(goPreview, preview) {
				t.Fatalf("pack metadata mismatch: Go=%#v Rust=%#v", goPreview, preview)
			}
			archive := filepath.Join(t.TempDir(), "pack.zip")
			if err := os.WriteFile(archive, packed.Archive, 0600); err != nil {
				t.Fatal(err)
			}
			installed := nativePluginRequest(t, "msime_client_plugins", map[string]any{"state_root": t.TempDir(), "action": map[string]any{"operation": "import", "source": archive}})
			checked, err := plugins.ReadArchiveBytes(packed.Archive)
			if err != nil {
				t.Fatal(err)
			}
			data, err := json.Marshal(checked.Summary)
			if err != nil {
				t.Fatal(err)
			}
			var expected map[string]any
			if err := json.Unmarshal(data, &expected); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(expected, installed) {
				t.Fatalf("archive content mismatch: Go=%#v Rust=%#v", expected, installed)
			}
		})
	}
}
