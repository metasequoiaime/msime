//go:build bridge

package svc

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

	"msime/core/wire"
)

func TestCommandTableTemplatesMatchRustHostAPI(t *testing.T) {
	library := os.Getenv("MSIME_PLUGIN_RUST_LIBRARY")
	if library == "" {
		t.Fatal("MSIME_PLUGIN_RUST_LIBRARY must name the built Rust Host API library")
	}
	data, err := os.ReadFile(filepath.Join("..", "plugins", "testdata", "command-time-rust.json"))
	if err != nil {
		t.Fatal(err)
	}
	var formats []struct {
		Format string `json:"format"`
	}
	if err := json.Unmarshal(data, &formats); err != nil {
		t.Fatal(err)
	}
	templates := make([]string, 0, len(formats)+20)
	for _, format := range formats {
		templates = append(templates, "{date:"+format.Format+"}")
	}
	templates = append(templates, "{date} {time} {weekday}", "{date:} {time:}", "{{date}}", "text}", "{weekday:x}", "{date:%n%Q}", "line\nline", strings.Repeat("😀", 99)+"x", strings.Repeat("😀", 100), strings.Repeat("x", 175)+"{date:%c}", strings.Repeat("x", 176)+"{date:%c}", strings.Repeat("{date:%c}", 4)+"{date:"+strings.Repeat("%-m", 52)+"}")
	content := make([]string, 0, len(templates)+8)
	for _, template := range templates {
		quoted, err := json.Marshal(template)
		if err != nil {
			t.Fatal(err)
		}
		content = append(content, fmt.Sprintf("commands=[{trigger=\"date\",title=\"合成\",template=%s}]", quoted))
	}
	content = append(content,
		"commands=[]",
		"commands=1",
		"commands=[{trigger=\"a\",title=\"\",template=\"x\"},7]",
		"commands=[{trigger=\"A\",template=\"x\"}]",
		"commands=[{trigger=\"a\",title=\"合成\",template=\"x\"},{trigger=\"a\",title=\"合成\",template=\"y\"}]",
		"commands=[{trigger=\"a\",title=\"合成\",template=\"x\"},{trigger=\"a\",title=\"合成\",template=\"{date:%Q}\"}]",
	)
	for _, count := range []int{256, 257} {
		var rows strings.Builder
		for i := 0; i < count; i++ {
			fmt.Fprintf(&rows, "[[commands]]\ntrigger=\"cmd%c%c\"\ntitle=\"合成\"\ntemplate=\"x\"\n", 'a'+i/26, 'a'+i%26)
		}
		content = append(content, rows.String())
	}
	c := wire.New(wire.Options{})
	defer c.Close()
	pluginsRegister(c, &Deps{Rust: skinResourcesRustMustNotRun{}})
	goState, rustState, sourceRoot := t.TempDir(), t.TempDir(), t.TempDir()
	requests := make([]map[string]any, 0, len(content))
	goResults := make([]any, 0, len(content))
	for i, body := range content {
		source := filepath.Join(sourceRoot, fmt.Sprintf("source-%04d", i))
		if err := os.Mkdir(source, 0700); err != nil {
			t.Fatal(err)
		}
		manifest := "schema_version=1\nkind=\"command_table\"\nid=\"synthetic\"\nname=\"合成\"\nversion=\"1\"\nlicense=\"MIT\"\n" + body
		if err := os.WriteFile(filepath.Join(source, "plugin.toml"), []byte(manifest), 0600); err != nil {
			t.Fatal(err)
		}
		action := map[string]any{"operation": "import", "source": source}
		request, err := json.Marshal(map[string]any{"state_root": goState, "action": action})
		if err != nil {
			t.Fatal(err)
		}
		response, err := c.Call(context.Background(), "plugins", request)
		if err != nil {
			t.Fatal(err)
		}
		var value any
		if err := json.Unmarshal(response, &value); err != nil {
			t.Fatal(err)
		}
		goResults = append(goResults, value)
		requests = append(requests, map[string]any{"state_root": rustState, "action": action})
	}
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
	input, err := json.Marshal(requests)
	if err != nil {
		t.Fatal(err)
	}
	command := exec.CommandContext(t.Context(), "python3", "-c", script, library)
	command.Stdin = bytes.NewReader(input)
	output, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("native command oracle failed: %s (%v)", output, err)
	}
	var expected []any
	if err := json.Unmarshal(output, &expected); err != nil || len(expected) != len(goResults) {
		t.Fatalf("invalid native result: %v", err)
	}
	for i, actual := range goResults {
		if !reflect.DeepEqual(actual, expected[i]) {
			t.Errorf("case %d %s\nGo: %#v\nRust: %#v", i, content[i], actual, expected[i])
		}
	}
	if !t.Failed() {
		t.Logf("%d 个命令表的完整 JSON 应答与 Rust 相同", len(content))
	}
}
