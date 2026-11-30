package main

import (
	"bytes"
	"os"
	"reflect"
	"strings"
	"testing"
)

// TestGeneratedTableIsCurrent fails when routes.json was switched without running go generate in core/router.
func TestGeneratedTableIsCurrent(t *testing.T) {
	r, err := Load("../../routes.json")
	if err != nil {
		t.Fatal(err)
	}
	want, err := Render(r)
	if err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile("../../routes_gen.go")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Fatal("core/router/routes_gen.go is stale: run go generate in core/router")
	}
	raw, err := os.ReadFile("../../routes.json")
	if err != nil {
		t.Fatal(err)
	}
	kept, err := r.Marshal()
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(raw, kept) {
		t.Fatal("core/router/routes.json is not in its kept form (indented, sorted, final newline): run go run ./internal/genroutes -bridge <bridge> or reformat it")
	}
}

func TestAddSkipsAdaptersAndKnownMethods(t *testing.T) {
	r := &Routes{Schema: schema, Methods: map[string]Entry{"kept": {State: "go"}}}
	if n := r.Add([]string{"kept", "events.poll", "job.start", "events.watch", "fresh"}); n != 2 {
		t.Fatalf("added %d, want 2", n)
	}
	if r.Methods["kept"].State != "go" || r.Methods["fresh"].State != "rust" || r.Methods["events.watch"].State != "rust" {
		t.Fatalf("methods = %v", r.Methods)
	}
	if _, ok := r.Methods["events.poll"]; ok {
		t.Fatal("an adapter method was listed")
	}
}

func TestLoadRefusesUnknownStatesAndAdapters(t *testing.T) {
	dir := t.TempDir()
	for _, body := range []string{
		`{"schema":"core-routes/v2","about":"","methods":{"m":"maybe"}}`,
		`{"schema":"core-routes/v2","about":"","methods":{"job.result":"rust"}}`,
		`{"schema":"other","about":"","methods":{}}`,
		`{"schema":"core-routes/v1","about":"","methods":{"m":"rust"}}`,
		`{"schema":"core-routes/v2","about":"","methods":{},"extra":1}`,
		`{"schema":"core-routes/v2","about":"","methods":{"m":{"state":"maybe","goos":["linux"]}}}`,
		`{"schema":"core-routes/v2","about":"","methods":{"m":{"state":"go","goos":["plan9"]}}}`,
		`{"schema":"core-routes/v2","about":"","methods":{"m":{"state":"go","goos":["linux","linux"]}}}`,
		`{"schema":"core-routes/v2","about":"","methods":{"m":{"state":"go","goos":[]}}}`,
		`{"schema":"core-routes/v2","about":"","methods":{"m":{"state":"go"}}}`,
		`{"schema":"core-routes/v2","about":"","methods":{"m":{"goos":["linux"]}}}`,
		`{"schema":"core-routes/v2","about":"","methods":{"m":{"state":"go","goos":["linux"],"why":1}}}`,
		`{"schema":"core-routes/v2","about":"","methods":{"m":1}}`,
	} {
		p := dir + "/routes.json"
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := Load(p); err == nil {
			t.Errorf("Load accepted %s", body)
		}
	}
}

// TestV2ParsesMarshalsAndRenders round-trips both entry forms through Load, Marshal and Render.
func TestV2ParsesMarshalsAndRenders(t *testing.T) {
	body := `{"schema":"core-routes/v2","about":"a <b>","methods":{"plain":"rust","desk":{"state":"go","goos":["darwin","linux","windows"]},"lin":{"state":"rust","goos":["linux"]}}}`
	p := t.TempDir() + "/routes.json"
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	r, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}
	if e := r.Methods["desk"]; e.State != "go" || strings.Join(e.GOOS, ",") != "darwin,linux,windows" {
		t.Fatalf("desk = %+v", e)
	}
	if e := r.Methods["plain"]; e.State != "rust" || e.GOOS != nil {
		t.Fatalf("plain = %+v", e)
	}
	kept, err := r.Marshal()
	if err != nil {
		t.Fatal(err)
	}
	want := `{
  "schema": "core-routes/v2",
  "about": "a <b>",
  "methods": {
    "desk": {"state": "go", "goos": ["darwin", "linux", "windows"]},
    "lin": {"state": "rust", "goos": ["linux"]},
    "plain": "rust"
  }
}
`
	if string(kept) != want {
		t.Fatalf("Marshal =\n%s\nwant\n%s", kept, want)
	}
	if err := os.WriteFile(p, kept, 0o600); err != nil {
		t.Fatal(err)
	}
	again, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(again, r) {
		t.Fatalf("the kept form reads back as %+v, want %+v", again, r)
	}
	src, err := Render(r)
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range []string{
		`"desk":  {State: Go, GOOS: []string{"darwin", "linux", "windows"}},`,
		`"lin":   {State: Rust, GOOS: []string{"linux"}},`,
		`"plain": {State: Rust},`,
	} {
		if !bytes.Contains(src, []byte(line)) {
			t.Errorf("rendered source lacks %s:\n%s", line, src)
		}
	}
	empty, err := (&Routes{Schema: schema}).Marshal()
	if err != nil || string(empty) != "{\n  \"schema\": \"core-routes/v2\",\n  \"about\": \"\",\n  \"methods\": {}\n}\n" {
		t.Fatalf("empty Marshal = %q, %v", empty, err)
	}
}

func TestCheckAcceptsOtherPlatformsAndGoOnlyMethods(t *testing.T) {
	r := &Routes{Schema: schema, Methods: map[string]Entry{
		"described":   {State: "rust"},
		"linux.only":  {State: "rust", GOOS: []string{"linux"}},
		"go.only":     {State: "go", GOOS: []string{"darwin", "linux", "windows"}},
		"mac.missing": {State: "rust", GOOS: []string{"darwin"}},
		"gone":        {State: "rust"},
		"go.every":    {State: "go"},
	}}
	if got := strings.Join(r.undescribed([]string{"described", "events.poll"}, "darwin"), " "); got != "go.every gone mac.missing" {
		t.Fatalf("refused on darwin: %s", got)
	}
	if err := r.Check([]string{"described"}, "darwin"); err == nil || !strings.Contains(err.Error(), "go.every, gone, mac.missing") {
		t.Fatalf("Check = %v", err)
	}
	delete(r.Methods, "gone")
	delete(r.Methods, "go.every")
	delete(r.Methods, "mac.missing")
	if err := r.Check([]string{"described"}, "darwin"); err != nil {
		t.Fatal(err)
	}
	if err := r.Check([]string{"described"}, "linux"); err == nil || !strings.Contains(err.Error(), "linux.only") {
		t.Fatalf("on linux the linux method must be described: %v", err)
	}
}

func TestPlatformGOOS(t *testing.T) {
	for platform, want := range map[string]string{"macos": "darwin", "linux": "linux", "windows": "windows", "ios": "ios", "android": "android", "harmony": "ohos"} {
		if got, err := PlatformGOOS(platform); err != nil || got != want {
			t.Errorf("PlatformGOOS(%s) = %s, %v", platform, got, err)
		}
	}
}
