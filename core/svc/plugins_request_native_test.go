//go:build bridge

package svc

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"reflect"
	"strings"
	"testing"

	"msime/core/wire"
)

func TestPluginsRequestMatchesRustHostAPI(t *testing.T) {
	const remove = `{"operation":"remove","kind":"script","id":"synthetic"}`
	frames := []func(string) string{
		func(state string) string { return fmt.Sprintf(`{"state_root":%q,"action":%s}`, state, remove) },
		func(state string) string { return fmt.Sprintf(`[%q,null,null,false,null,%s]`, state, remove) },
		func(string) string { return "" },
		func(string) string { return "broken" },
		func(string) string { return `{"action":` + remove + `}` },
		func(string) string { return `{"state_root":"relative","action":` + remove + `}` },
		func(string) string { return `{"state_root":null,"action":` + remove + `}` },
		func(string) string { return `{"state_root":4,"action":` + remove + `}` },
		func(state string) string { return fmt.Sprintf(`{"state_root":%q,"action":null}`, state) },
		func(state string) string { return fmt.Sprintf(`{"state_root":%q,"action":["remove"]}`, state) },
		func(state string) string {
			return fmt.Sprintf(`{"state_root":%q,"action":{"kind":"script","id":"synthetic"}}`, state)
		},
		func(state string) string { return fmt.Sprintf(`{"state_root":%q,"action":{"operation":null}}`, state) },
		func(state string) string {
			return fmt.Sprintf(`{"state_root":%q,"action":{"operation":"future"}}`, state)
		},
		func(state string) string {
			return fmt.Sprintf(`{"state_root":%q,"action":{"operation":"remove","operation":"remove","kind":"script","id":"synthetic"}}`, state)
		},
		func(state string) string {
			return fmt.Sprintf(`{"state_root":%q,"action":{"operation":"remove","kind":"script","id":"synthetic","id":"synthetic"}}`, state)
		},
		func(state string) string {
			return fmt.Sprintf(`{"state_root":%q,"state_root":%q,"action":%s}`, state, state, remove)
		},
		func(state string) string {
			return fmt.Sprintf(`{"state_root":%q,"extra":true,"action":%s}`, state, remove)
		},
		func(state string) string {
			return fmt.Sprintf(`{"state_root":%q,"script_page":null,"action":%s}`, state, remove)
		},
		func(state string) string {
			return fmt.Sprintf(`{"state_root":%q,"script_page":false,"sound_packs":null,"user_data":null,"action":%s}`, state, remove)
		},
		func(state string) string {
			return fmt.Sprintf(`{"state_root":%q,"plugin_packs":4,"action":%s}`, state, remove)
		},
		func(state string) string {
			return fmt.Sprintf(`{"state_root":%q,"user_data":"relative","action":%s}`, state, remove)
		},
		func(state string) string {
			return fmt.Sprintf(`{"state_root":%q,"padding":%q,"action":%s}`, state, strings.Repeat("x", pluginsRequestLimit), remove)
		},
	}
	type comparison struct {
		response any
		root     string
		state    removalState
	}
	var cases []comparison
	var native []string
	for i, frame := range frames {
		state, root := scriptRemovalFixture(t, "synthetic")
		rust := &pluginsRemoveRustRecorder{}
		core := wire.New(wire.Options{})
		pluginsRegister(core, &Deps{Rust: rust})
		raw, err := core.Call(context.Background(), "plugins", []byte(frame(state)))
		core.Close()
		var response any
		if err != nil || rust.called || json.Unmarshal(raw, &response) != nil {
			t.Fatalf("frame %d: %s err=%v native=%v", i, raw, err, rust.called)
		}
		nativeState, nativeRoot := scriptRemovalFixture(t, "synthetic")
		native = append(native, frame(nativeState))
		cases = append(cases, comparison{response: response, root: nativeRoot, state: removalSnapshot(root, "script", "synthetic")})
	}
	library := os.Getenv("MSIME_PLUGIN_RUST_LIBRARY")
	if library == "" {
		t.Fatal("MSIME_PLUGIN_RUST_LIBRARY must name the Rust Host API library")
	}
	const script = `import ctypes,json,sys
lib=ctypes.CDLL(sys.argv[1])
lib.msime_client_plugins.argtypes=[ctypes.c_char_p,ctypes.c_size_t]
lib.msime_client_plugins.restype=ctypes.c_void_p
lib.msime_client_string_free.argtypes=[ctypes.c_void_p]
results=[]
for raw in json.load(sys.stdin):
 data=raw.encode()
 answer=lib.msime_client_plugins(data,len(data))
 if not answer: raise RuntimeError("native response missing")
 try: results.append(json.loads(ctypes.string_at(answer)))
 finally: lib.msime_client_string_free(answer)
print(json.dumps(results))
`
	input, err := json.Marshal(native)
	if err != nil {
		t.Fatal(err)
	}
	command := exec.CommandContext(t.Context(), "python3", "-c", script, library)
	command.Stdin = bytes.NewReader(input)
	output, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("native request oracle: %v %s", err, output)
	}
	var expected []any
	if err := json.Unmarshal(output, &expected); err != nil || len(expected) != len(cases) {
		t.Fatalf("invalid response: %v", err)
	}
	for i, tc := range cases {
		if !reflect.DeepEqual(tc.response, expected[i]) {
			t.Errorf("frame %d\nGo: %#v\nRust: %#v", i, tc.response, expected[i])
		}
		if state := removalSnapshot(tc.root, "script", "synthetic"); !reflect.DeepEqual(tc.state, state) {
			t.Errorf("frame %d side effects differ", i)
		}
	}
	t.Logf("%d 个原始请求帧与 Rust 对照，保留重复字段原文", len(cases))
}
