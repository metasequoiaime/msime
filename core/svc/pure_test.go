package svc

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"msime/core/wire"
)

// pureTestCore is a Go core with only the pure area registered.
func pureTestCore() *wire.Core {
	c := wire.New(wire.Options{})
	pureRegister(c, &Deps{})
	return c
}

// pureTestCall calls method on c with params rewritten as serde_json writes them, as cmd/msime-core-bridge rewrites the params of a call that reaches a Go method and crates/host-bridge rewrites every call's.
func pureTestCall(t *testing.T, c *wire.Core, method string, params []byte) []byte {
	t.Helper()
	canonical, err := CanonicalJSON(params)
	if err != nil {
		t.Fatalf("%s %s: %v", method, params, err)
	}
	env, err := c.Call(context.Background(), method, canonical)
	if err != nil {
		t.Fatalf("%s %s: %v", method, params, err)
	}
	return env
}

// pureTestMethods are the area's method names.
func pureTestMethods() map[string]bool {
	out := map[string]bool{}
	for _, row := range pureRows {
		out[row.spec.Name] = true
	}
	return out
}

// 这一组行必须与录制的 Rust dispatch.describe 结果一致（table.rs:155、190、199、245、258、259、260、267、273）。
func TestPureRowsDescribeAsTheRecordedRustDescribe(t *testing.T) {
	recorded := svcTestRecordedMethods(t)
	if len(pureRows) != 9 {
		t.Fatalf("%d rows, the batch has 9", len(pureRows))
	}
	for _, row := range pureRows {
		want, ok := recorded[row.spec.Name]
		if !ok {
			t.Errorf("%s: not in the recorded describe", row.spec.Name)
			continue
		}
		got, err := json.Marshal(row.spec.Describe())
		if err != nil {
			t.Fatal(err)
		}
		if !svcTestSameJSON(t, got, want) {
			t.Errorf("%s: %s, recorded %s", row.spec.Name, got, want)
		}
	}
}

// pureTestStep is one recorded call of a session file.
type pureTestStep struct {
	Method   string          `json:"method"`
	Params   json.RawMessage `json:"params"`
	Envelope json.RawMessage `json:"envelope"`
}

// Every recorded call of the area's methods, on every platform the corpus was recorded on, answers what the Rust export answered: the same envelope, written with its keys sorted at every level as serde_json writes a Value. Steps whose params hold a placeholder of the recorder ({{home}} and the like) are left to the bridge replay.
func TestPureAnswersEveryRecordedCallAsRust(t *testing.T) {
	repo := svcTestRepoRoot(t)
	var files []string
	for _, pattern := range []string{"testdata/difftest/recorded/*.jsonl", "testdata/difftest/p2/*/*.jsonl"} {
		matches, err := filepath.Glob(filepath.Join(repo, pattern))
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, matches...)
	}
	methods := pureTestMethods()
	c := pureTestCore()
	seen := map[string]int{}
	for _, file := range files {
		f, err := os.Open(file)
		if err != nil {
			t.Fatal(err)
		}
		sc := bufio.NewScanner(f)
		sc.Buffer(make([]byte, 1<<20), 64<<20)
		for sc.Scan() {
			line := sc.Bytes()
			if !bytes.Contains(line, []byte(`"step"`)) {
				continue
			}
			var step pureTestStep
			if err := json.Unmarshal(line, &step); err != nil || !methods[step.Method] || len(step.Envelope) == 0 || bytes.Contains(step.Params, []byte("{{")) {
				continue
			}
			params := []byte(step.Params)
			if len(params) == 0 {
				params = []byte("null")
			}
			got := pureTestCall(t, c, step.Method, params)
			canonical, err := CanonicalJSON(got)
			if err != nil {
				t.Fatalf("%s: %s is not JSON", step.Method, got)
			}
			if !bytes.Equal(got, canonical) {
				t.Errorf("%s %s: %s is not written as serde_json writes it (%s)", step.Method, params, got, canonical)
			}
			want, err := CanonicalJSON(step.Envelope)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(got, want) {
				t.Errorf("%s: %s %s: got %s, recorded %s", filepath.Base(file), step.Method, clipPureTest(params), clipPureTest(got), clipPureTest(want))
			}
			seen[step.Method]++
		}
		if err := sc.Err(); err != nil {
			t.Fatal(err)
		}
		f.Close()
	}
	for m := range methods {
		if seen[m] == 0 {
			t.Errorf("no recorded call of %s", m)
		}
	}
	t.Logf("recorded calls compared: %v", seen)
}

func clipPureTest(b []byte) string {
	if len(b) > 300 {
		return string(b[:300]) + "..."
	}
	return string(b)
}

// The bounds and the error texts of the exports at their edges, which the recorded corpus reaches only in part.
func TestPureBoundsAndErrorsAreTheExports(t *testing.T) {
	c := pureTestCore()
	quote := func(s string) []byte {
		b, err := json.Marshal(s)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	object := func(v any) []byte {
		b, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	for _, tc := range []struct {
		method string
		params []byte
		want   string
	}{
		{"host_capabilities", quote(strings.Repeat("a", 64)), `{"error":"route is not a known surface","ok":false}`},
		{"host_capabilities", quote(strings.Repeat("a", 65)), `{"error":"invalid host platform buffer","ok":false}`},
		{"host_capabilities", quote(""), `{"error":"route is empty","ok":false}`},
		{"host_capabilities", []byte(`7`), `{"detail":"platform must be a string","error":"dispatch_invalid_params","method":"host_capabilities","ok":false}`},
		{"parse_surface_route", quote(strings.Repeat("a", 1024)), `{"error":"route is too long","ok":false}`},
		{"parse_surface_route", quote(strings.Repeat("a", 1025)), `{"error":"invalid surface route buffer","ok":false}`},
		{"parse_surface_route", quote("settings"), `{"ok":true,"value":{"route":"settings","surface":{"category":null,"surface":"settings"}}}`},
		{"parse_surface_route", quote("settings:voice"), `{"ok":true,"value":{"route":"settings:voice","surface":{"category":"voice","surface":"settings"}}}`},
		{"parse_surface_route", quote("emoji"), `{"ok":true,"value":{"panel":{"height":720,"label":"emoji-panel","query":"emoji","title":"Emoji and more","width":720},"route":"emoji","surface":{"surface":"emoji"}}}`},
		{"read_aloud_text", object(map[string]string{"candidate": "apple"}), `{"ok":true,"value":"apple"}`},
		{"read_aloud_text", object(map[string]string{"candidate": "苹果"}), `{"ok":true,"value":null}`},
		{"read_aloud_text", []byte(`["apple"]`), `{"ok":true,"value":"apple"}`},
		{"read_aloud_text", object(map[string]string{"gloss": "x"}), `{"error":"invalid read aloud request","ok":false}`},
		{"read_aloud_text", object(map[string]string{"candidate": strings.Repeat("a", 64*1024-16)}), `{"ok":true,"value":null}`},
		{"read_aloud_text", object(map[string]string{"candidate": strings.Repeat("a", 64*1024-15)}), `{"error":"invalid read aloud buffer","ok":false}`},
		{"translation_endpoint_issue", quote(strings.Repeat("a", 64*1024+1)), `{"error":"invalid endpoint","ok":false}`},
		{"voice_endpoint_issue", object(map[string]any{"endpoint": strings.Repeat("a", 65_537), "websocket": false}), `{"error":"invalid voice endpoint","ok":false}`},
		{"voice_endpoint_issue", object(map[string]any{"endpoint": "", "websocket": true}), `{"ok":true,"value":{"accepted":true,"issue":null}}`},
		{"voice_endpoint_issue", object(map[string]any{"endpoint": "x"}), `{"detail":"missing key websocket","error":"dispatch_invalid_params","method":"voice_endpoint_issue","ok":false}`},
		{"voice_credential_issue", object(map[string]any{"provider": strings.Repeat("p", 257), "value": ""}), `{"error":"invalid voice credential","ok":false}`},
		{"voice_credential_issue", object(map[string]any{"provider": "doubao", "value": strings.Repeat("k", 16*1024+1)}), `{"error":"invalid voice credential","ok":false}`},
		{"voice_credential_issue", object(map[string]any{"provider": "doubao", "value": "密钥"}), `{"ok":true,"value":{"accepted":false}}`},
		{"voice_punctuation", object(map[string]any{"text": "x"}), `{"error":"invalid voice request","ok":false}`},
		{"voice_punctuation", object(map[string]any{"text": "好。", "mode": "omit_all", "extra": 1}), `{"ok":true,"value":{"text":"好"}}`},
		{"voice_punctuation", object(map[string]any{"text": strings.Repeat("好", 10_001), "mode": "auto"}), `{"error":"invalid voice punctuation request","ok":false}`},
		{"voice_punctuation", object(map[string]any{"text": "a", "mode": strings.Repeat("m", 65)}), `{"error":"invalid voice punctuation request","ok":false}`},
		{"voice_punctuation", object(map[string]any{"text": strings.Repeat("a", 1<<20), "mode": "auto"}), `{"error":"invalid voice request buffer","ok":false}`},
		{"voice_normalize_numbers", object(map[string]any{"text": "一百二十三", "kind": "offline_transducer"}), ``},
		{"voice_normalize_numbers", object(map[string]any{"text": "x\u0000", "kind": "offline_transducer"}), `{"error":"invalid voice number normalization request","ok":false}`},
		{"voice_normalize_numbers", []byte(`"text"`), `{"error":"invalid voice request","ok":false}`},
	} {
		got := string(pureTestCall(t, c, tc.method, tc.params))
		if tc.want == "" {
			if !strings.HasPrefix(got, `{"ok":true,"value":{"text":`) {
				t.Errorf("%s %s: %s", tc.method, clipPureTest(tc.params), got)
			}
			continue
		}
		if got != tc.want {
			t.Errorf("%s %s: got %s, want %s", tc.method, clipPureTest(tc.params), clipPureTest([]byte(got)), tc.want)
		}
	}
}
