// Command genroutes writes core/router's generated route table, routes_gen.go, from routes.json (schema core-routes/v2), the file where each wire v1 method's state (rust, shadow or go) and, optionally, the GOOS values its route applies on are switched by hand. With -bridge it first adds to routes.json, as rust, every method a built msime-host-bridge describes that the file lacks; it never removes one, since each platform's Rust core describes a different set. It then fails unless every listed method the bridge does not describe has a goos that excludes the bridge's GOOS or is a Go-only method (routed go with a goos list). The adapter methods core/router routes by itself (events.poll, job.*, host.*, dispatch.describe) are never listed.
//
// From core/router:
//
//	go generate                                        # routes.json -> routes_gen.go
//	go run ./internal/genroutes -bridge "$MSIME_HOST_BRIDGE"  # add newly described methods, then generate
package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"go/format"
	"io"
	"log"
	"os"
	"os/exec"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"msime/core/wire"
)

// Routes is routes.json.
type Routes struct {
	Schema  string           `json:"schema"`
	About   string           `json:"about"`
	Methods map[string]Entry `json:"methods"`
}

// Entry is one method of routes.json: a bare state, or {state, goos} for a route that applies only on the listed GOOS values. A go or shadow route whose goos excludes the running GOOS resolves to rust.
type Entry struct {
	State string
	GOOS  []string
}

// goosValues are the GOOS values a route may name.
var goosValues = map[string]bool{"android": true, "darwin": true, "ios": true, "linux": true, "ohos": true, "windows": true}

// UnmarshalJSON reads a bare state or {state, goos}, refusing unknown members and an empty goos.
func (e *Entry) UnmarshalJSON(b []byte) error {
	var st string
	if json.Unmarshal(b, &st) == nil {
		*e = Entry{State: st}
		return nil
	}
	var o struct {
		State *string  `json:"state"`
		GOOS  []string `json:"goos"`
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&o); err != nil {
		return fmt.Errorf("a route is a state or {state, goos}: %w", err)
	}
	if o.State == nil {
		return errors.New("a route object needs state")
	}
	if len(o.GOOS) == 0 {
		return errors.New("a route object needs a non-empty goos; write a route for every GOOS as a bare state")
	}
	*e = Entry{State: *o.State, GOOS: o.GOOS}
	return nil
}

// marshal writes the entry on one line: a bare state, or {"state": ..., "goos": [...]}.
func (e Entry) marshal() ([]byte, error) {
	st, err := json.Marshal(e.State)
	if err != nil {
		return nil, err
	}
	if len(e.GOOS) == 0 {
		return st, nil
	}
	goos, err := json.Marshal(e.GOOS)
	if err != nil {
		return nil, err
	}
	return fmt.Appendf(nil, `{"state": %s, "goos": %s}`, st, bytes.ReplaceAll(goos, []byte(`","`), []byte(`", "`))), nil
}

// AppliesOn reports whether the entry's goos lists goos, or lists none.
func (e Entry) AppliesOn(goos string) bool {
	return len(e.GOOS) == 0 || slices.Contains(e.GOOS, goos)
}

const schema = "core-routes/v2"

func main() {
	log.SetFlags(0)
	routesPath := flag.String("routes", "routes.json", "the hand-switched route file")
	out := flag.String("out", "routes_gen.go", "the generated Go file")
	bridge := flag.String("bridge", "", "a msime-host-bridge binary whose dispatch.describe adds missing methods to the route file and checks the ones it does not describe")
	flag.Parse()
	routes, err := Load(*routesPath)
	if err != nil {
		log.Fatal(err)
	}
	if *bridge != "" {
		names, platform, err := Describe(*bridge)
		if err != nil {
			log.Fatal(err)
		}
		added := routes.Add(names)
		raw, err := routes.Marshal()
		if err != nil {
			log.Fatal(err)
		}
		if err := os.WriteFile(*routesPath, raw, 0o644); err != nil {
			log.Fatal(err)
		}
		log.Printf("genroutes: %d methods described, %d added", len(names), added)
		goos, err := PlatformGOOS(platform)
		if err != nil {
			log.Fatal(err)
		}
		if err := routes.Check(names, goos); err != nil {
			log.Fatal(err)
		}
	}
	src, err := Render(routes)
	if err != nil {
		log.Fatal(err)
	}
	if err := os.WriteFile(*out, src, 0o644); err != nil {
		log.Fatal(err)
	}
}

// Load reads and checks a route file: its schema, every state and goos, and that no adapter method is listed.
func Load(path string) (*Routes, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var r Routes
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&r); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if r.Schema != schema {
		return nil, fmt.Errorf("%s: schema %q, want %q", path, r.Schema, schema)
	}
	for name, e := range r.Methods {
		switch e.State {
		case "rust", "shadow", "go":
		default:
			return nil, fmt.Errorf("%s: %s: unknown state %q", path, name, e.State)
		}
		seen := map[string]bool{}
		for _, g := range e.GOOS {
			if !goosValues[g] {
				return nil, fmt.Errorf("%s: %s: unknown goos %q, want android, darwin, ios, linux, ohos or windows", path, name, g)
			}
			if seen[g] {
				return nil, fmt.Errorf("%s: %s: goos %q listed twice", path, name, g)
			}
			seen[g] = true
		}
		if wire.IsAdapter(name) {
			return nil, fmt.Errorf("%s: %s is an adapter method the router routes by itself", path, name)
		}
	}
	return &r, nil
}

// Add lists every name not yet in the file as rust, skipping adapter methods, and returns how many it added.
func (r *Routes) Add(names []string) int {
	if r.Methods == nil {
		r.Methods = map[string]Entry{}
	}
	added := 0
	for _, n := range names {
		if _, ok := r.Methods[n]; ok || wire.IsAdapter(n) {
			continue
		}
		r.Methods[n] = Entry{State: "rust"}
		added++
	}
	return added
}

// Check fails unless every listed method is described by a Rust core built for goos (described), or is marked as not expected there: its goos excludes goos (another platform's method, such as crates/settings-host/src/linux_*.rs on a macOS bridge), or it is routed go with a goos list (a Go-only method).
func (r *Routes) Check(described []string, goos string) error {
	missing := r.undescribed(described, goos)
	if len(missing) == 0 {
		return nil
	}
	return fmt.Errorf("the Rust core for %s does not describe %s: give each a goos that excludes %s, or route it go with a goos list if only Go answers it", goos, strings.Join(missing, ", "), goos)
}

// undescribed lists, in name order, the methods Check refuses.
func (r *Routes) undescribed(described []string, goos string) []string {
	have := make(map[string]bool, len(described))
	for _, n := range described {
		have[n] = true
	}
	var missing []string
	for name, e := range r.Methods {
		if have[name] || !e.AppliesOn(goos) || (e.State == "go" && len(e.GOOS) > 0) {
			continue
		}
		missing = append(missing, name)
	}
	sort.Strings(missing)
	return missing
}

// PlatformGOOS is the GOOS of a dispatch.describe platform.
func PlatformGOOS(platform string) (string, error) {
	switch platform {
	case "macos":
		return "darwin", nil
	case "linux", "windows", "ios", "android":
		return platform, nil
	case "harmony":
		return "ohos", nil
	}
	return "", fmt.Errorf("dispatch.describe platform %q has no GOOS", platform)
}

// Marshal writes the file as it is kept: indented, one method per line in name order, a final newline.
func (r *Routes) Marshal() ([]byte, error) {
	var b bytes.Buffer
	str := func(s string) error {
		raw, err := marshalString(s)
		if err != nil {
			return err
		}
		b.Write(raw)
		return nil
	}
	b.WriteString("{\n  \"schema\": ")
	if err := str(r.Schema); err != nil {
		return nil, err
	}
	b.WriteString(",\n  \"about\": ")
	if err := str(r.About); err != nil {
		return nil, err
	}
	b.WriteString(",\n  \"methods\": {")
	names := make([]string, 0, len(r.Methods))
	for n := range r.Methods {
		names = append(names, n)
	}
	sort.Strings(names)
	for i, n := range names {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString("\n    ")
		if err := str(n); err != nil {
			return nil, err
		}
		b.WriteString(": ")
		raw, err := r.Methods[n].marshal()
		if err != nil {
			return nil, err
		}
		b.Write(raw)
	}
	if len(names) > 0 {
		b.WriteString("\n  ")
	}
	b.WriteString("}\n}\n")
	return b.Bytes(), nil
}

// marshalString is a JSON string without HTML escaping.
func marshalString(s string) ([]byte, error) {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(s); err != nil {
		return nil, err
	}
	return bytes.TrimSuffix(b.Bytes(), []byte("\n")), nil
}

// Render returns routes_gen.go for r.
func Render(r *Routes) ([]byte, error) {
	names := make([]string, 0, len(r.Methods))
	for n := range r.Methods {
		names = append(names, n)
	}
	sort.Strings(names)
	consts := map[string]string{"rust": "Rust", "shadow": "Shadow", "go": "Go"}
	var b bytes.Buffer
	b.WriteString("// Code generated by go run ./internal/genroutes from routes.json; DO NOT EDIT.\n\npackage router\n\n")
	b.WriteString("// generated is routes.json: every wire v1 method the Rust core describes, and the other platforms' and Go-only methods it lists, with its state and the GOOS values it applies on.\n")
	b.WriteString("var generated = map[string]Route{\n")
	for _, n := range names {
		e := r.Methods[n]
		if len(e.GOOS) == 0 {
			fmt.Fprintf(&b, "\t%q: {State: %s},\n", n, consts[e.State])
			continue
		}
		quoted := make([]string, len(e.GOOS))
		for i, g := range e.GOOS {
			quoted[i] = strconv.Quote(g)
		}
		fmt.Fprintf(&b, "\t%q: {State: %s, GOOS: []string{%s}},\n", n, consts[e.State], strings.Join(quoted, ", "))
	}
	b.WriteString("}\n")
	return format.Source(b.Bytes())
}

// Describe runs the bridge at path, asks dispatch.describe and returns the method names and the platform it reports.
func Describe(path string) ([]string, string, error) {
	cmd := exec.Command(path)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, "", err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, "", err
	}
	if err := cmd.Start(); err != nil {
		return nil, "", err
	}
	defer func() {
		_ = stdin.Close()
		done := make(chan struct{})
		go func() { _ = cmd.Wait(); close(done) }()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			_ = cmd.Process.Kill()
			<-done
		}
	}()
	if _, err := io.WriteString(stdin, `{"id":1,"method":"dispatch.describe","params":null}`+"\n"); err != nil {
		return nil, "", err
	}
	sc := bufio.NewScanner(stdout)
	sc.Buffer(make([]byte, 64<<10), 64<<20)
	if !sc.Scan() {
		if err := sc.Err(); err != nil {
			return nil, "", err
		}
		return nil, "", errors.New("the bridge answered nothing")
	}
	var line struct {
		Envelope json.RawMessage `json:"envelope"`
	}
	if err := json.Unmarshal(sc.Bytes(), &line); err != nil {
		return nil, "", err
	}
	e, err := wire.ParseEnvelope(line.Envelope)
	if err != nil {
		return nil, "", err
	}
	if !e.OK {
		return nil, "", fmt.Errorf("dispatch.describe: %v", e.Err)
	}
	var d wire.Describe
	if err := json.Unmarshal(e.Value, &d); err != nil {
		return nil, "", err
	}
	names := make([]string, 0, len(d.Methods))
	for _, m := range d.Methods {
		names = append(names, m.Name)
	}
	return names, d.Platform, nil
}
