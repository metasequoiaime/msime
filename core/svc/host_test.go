package svc

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// svcTestPlatform is the platform Init accepts on this GOOS.
func svcTestPlatform(t *testing.T) string {
	t.Helper()
	p, ok := compiledPlatform()
	if !ok {
		t.Fatalf("%s has no settings host", runtime.GOOS)
	}
	return p.AsStr()
}

// svcTestInit runs Init and fails unless it succeeds; the params are cleared after the test.
func svcTestInit(t *testing.T, request string) {
	t.Helper()
	if env := Init([]byte(request)); !json.Valid(env) || string(env[:10]) != `{"ok":true` {
		t.Fatalf("Init(%s) = %s", request, env)
	}
	t.Cleanup(func() {
		paramsMu.Lock()
		params = nil
		paramsMu.Unlock()
	})
}

func hostTestInvalid(detail string) string {
	b, _ := json.Marshal(detail)
	return `{"detail":` + string(b) + `,"error":"dispatch_invalid_params","method":"settings_host.init","ok":false}`
}

func TestHostInitAnswersAndRefusesAsTheSettingsHostInit(t *testing.T) {
	platform := svcTestPlatform(t)
	other := "linux"
	if platform == "linux" {
		other = "windows"
	}
	abs := filepath.Join(t.TempDir(), "host-options.json")
	for _, c := range []struct{ request, answer string }{
		{`{"platform":"` + platform + `"}`, `{"ok":true,"value":{"platform":"` + platform + `","settings_host":1}}`},
		{`{"platform":"` + platform + `","edition":"pinyin","host_options_path":` + string(hostTestJSON(abs)) + `}`, `{"ok":true,"value":{"platform":"` + platform + `","settings_host":1}}`},
		{`{"platform":"` + platform + `","edition":null,"host_options_path":null}`, `{"ok":true,"value":{"platform":"` + platform + `","settings_host":1}}`},
		{`{"platform":"` + other + `"}`, hostTestInvalid("platform is not the one this library was built for")},
		{`{"platform":"android"}`, hostTestInvalid("platform is not the one this library was built for")},
		{`{"platform":"MacOS"}`, hostTestInvalid("unknown platform")},
		{`{"platform":""}`, hostTestInvalid("unknown platform")},
		{`{"platform":"` + platform + `","edition":"no_such_edition"}`, hostTestInvalid("unknown edition")},
		{`{"platform":"` + platform + `","host_options_path":"relative/host-options.json"}`, hostTestInvalid("host_options_path must be absolute")},
		{`{"platform":"` + platform + `","host_options_path":""}`, hostTestInvalid("host_options_path must be absolute")},
		{`{}`, hostTestInvalid("missing field `platform` at line 1 column 2")},
		{``, hostTestInvalid("EOF while parsing a value at line 1 column 0")},
		{`{"platform":"` + platform + `","extra":1}`, hostTestInvalid("unknown field `extra`, expected one of `platform`, `edition`, `host_options_path` at line 1 column " + itoa(len(`{"platform":"`+platform+`","extra"`)))},
		{`{"platform":7}`, hostTestInvalid("invalid type: integer `7`, expected a string at line 1 column 13")},
	} {
		if got := string(Init([]byte(c.request))); got != c.answer {
			t.Errorf("Init(%s) = %s, want %s", c.request, got, c.answer)
		}
	}
	t.Cleanup(func() {
		paramsMu.Lock()
		params = nil
		paramsMu.Unlock()
	})
}

func hostTestJSON(s string) []byte {
	b, _ := json.Marshal(s)
	return b
}

func itoa(n int) string {
	b, _ := json.Marshal(n)
	return string(b)
}

func TestHostInitMayBeRepeatedAndAFailureKeepsTheParams(t *testing.T) {
	platform := svcTestPlatform(t)
	paramsMu.Lock()
	params = nil
	paramsMu.Unlock()
	if _, ok := Params(); ok {
		t.Fatal("params before any Init")
	}
	if Identity() != nil {
		t.Fatal("an identity before any Init")
	}
	abs := filepath.Join(t.TempDir(), "host-options.json")
	svcTestInit(t, `{"platform":"`+platform+`","edition":"wubi","host_options_path":`+string(hostTestJSON(abs))+`}`)
	p, ok := Params()
	if !ok || p.Platform.AsStr() != platform || p.Edition == nil || p.Edition.ID != "wubi" || p.HostOptionsPath != abs {
		t.Fatalf("params %+v", p)
	}
	Init([]byte(`{"platform":"` + platform + `","edition":"no_such_edition"}`))
	if p, _ := Params(); p.Edition == nil || p.Edition.ID != "wubi" {
		t.Errorf("a failed Init replaced the params: %+v", p)
	}
	svcTestInit(t, `{"platform":"`+platform+`"}`)
	if p, _ := Params(); p.Edition != nil || p.HostOptionsPath != "" {
		t.Errorf("a repeated Init kept the old params: %+v", p)
	}
	id := Identity()
	if id == nil || id.SettingsHost == nil || *id.SettingsHost != SettingsHostABI || id.Platform != platform {
		t.Errorf("identity %+v", id)
	}
}

func TestHostRegistrationPointsKeepTheFirstInstallation(t *testing.T) {
	// Start from no installation, whatever an area's registration installed, and put it back afterwards.
	probeMu.Lock()
	savedProbe, savedResolver := probe, resolver
	probe, resolver = nil, nil
	probeMu.Unlock()
	t.Cleanup(func() {
		probeMu.Lock()
		probe, resolver = savedProbe, savedResolver
		probeMu.Unlock()
	})
	if s := SystemInputStatusNow(); s.Enabled != nil || s.Current != nil {
		t.Errorf("status without a probe: %+v", s)
	}
	if _, ok := InstalledHostPathsResolver(); ok {
		t.Error("a resolver before any installation")
	}
	yes, no := true, false
	SetSystemInputProbe(func() SystemInputStatus { return SystemInputStatus{Enabled: &yes, Current: &no} })
	SetSystemInputProbe(func() SystemInputStatus { return SystemInputStatus{} })
	if s := SystemInputStatusNow(); s.Enabled == nil || !*s.Enabled || s.Current == nil || *s.Current {
		t.Errorf("status %+v, want the first probe's", s)
	}
	SetHostPathsResolver(func(HostParams) (HostPaths, error) { return HostPaths{PreferencesDirectory: "/first"}, nil })
	SetHostPathsResolver(func(HostParams) (HostPaths, error) { return HostPaths{}, errors.New("second") })
	r, ok := InstalledHostPathsResolver()
	if !ok {
		t.Fatal("no resolver")
	}
	if paths, err := r(HostParams{}); err != nil || paths.PreferencesDirectory != "/first" {
		t.Errorf("resolved %+v, %v; want the first resolver's", paths, err)
	}
}

func TestHostPathsAreWrittenAsTheRustStruct(t *testing.T) {
	res := "/r"
	for _, c := range []struct {
		paths HostPaths
		want  string
	}{
		{HostPaths{"/p", "/a", &res, "/s"}, `{"ok":true,"value":{"preferences_directory":"/p","account_directory":"/a","resources":"/r","state_directory":"/s"}}`},
		{HostPaths{"/p", "/a", nil, "/s"}, `{"ok":true,"value":{"preferences_directory":"/p","account_directory":"/a","resources":null,"state_directory":"/s"}}`},
	} {
		if got := string(OK(c.paths)); got != c.want {
			t.Errorf("%s, want %s", got, c.want)
		}
	}
}

func TestHostOptionsAreReadAsTheSettingsHostReadsThem(t *testing.T) {
	dir := t.TempDir()
	write := func(name string, data []byte) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, data, 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	doc, ok := ReadHostOptions(write("ok.json", []byte(`{"edition":"pinyin","edition":"wubi","n":1}`)))
	if m, isMap := doc.(map[string]any); !ok || !isMap || m["edition"] != "wubi" || m["n"] != uint64(1) {
		t.Errorf("document %#v, %v", doc, ok)
	}
	padded := append([]byte(`{"a":"`), make([]byte, MaxHostOptionsBytes)...)
	for i := 6; i < len(padded); i++ {
		padded[i] = 'x'
	}
	padded = append(padded, `"}`...)
	if _, ok := ReadHostOptions(write("long.json", padded)); ok {
		t.Error("a document past the limit was read whole")
	}
	exact := append([]byte(`[`), make([]byte, MaxHostOptionsBytes-2)...)
	for i := 1; i < len(exact); i++ {
		exact[i] = ' '
	}
	exact = append(exact, ']')
	if doc, ok := ReadHostOptions(write("exact.json", exact)); !ok || doc == nil {
		t.Errorf("a document of exactly the limit: %v, %v", doc, ok)
	}
	for name, p := range map[string]string{"missing": filepath.Join(dir, "missing.json"), "directory": dir, "not json": write("bad.json", []byte("{"))} {
		if _, ok := ReadHostOptions(p); ok {
			t.Errorf("%s was read", name)
		}
	}
	if _, ok := HostOptionsDocument(); ok {
		t.Error("a document before Init")
	}
	svcTestInit(t, `{"platform":"`+svcTestPlatform(t)+`","host_options_path":`+string(hostTestJSON(filepath.Join(dir, "ok.json")))+`}`)
	if doc, ok := HostOptionsDocument(); !ok || doc.(map[string]any)["edition"] != "wubi" {
		t.Errorf("Init's document %#v, %v", doc, ok)
	}
}
