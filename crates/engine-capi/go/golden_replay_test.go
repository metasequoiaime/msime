// SPDX-License-Identifier: MPL-2.0

//go:build msime_engine_lib

package msimeengine

import (
	"bytes"
	"encoding/json"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func goldenDecode(t *testing.T, data []byte) any {
	t.Helper()
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	var value any
	if err := decoder.Decode(&value); err != nil {
		t.Fatal(err)
	}
	var trailing any
	if err := decoder.Decode(&trailing); err != io.EOF {
		t.Fatalf("trailing JSON data: %v", err)
	}
	return value
}

func goldenRead(t *testing.T, path string) any {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return goldenDecode(t, data)
}

func goldenJSON(t *testing.T, value any) []byte {
	t.Helper()
	data, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func goldenExpand(value any, root string) any {
	switch value := value.(type) {
	case string:
		return strings.ReplaceAll(value, "$ROOT", root)
	case []any:
		for index := range value {
			value[index] = goldenExpand(value[index], root)
		}
	case map[string]any:
		for key := range value {
			value[key] = goldenExpand(value[key], root)
		}
	}
	return value
}

func goldenNormalize(value any, root string) any {
	switch value := value.(type) {
	case string:
		return strings.ReplaceAll(value, root, "$ROOT")
	case []any:
		for index := range value {
			value[index] = goldenNormalize(value[index], root)
		}
	case map[string]any:
		for key, field := range value {
			if _, numeric := field.(json.Number); numeric && (key == "session" || key == "session_id") {
				value[key] = json.Number("0")
			} else {
				value[key] = goldenNormalize(field, root)
			}
		}
	}
	return value
}

func goldenClone(t *testing.T, source, destination string) {
	t.Helper()
	err := filepath.WalkDir(source, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		relative, err := filepath.Rel(source, path)
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return os.MkdirAll(filepath.Join(destination, relative), 0700)
		}
		if entry.Type()&os.ModeSymlink != 0 {
			t.Fatalf("fixture contains a symlink: %s", relative)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(destination, relative), data, 0600)
	})
	if err != nil {
		t.Fatal(err)
	}
}

func goldenDeferred(steps []any) string {
	for _, step := range steps {
		op := step.(map[string]any)["op"].(string)
		switch op {
		case "glide", "smart_punctuation", "set_display_page", "english_completions", "set_nine_key_filter":
			return op
		}
	}
	return ""
}

func goldenRun(t *testing.T, library *Library, source string) []any {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	goldenClone(t, source, root)
	metadata := goldenRead(t, filepath.Join(root, "replay.json")).(map[string]any)
	scenario := metadata["scenario"].(map[string]any)
	// 只展开夹具明确声明的文本文件；SQLite 文件只按字节复制，由 Rust 负责生成与读取。
	if files, ok := scenario["fixture"].(map[string]any)["files"].(map[string]any); ok {
		for relative, text := range files {
			if !filepath.IsLocal(relative) {
				t.Fatalf("fixture path is not local: %s", relative)
			}
			if err := os.WriteFile(filepath.Join(root, relative), []byte(strings.ReplaceAll(text.(string), "$ROOT", root)), 0600); err != nil {
				t.Fatal(err)
			}
		}
	}
	metadata = goldenExpand(metadata, root).(map[string]any)
	input := goldenJSON(t, metadata["input"])
	var session *InputSession
	if metadata["tables"] == nil {
		session, err = library.NewInputSession(input)
	} else {
		session, err = library.NewInputSessionWithTables(input, goldenJSON(t, metadata["tables"]))
	}
	if err != nil {
		t.Fatal(err)
	}
	closed := false
	defer func() {
		if !closed {
			if err := session.Close(); err != nil {
				t.Error(err)
			}
		}
		if err := library.FlushAll(); err != nil {
			t.Error(err)
		}
		if err := library.CloseDatabases(); err != nil {
			t.Error(err)
		}
	}()
	driver := goldenDriver{t: t, session: session, preferences: metadata["input"].(map[string]any)["preferences"].(map[string]any)["doc"].(map[string]any)["preferences"].(map[string]any), queries: make(map[string]goldenQuery)}
	expected := goldenRead(t, filepath.Join(source, "expected.json")).(map[string]any)["steps"].([]any)
	steps := scenario["steps"].([]any)
	if len(expected) != len(steps)+2 {
		t.Fatalf("expected %d recorded steps, got %d", len(steps)+2, len(expected))
	}
	views := make([]any, 0, len(expected))
	for index, recorded := range expected {
		want := recorded.(map[string]any)
		if index == len(expected)-1 {
			// recorder 的 destroy 记录没有视图；先实际释放句柄，再检查空记录，不读取已释放会话。
			if want["op"] != "destroy" || want["view"] != nil || goldenFields(want["response"])["ok"] != true {
				t.Fatal("invalid recorded destroy step")
			}
			if err := session.Close(); err != nil {
				t.Fatal(err)
			}
			closed = true
			views = append(views, nil)
			continue
		}
		if index > 0 {
			step := steps[index-1].(map[string]any)
			if step["op"] != want["op"] {
				t.Fatalf("step %d op differs: %v / %v", index, step["op"], want["op"])
			}
			got := driver.step(step["op"].(string), step["arg"])
			responses, multiple := want["response"].([]any)
			if !multiple {
				responses = []any{want["response"]}
			}
			if len(got) != len(responses) {
				t.Fatalf("step %d %s: %d calls, expected %d", index, step["op"], len(got), len(responses))
			}
			for call, response := range responses {
				fields := response.(map[string]any)
				if ok, envelope := fields["ok"].(bool); envelope {
					if ok != (got[call] == nil) {
						t.Fatalf("step %d %s call %d: error %v, expected ok=%v", index, step["op"], call, got[call], ok)
					}
				} else if returned, scalar := fields["return"]; scalar {
					if got[call] != nil || !reflect.DeepEqual(driver.returned, returned) {
						t.Fatalf("step %d %s: return=%v error=%v, expected return=%v", index, step["op"], driver.returned, got[call], returned)
					}
				} else {
					t.Fatalf("step %d %s has no recorded response contract", index, step["op"])
				}
			}
		}
		raw, err := session.ViewJSON()
		if err != nil {
			t.Fatal(err)
		}
		view := goldenNormalize(goldenDecode(t, raw), root)
		if !reflect.DeepEqual(view, want["view"]) {
			t.Fatalf("step %d %s view differs\nexpected=%s\nactual=%s", index, want["op"], goldenJSON(t, want["view"]), goldenJSON(t, view))
		}
		views = append(views, view)
	}
	return views
}

func TestGoldenReplay(t *testing.T) {
	staged := os.Getenv("MSIME_GOLDEN_STAGED")
	if staged == "" {
		t.Fatal("MSIME_GOLDEN_STAGED is required; run the Rust stage_golden example first")
	}
	library := testLibrary(t)
	manifest := goldenRead(t, filepath.Join(staged, "manifest.json")).(map[string]any)
	if manifest["format_version"] != json.Number("1") {
		t.Fatal("unknown staged golden format")
	}
	if !reflect.DeepEqual(manifest["recording"], map[string]any{"platform": "macos", "edition": "full"}) {
		t.Fatal("staged preferences do not identify the recorded macOS full context")
	}
	entries := manifest["scenarios"].([]any)
	if len(entries) != 233 {
		t.Fatalf("host golden count changed: %d", len(entries))
	}
	deferred := map[string]string{}
	seen := map[string]bool{}
	compared := 0
	for _, entry := range entries {
		item := entry.(map[string]any)
		name := item["name"].(string)
		if !filepath.IsLocal(name) || filepath.Base(name) != name || seen[name] {
			t.Fatalf("invalid or duplicate scenario name: %s", name)
		}
		seen[name] = true
		source := filepath.Join(staged, name)
		metadata := goldenRead(t, filepath.Join(source, "replay.json")).(map[string]any)
		op := goldenDeferred(metadata["scenario"].(map[string]any)["steps"].([]any))
		if op != "" {
			if item["deferred"] != op {
				t.Fatalf("stager eligibility differs for %s", name)
			}
			deferred[name] = op
			continue
		}
		if item["deferred"] != nil {
			t.Fatalf("stager excluded a reachable scenario: %s", name)
		}
		t.Run(name, func(t *testing.T) {
			first := goldenRun(t, library, source)
			second := goldenRun(t, library, source)
			if !reflect.DeepEqual(first, second) {
				t.Fatal("two fresh fixture runs differ")
			}
			compared++
		})
	}
	wantDeferred := map[string]string{
		"english_completions_read_only": "english_completions", "glide_bilingual": "glide", "glide_malformed_requests": "glide", "glide_nihao": "glide", "glide_refused_during_nine_key": "glide", "glide_refused_in_english_mode": "glide", "glide_refused_in_wubi": "glide", "glide_requires_selection": "glide", "glide_then_letters": "glide", "glide_unknown_stroke": "glide", "nk_filters": "set_nine_key_filter", "nk_stroke_filter": "set_nine_key_filter", "qp_display_page": "set_display_page",
	}
	if !reflect.DeepEqual(deferred, wantDeferred) || compared != 220 {
		t.Fatalf("coverage differs from P38: compared=%d deferred=%v", compared, deferred)
	}
	t.Logf("%d host scenarios replayed twice, %d explicitly deferred G2 scenarios", compared, len(deferred))
}

func TestGoldenReplayNormalizationKeepsNonSessionNumbers(t *testing.T) {
	value := goldenDecode(t, []byte(`{"session":18446744073709551615,"generation":9007199254740993,"path":"/synthetic/root/resources","nested":{"session_id":7,"index":9007199254740995},"text":"session"}`))
	actual := goldenNormalize(value, "/synthetic/root")
	if generation, ok := actual.(map[string]any)["generation"].(json.Number); !ok || generation != "9007199254740993" {
		t.Fatalf("generation lost integer precision: %v", actual)
	}
	expected := goldenDecode(t, []byte(`{"session":0,"generation":9007199254740993,"path":"$ROOT/resources","nested":{"session_id":0,"index":9007199254740995},"text":"session"}`))
	if !reflect.DeepEqual(actual, expected) {
		t.Fatalf("normalization changed a non-session field: %s", goldenJSON(t, actual))
	}
}
