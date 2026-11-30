package difftest

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestRootsAreReplacedOnlyWhereANameEnds(t *testing.T) {
	pairs := pathPairs(map[string]string{"/r/T/Test1": "{{tmp:0}}", "/r/T/Test12": "{{tmp:1}}"})
	for in, want := range map[string]string{
		"/r/T/Test1":              "{{tmp:0}}",
		"/r/T/Test1/001/x":        "{{tmp:0}}/001/x",
		"/r/T/Test12/001":         "{{tmp:1}}/001",
		"/r/T/Test123/001":        "/r/T/Test123/001",
		"open /r/T/Test1: denied": "open {{tmp:0}}: denied",
		"/r/T/Test1.bak":          "/r/T/Test1.bak",
	} {
		if got := substitutePaths(in, pairs); got != want {
			t.Errorf("%q -> %q, want %q", in, got, want)
		}
	}
}

func TestTheNormalizerNumbersWhatDiffersBetweenRuns(t *testing.T) {
	n := NewNormalizer(map[string]string{"/side/a/t0": "{{tmp:0}}"})
	v, err := n.JSON([]byte(`{
		"job": 41, "other_job": {"job": 7}, "request_id": "job-41",
		"revision": 1794756630, "expected_revision": 3,
		"id": "user-0c16cd581903431896991c23a8dedade", "uuid": "0C16CD58-1903-4318-9699-1C23A8DEDADE",
		"plugin": "my-abc2a771", "name": "my-signatures",
		"modified_at": 17, "lastWrittenMs": 1794756630123, "size": 4096,
		"when": "2026-11-16T00:19:44Z", "backup": "preferences.json.corrupt-20261116-001944",
		"path": "/side/a/t0/002/preferences.json", "generation": 3200600603718909078,
		"hash": "9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08"
	}`))
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]any{
		"job": "{{job:1}}", "other_job": map[string]any{"job": "{{job:2}}"}, "request_id": "job-{{job:1}}",
		"revision": "{{revision:2}}", "expected_revision": "{{revision:1}}",
		"id": "user-{{uuid:1}}", "uuid": "{{uuid:2}}",
		"plugin": "my-{{plugin:1}}", "name": "my-signatures",
		"modified_at": "{{ts}}", "lastWrittenMs": "{{epoch}}", "size": json.Number("4096"),
		"when": "{{time}}", "backup": "preferences.json.corrupt-{{stamp}}",
		"path": "{{tmp:0}}/002/preferences.json", "generation": "{{generation:1}}",
		"hash": "9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08",
	}
	if !reflect.DeepEqual(v, want) {
		t.Errorf("normalised\n%s\nwant\n%s", Encode(v), Encode(want))
	}
	// Ordinals follow key order: the job under "job" is first, other_job's second, and request_id's job-41 reuses the first.
	if raw, ok := n.Raw("plugin", 1); !ok || raw != "abc2a771" {
		t.Errorf("plugin 1 = %q %v", raw, ok)
	}
	if raw, ok := n.Raw("uuid", 2); !ok || raw != "0C16CD58-1903-4318-9699-1C23A8DEDADE" {
		t.Errorf("uuid 2 = %q %v", raw, ok)
	}
	if got := n.KnownIDs("my-abc2a771 my-00000000 user-0c16cd581903431896991c23a8dedade"); got != "my-{{plugin:1}} my-00000000 user-{{uuid:1}}" {
		t.Errorf("KnownIDs = %q", got)
	}
}

// rawFile builds a raw session file as cmd/msime-core-bridge writes one.
func rawFile(t *testing.T, lines ...map[string]any) []byte {
	t.Helper()
	var b bytes.Buffer
	for _, l := range lines {
		j, err := json.Marshal(l)
		if err != nil {
			t.Fatal(err)
		}
		b.Write(j)
		b.WriteByte('\n')
	}
	return b.Bytes()
}

func call(seq int, method, params, envelope string) map[string]any {
	return map[string]any{"kind": "call", "seq": seq, "method": method, "params": json.RawMessage(params), "envelope": json.RawMessage(envelope), "start": seq, "end": seq}
}

func TestConvertMakesAReplayableFixture(t *testing.T) {
	const tmp, priv, home = "/var/T", "/private/var/T", "/work/run/home"
	data := rawFile(t,
		map[string]any{"kind": "header", "start": 1, "tmpdir": []string{tmp, priv}, "home": home, "env": map[string]string{"HOME": home, "MSIME_CLIENT_HOST_OPTIONS": tmp + "/TestA9/001/options.json"}},
		map[string]any{"kind": "seed", "root": home, "files": []map[string]any{{"path": ".", "mode": 0o700, "dir": true}}},
		map[string]any{"kind": "seed", "root": tmp + "/TestA9", "files": []map[string]any{
			{"path": ".", "mode": 0o700, "dir": true},
			{"path": "001/options.json", "mode": 0o600, "data": base64.StdEncoding.EncodeToString([]byte(`{"preferences_directory":"` + tmp + `/TestA9/001/state"}`))},
			{"path": "001/blob", "mode": 0o600, "data": base64.StdEncoding.EncodeToString([]byte{0xff, 0xfe})},
		}},
		call(1, "job.start", `{"method":"debug.progress","params":{"steps":2}}`, `{"ok":true,"value":{"job":5,"cancellable":true}}`),
		call(2, "events.poll", `{"after":0}`, `{"ok":true,"value":{"events":[{"seq":3,"type":"host.call","data":{"call":11,"op":"open_url"}},{"seq":2,"type":"host.call","data":{"call":10,"op":"open_url"}}],"next":3,"dropped":false}}`),
		// What the test changed before the pending job.result (a call the fixture drops) and again before the next one lands before the step that follows, as its net effect.
		map[string]any{"kind": "delta", "seq": 3, "root": tmp + "/TestA9", "removed": []string{"001/blob"}, "files": []map[string]any{
			{"path": "001/skins", "mode": 0o700, "dir": true},
			{"path": "001/skins/a.toml", "mode": 0o600, "data": base64.StdEncoding.EncodeToString([]byte("v1"))},
		}},
		call(3, "job.result", `{"job":5}`, `{"ok":false,"error":"dispatch_job_pending","job":5}`),
		map[string]any{"kind": "delta", "seq": 4, "root": tmp + "/TestA9", "files": []map[string]any{
			{"path": "001/skins/a.toml", "mode": 0o600, "data": base64.StdEncoding.EncodeToString([]byte("v2 at " + tmp + "/TestA9/001"))},
		}},
		call(4, "job.result", `{"job":5}`, `{"ok":true,"value":{"steps":2}}`),
		call(5, "host.reply", `{"call":11,"result":{}}`, `{"ok":true,"value":null}`),
		call(6, "events.watch", `{"preferences_directory":"`+priv+`/TestA9/001/state"}`, `{"ok":true,"value":{"watch":2}}`),
		call(7, "events.unwatch", `{"watch":2}`, `{"ok":true,"value":null}`),
		call(8, "plugins", `{"state_root":"`+tmp+`/TestB4"}`, `{"ok":true,"value":{"id":"my-0123abcd","root":"`+priv+`/TestB4"}}`),
		call(9, "plugins", `{"id":"my-0123abcd","repo":"/repo/resources"}`, `{"ok":true,"value":null}`),
		// After the last call nothing reads it.
		map[string]any{"kind": "delta", "seq": 10, "root": tmp + "/TestA9", "removed": []string{"001/options.json"}, "files": []map[string]any{}},
	)
	r, err := ReadRaw(data)
	if err != nil {
		t.Fatal(err)
	}
	s, err := Convert("pkg.TestA.1", r, ConvertOptions{Repo: "/repo", Forbidden: []string{"/home/someone"}, Platform: "darwin"})
	if err != nil {
		t.Fatal(err)
	}
	got, err := s.Marshal()
	if err != nil {
		t.Fatal(err)
	}
	want := `{"session":"pkg.TestA.1","platform":"darwin","env":{"HOME":"{{home}}","MSIME_CLIENT_HOST_OPTIONS":"{{tmp:0}}/001/options.json"}}
{"seed":"{{home}}","mode":"0700","dir":true}
{"seed":"{{tmp:0}}","mode":"0700","dir":true}
{"seed":"{{tmp:0}}/001/blob","mode":"0600","b64":"//4="}
{"seed":"{{tmp:0}}/001/options.json","mode":"0600","text":"{\"preferences_directory\":\"{{tmp:0}}/001/state\"}"}
{"step":1,"method":"job.start","params":{"method":"debug.progress","params":{"steps":2}},"envelope":{"ok":true,"value":{"cancellable":true,"job":"{{job:1}}"}}}
{"before":2,"delta":"{{tmp:0}}/001/blob","removed":true}
{"before":2,"delta":"{{tmp:0}}/001/skins","mode":"0700","dir":true}
{"before":2,"delta":"{{tmp:0}}/001/skins/a.toml","mode":"0600","text":"v2 at {{tmp:0}}/001"}
{"step":2,"method":"job.result","params":{"job":"{{job@1}}"},"envelope":{"ok":true,"value":{"steps":2}}}
{"step":3,"method":"host.reply","params":{"call":"{{call#2}}","result":{}},"envelope":{"ok":true,"value":null}}
{"step":4,"method":"events.watch","params":{"preferences_directory":"{{tmp:0}}/001/state"},"envelope":{"ok":true,"value":{"watch":"{{watch:1}}"}}}
{"step":5,"method":"events.unwatch","params":{"watch":"{{watch@4}}"},"envelope":{"ok":true,"value":null}}
{"step":6,"method":"plugins","params":{"state_root":"{{tmp:1}}"},"envelope":{"ok":true,"value":{"id":"my-{{plugin:1}}","root":"{{tmp:1}}"}}}
{"step":7,"method":"plugins","params":{"id":"my-{{plugin:1}}","repo":"{{repo}}/resources"},"envelope":{"ok":true,"value":null}}
`
	if string(got) != want {
		t.Errorf("fixture\n%s\nwant\n%s", got, want)
	}
	back, err := Unmarshal(got)
	if err != nil {
		t.Fatal(err)
	}
	again, _ := back.Marshal()
	if !bytes.Equal(again, got) {
		t.Errorf("a fixture read back writes\n%s", again)
	}

	if _, err := Convert("pkg.TestA.1", r, ConvertOptions{Forbidden: []string{"/repo"}, Platform: "darwin"}); err == nil || !strings.Contains(err.Error(), "/repo") {
		t.Errorf("a session naming a forbidden path converted: %v", err)
	}
}

func TestTreesCompareBytesWhereTheyMustAndValuesElsewhere(t *testing.T) {
	write := func(root, rel, content string) {
		t.Helper()
		p := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	setup := func() (string, string, *Normalizer, *Normalizer) {
		dir := t.TempDir()
		a, b := filepath.Join(dir, "a", "t0"), filepath.Join(dir, "b", "t0")
		for _, r := range []string{a, b} {
			write(r, "preferences.json", "{\n  \"revision\": 2\n}")
			write(r, "state/other.json", `{"root":"`+r+`/x","at":12}`)
			write(r, "log.jsonl", "{\"a\":1}\n{\"b\":\""+r+"\"}\n")
			write(r, "plugin.toml", "id = \"my-0123abcd\"\n")
		}
		write(b, "plugin.toml", "id = \"my-89abcdef\"\n")
		return a, b, NewNormalizer(map[string]string{a: "{{tmp:0}}"}), NewNormalizer(map[string]string{b: "{{tmp:0}}"})
	}
	compare := func(a, b string, nA, nB *Normalizer) []Diff {
		_, d := compareTrees(map[string]string{"{{tmp:0}}": a}, map[string]string{"{{tmp:0}}": b}, nA, nB)
		return d
	}

	a, b, nA, nB := setup()
	if d := compare(a, b, nA, nB); len(d) != 0 {
		t.Fatalf("equal trees differ: %v", d)
	}
	for name, change := range map[string]func(b string){
		"a byte of preferences.json":               func(b string) { write(b, "preferences.json", "{\n  \"revision\": 3\n}") },
		"the layout of preferences.json":           func(b string) { write(b, "preferences.json", "{\"revision\": 2}") },
		"a value of another JSON file":             func(b string) { write(b, "state/other.json", `{"root":"`+b+`/y","at":12}`) },
		"a JSON line":                              func(b string) { write(b, "log.jsonl", "{\"a\":2}\n{\"b\":\""+b+"\"}\n") },
		"a file only one side has":                 func(b string) { write(b, "extra", "x") },
		"a mode":                                   func(b string) { _ = os.Chmod(filepath.Join(b, "log.jsonl"), 0o644) },
		"a byte of a file that is not JSON (TOML)": func(b string) { write(b, "plugin.toml", "id = \"my-89abcdeg\"\n") },
	} {
		a, b, nA, nB := setup()
		change(b)
		if d := compare(a, b, nA, nB); len(d) == 0 {
			t.Errorf("%s: no difference reported", name)
		}
	}
	// What normalisation removes is not a difference: the layout of a JSON file compared as values, a timestamp in it.
	a, b, nA, nB = setup()
	write(b, "state/other.json", "{\n  \"at\": 99,\n  \"root\": \""+b+"/x\"\n}")
	if d := compare(a, b, nA, nB); len(d) != 0 {
		t.Errorf("a reformatted JSON file with another timestamp differs: %v", d)
	}
}

func TestFuzzCallsAreRepeatableAndRefusedByTheDispatcher(t *testing.T) {
	describe := []byte(`{"ok":true,"value":{"abi":3,"dispatch":1,"methods":[
		{"name":"load_preferences","shape":"buf","args":[{"name":"directory","enc":"text"}]},
		{"name":"account","shape":"buf","args":[{"name":"request","enc":"json"}]},
		{"name":"theme_catalog","shape":"void","args":null},
		{"name":"save_preferences","shape":"multi","args":[{"name":"directory","enc":"text"},{"name":"expected_revision","enc":"u64"},{"name":"snapshot","enc":"json"}]},
		{"name":"settings.host_capabilities","shape":"multi","args":[{"name":"platform","enc":"text"}]},
		{"name":"macos.open_directory","shape":"multi","args":[{"name":"path","enc":"text"}]},
		{"name":"job.start","shape":"multi","args":[{"name":"method","enc":"text"}]},
		{"name":"mcp_install","shape":"buf","args":[{"name":"request","enc":"json"}]}
	]}}`)
	a, err := FuzzCalls(describe, 7)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := FuzzCalls(describe, 7)
	if !reflect.DeepEqual(a, b) {
		t.Fatal("the same seed generated other calls")
	}
	byMethod := map[string][]string{}
	for _, c := range a {
		byMethod[c.Method] = append(byMethod[c.Method], string(c.Params))
	}
	for _, skipped := range []string{"macos.open_directory", "job.start", "mcp_install"} {
		if len(byMethod[skipped]) > 0 {
			t.Errorf("%s was generated: %v", skipped, byMethod[skipped])
		}
	}
	for _, p := range byMethod["account"] {
		var v any
		if err := json.Unmarshal([]byte(p), &v); err != nil {
			t.Fatal(err)
		}
		switch v.(type) {
		case float64, bool:
		default:
			t.Errorf("account got %s, want only a number or a boolean", p)
		}
	}
	for _, p := range byMethod["load_preferences"] {
		var v any
		if err := json.Unmarshal([]byte(p), &v); err != nil {
			t.Fatal(err)
		}
		if _, ok := v.(string); ok {
			t.Errorf("load_preferences got the string %s, which it accepts", p)
		}
	}
	for _, p := range byMethod["settings.host_capabilities"] {
		if strings.HasPrefix(p, "{") {
			t.Errorf("an extension method got an object: %s", p)
		}
	}
	// Each object for the strictly decoded export breaks the table's rules in at least one way.
	for _, p := range byMethod["save_preferences"] {
		var o map[string]any
		if json.Unmarshal([]byte(p), &o) != nil {
			continue
		}
		_, dir := o["directory"].(string)
		rev, isNum := o["expected_revision"].(float64)
		_, hasSnap := o["snapshot"]
		unknown := len(o) > 3 || len(o) == 3 && !hasSnap
		if dir && isNum && rev >= 0 && rev == float64(int64(rev)) && rev < 1<<53 && hasSnap && !unknown {
			t.Errorf("save_preferences got well-formed params %s", p)
		}
	}
	if len(byMethod["theme_catalog"]) != 3 || len(byMethod["save_preferences"]) == 0 {
		t.Errorf("generated %v", byMethod)
	}
}
