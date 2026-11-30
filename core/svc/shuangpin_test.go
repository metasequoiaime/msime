//go:build darwin || (linux && !android) || windows

package svc

import (
	"bufio"
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"msime/core/base/sjson"
	"msime/core/prefs"
	"msime/core/shuangpin"
	"msime/core/wire"

	"github.com/go-json-experiment/json/jsontext"
)

func shuangpinTestRequest(method, params string) *Request {
	return &Request{Ctx: context.Background(), Method: method, Params: []byte(params)}
}

func shuangpinTestJSON(t *testing.T, value any) []byte {
	t.Helper()
	raw, err := sjson.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func shuangpinTestCall(method string, params []byte) []byte {
	request := &Request{Ctx: context.Background(), Method: method, Params: params}
	if method == "settings.builtin_shuangpin_table" {
		return shuangpinBuiltin(request)
	}
	return shuangpinValidate(request)
}

func TestShuangpinBuiltinsAndDescriptions(t *testing.T) {
	core := wire.New(wire.Options{})
	t.Cleanup(func() { _ = core.Close() })
	shuangpinRegister(core, &Deps{})
	recorded := svcTestRecordedMethods(t)
	for _, method := range []string{"settings.builtin_shuangpin_table", "settings.validate_shuangpin_custom_profile"} {
		description, ok := core.Lookup(method)
		if !ok || !svcTestSameJSON(t, shuangpinTestJSON(t, description), recorded[method]) {
			t.Fatalf("description %s: %+v", method, description)
		}
	}
	for _, profile := range []prefs.ShuangpinProfile{prefs.ShuangpinXiaohe, prefs.ShuangpinZiranma, prefs.ShuangpinShoudao, prefs.ShuangpinMicrosoft, prefs.ShuangpinSmartAbc, prefs.ShuangpinCustom} {
		t.Run(profile.String(), func(t *testing.T) {
			params := shuangpinTestJSON(t, map[string]any{"name": profile})
			got, err := core.Call(context.Background(), "settings.builtin_shuangpin_table", params)
			if err != nil {
				t.Fatal(err)
			}
			envelope, err := wire.ParseEnvelope(got)
			if err != nil || !envelope.OK {
				t.Fatalf("table: %s, parse=%v", got, err)
			}
			value := envelope.Value
			if profile == prefs.ShuangpinCustom {
				if string(value) != "null" {
					t.Fatal("custom has built-in table")
				}
				return
			}
			var table prefs.ShuangpinCustomProfile
			if err := sjson.Unmarshal(value, &table); err != nil {
				t.Fatal(err)
			}
			if len(table.Initials) != 3 || len(table.Finals) != 33 || len(table.ZeroInitials) != 12 {
				t.Fatalf("table shape: %s", value)
			}
			validated, err := core.Call(context.Background(), "settings.validate_shuangpin_custom_profile", shuangpinTestJSON(t, map[string]any{"profile": table}))
			if err != nil || string(validated) != `{"ok":true,"value":null}` {
				t.Fatalf("valid table: %s, %v", validated, err)
			}
		})
	}
}

func TestShuangpinProblems(t *testing.T) {
	cases := []struct {
		name string
		edit func(*prefs.ShuangpinCustomProfile)
		want string
	}{
		{"unknown", func(p *prefs.ShuangpinCustomProfile) { p.Initials["b"] = "b" }, `{"kind":"unknown_unit","part":"initials","unit":"b"}`},
		{"missing", func(p *prefs.ShuangpinCustomProfile) {
			if _, ok := p.Finals["iong"]; !ok {
				t.Fatal("missing fixture iong")
			}
			delete(p.Finals, "iong")
		}, `{"kind":"missing_unit","part":"finals","unit":"iong"}`},
		{"invalid", func(p *prefs.ShuangpinCustomProfile) { p.ZeroInitials["a"] = ";A" }, `{"key":";a","kind":"invalid_key","part":"zero_initials","unit":"a"}`},
		{"taken", func(p *prefs.ShuangpinCustomProfile) { p.Initials["sh"] = "s" }, `{"key":"s","kind":"initial_key_taken","part":"initials","unit":"sh"}`},
		{"ambiguous", func(p *prefs.ShuangpinCustomProfile) { p.ZeroInitials["a"] = "ua" }, `{"code":"ua","first":"sha","kind":"ambiguous_code","second":"a"}`},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			table := shuangpin.Builtin(prefs.ShuangpinXiaohe)
			test.edit(table)
			params := shuangpinTestJSON(t, map[string]any{"profile": table})
			got := shuangpinValidate(&Request{Method: "settings.validate_shuangpin_custom_profile", Params: params})
			want := `{"ok":true,"value":` + test.want + `}`
			if string(got) != want {
				t.Fatalf("%s; want %s", got, want)
			}
		})
	}
}

func TestShuangpinAcceptsTypedParams(t *testing.T) {
	for _, test := range []struct{ method, params, detail string }{
		{"settings.builtin_shuangpin_table", `{}`, "missing field `name`"},
		{"settings.builtin_shuangpin_table", `{"name":"future"}`, "unknown variant"},
		{"settings.builtin_shuangpin_table", `{"name":"xiaohe","extra":1}`, "unknown field `extra`"},
		{"settings.builtin_shuangpin_table", `{"name":"xiaohe","name":"custom"}`, "duplicate field `name`"},
		{"settings.builtin_shuangpin_table", `{"name":null}`, "expected value at line 1 column 9"},
		{"settings.validate_shuangpin_custom_profile", `{}`, "missing field `profile`"},
		{"settings.validate_shuangpin_custom_profile", `{"profile":null}`, "struct ShuangpinCustomProfile"},
		{"settings.validate_shuangpin_custom_profile", `{"profile":{"initials":null}}`, "expected a map"},
		{"settings.validate_shuangpin_custom_profile", `{"profile":{"initials":{},"initials":{}}}`, "duplicate field `initials`"},
		{"settings.validate_shuangpin_custom_profile", `{"profile":{"finals":{"a":1}}}`, "expected a string"},
		{"settings.validate_shuangpin_custom_profile", `{"profile":{},"extra":1}`, "unknown field `extra`"},
	} {
		got := shuangpinTestCall(test.method, []byte(test.params))
		if !bytes.Contains(got, []byte(`"error":"dispatch_invalid_params"`)) || !bytes.Contains(got, []byte(test.detail)) {
			t.Fatalf("parse priority %s: %s", test.params, got)
		}
	}
	for _, params := range []string{`{"profile":{}}`, `{"profile":{"future":null}}`, `{"profile":{"initials":{},"finals":{},"zero_initials":{}}}`} {
		got := shuangpinValidate(shuangpinTestRequest("settings.validate_shuangpin_custom_profile", params))
		if string(got) != `{"ok":true,"value":{"kind":"missing_unit","part":"initials","unit":"zh"}}` {
			t.Fatalf("profile defaults %s: %s", params, got)
		}
	}
	var parsed shuangpinProfileParams
	if err := Parse([]byte(`{"profile":{"initials":{"zh":"b","zh":"v"}}}`), &parsed); err != nil || parsed.Profile.Initials["zh"] != "v" {
		t.Fatalf("map last-value contract: %+v, %v", parsed, err)
	}
	got := shuangpinBuiltin(shuangpinTestRequest("settings.builtin_shuangpin_table", `{"name":{"custom":null}}`))
	if string(got) != `{"ok":true,"value":null}` {
		t.Fatalf("enum map form: %s", got)
	}
}

// 逐条保留语料中的输入与完整响应；两平台 p2 JSON 是兼容性数据，不是 Windows 或其他宿主的运行证据。
func TestShuangpinRecordedCalls(t *testing.T) {
	repo := svcTestRepoRoot(t)
	count := 0
	for _, pattern := range []string{"testdata/difftest/recorded/*.jsonl", "testdata/difftest/p2/linux/*.jsonl", "testdata/difftest/p2/darwin/*.jsonl"} {
		files, err := filepath.Glob(filepath.Join(repo, pattern))
		if err != nil {
			t.Fatal(err)
		}
		for _, file := range files {
			data, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			scanner := bufio.NewScanner(bytes.NewReader(data))
			scanner.Buffer(make([]byte, 64<<10), 256<<20)
			for scanner.Scan() {
				var step struct {
					Method   string         `json:"method"`
					Params   jsontext.Value `json:"params"`
					Envelope jsontext.Value `json:"envelope"`
				}
				if err := sjson.Unmarshal(scanner.Bytes(), &step); err != nil {
					t.Fatal(err)
				}
				if step.Method != "settings.builtin_shuangpin_table" && step.Method != "settings.validate_shuangpin_custom_profile" {
					continue
				}
				params, err := CanonicalJSON(step.Params)
				if err != nil {
					t.Fatal(err)
				}
				got := shuangpinTestCall(step.Method, params)
				if !bytes.Equal(got, step.Envelope) {
					t.Errorf("%s %s: %s; recorded %s", filepath.Base(file), step.Method, got, step.Envelope)
				}
				count++
			}
			if err := scanner.Err(); err != nil {
				t.Fatal(err)
			}
		}
	}
	if count == 0 {
		t.Fatal("no recorded shuangpin calls")
	}
	t.Logf("compared %d complete recorded envelopes", count)
}

func TestShuangpinMapSequenceAndNoPreferencePrecheck(t *testing.T) {
	for _, params := range []string{`[{}]`, `{"profile":[{},{},{}]}`} {
		got := shuangpinValidate(shuangpinTestRequest("settings.validate_shuangpin_custom_profile", params))
		if string(got) != `{"ok":true,"value":{"kind":"missing_unit","part":"initials","unit":"zh"}}` {
			t.Fatalf("struct sequence %s: %s", params, got)
		}
	}
	unit := strings.Repeat("a", prefs.ShuangpinCustomMaxUnitBytes+1)
	profile := prefs.ShuangpinCustomProfile{Initials: map[string]string{unit: "v"}}
	if profile.Validate() {
		t.Fatal("fixture does not exceed preference bound")
	}
	got := shuangpinValidate(&Request{Method: "settings.validate_shuangpin_custom_profile", Params: shuangpinTestJSON(t, map[string]any{"profile": profile})})
	if string(got) != `{"ok":true,"value":{"kind":"unknown_unit","part":"initials","unit":"`+unit+`"}}` {
		t.Fatalf("settings request was incorrectly prechecked as saved preferences: %s", got)
	}
}
