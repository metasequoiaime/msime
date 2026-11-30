// Package difftest is the service differential harness of design section 7.4: it replays recorded wire v1 sessions against two backends that speak the stdio protocol of crates/host-bridge, each with state roots of its own, and reports every difference between their normalised envelopes, their events and the file trees they leave behind. Files design section 4.2 names as byte-sensitive are compared byte for byte; other JSON is compared as values; anything else byte for byte.
//
// The corpus lives in testdata/difftest/recorded at the repository root, one session per file. Sessions come from the settings app's bridge-tagged tests, run with MSIME_HOST_BRIDGE pointing at cmd/msime-core-bridge in recorder mode (go run ./core/internal/difftest/record), and from a generator that derives malformed calls from dispatch.describe (fuzz.go). The P2 corpus beside it, testdata/difftest/p2/<goos>, holds scripted sessions per method family recorded by go run ./core/internal/difftest/p2corpus on each platform, with a <family>.methods.json manifest per family (P2CorpusDir). Every session names the platform it was recorded on and is only replayed there (LoadCorpus). In this phase both backends are crates/host-bridge (TestRustVsRust), which proves the normalisation sound: any difference it reports is noise the rules failed to remove.
package difftest

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Session is one recorded bridge process: the environment it started with, the files its state roots held when the session first named them, what the caller changed in those roots between its calls, and its calls in the order they arrived.
//
// Paths in it are placeholders: {{home}} for a HOME outside the temporary directory, {{tmp:N}} for the Nth temporary root (a directory directly below the temporary directory, such as one test's t.TempDir() parent), {{repo}} for the repository root. Ids that only exist at run time are placeholders too, each a JSON string standing for a number: {{job@S}} is the job id the job.start of step S returned, {{watch@S}} the watch id the events.watch of step S returned, {{call#K}} the call id of the Kth host.call event. Random ids an earlier envelope issued appear inside strings as {{uuid:N}} and my-{{plugin:N}}, the Nth such id in the order the session's envelopes first show them.
type Session struct {
	Name string
	// Platform is the GOOS the session was recorded on: the Rust core answers differently per platform, so a session only replays there.
	Platform string
	Env      map[string]string
	Seeds    []Seed
	Deltas   []Delta // in the order sortDeltas gives
	Steps    []Step
}

// Seed is one directory or file of a state root at the start of a session. Text holds a UTF-8 file with path placeholders; B64 any other file.
type Seed struct {
	Path string  `json:"seed"`
	Mode string  `json:"mode"`
	Dir  bool    `json:"dir,omitempty"`
	Text *string `json:"text,omitempty"`
	B64  string  `json:"b64,omitempty"`
}

// Delta is one change the caller made in a state root between two calls, applied by the replay before step Before: a directory or file written (Mode, Dir, Text or B64 as in a Seed) or a path removed with everything below it.
type Delta struct {
	Before  int     `json:"before"`
	Path    string  `json:"delta"`
	Removed bool    `json:"removed,omitempty"`
	Mode    string  `json:"mode,omitempty"`
	Dir     bool    `json:"dir,omitempty"`
	Text    *string `json:"text,omitempty"`
	B64     string  `json:"b64,omitempty"`
}

// sortDeltas orders deltas as the replay applies them: by step, the removals of a step before its writes, and paths in order, so a directory comes before what is in it.
func sortDeltas(ds []Delta) {
	sort.Slice(ds, func(i, j int) bool {
		a, b := ds[i], ds[j]
		if a.Before != b.Before {
			return a.Before < b.Before
		}
		if a.Removed != b.Removed {
			return a.Removed
		}
		return a.Path < b.Path
	})
}

// Step is one call. Envelope is what the recording's backend answered, normalised; the replay compares its two backends with each other, so it is kept for reading a fixture and for checking a backend against the recording once the Rust oracle is gone.
type Step struct {
	Step     int             `json:"step"`
	Method   string          `json:"method"`
	Params   json.RawMessage `json:"params"`
	Envelope json.RawMessage `json:"envelope"`
}

type header struct {
	Session  string            `json:"session"`
	Platform string            `json:"platform"`
	Env      map[string]string `json:"env"`
}

// Marshal writes s in the fixture format: a header line {"session","platform","env"}, one line per seed, then one line per step, each after the lines of the deltas applied before it. The output depends only on s.
func (s *Session) Marshal() ([]byte, error) {
	if s.Platform == "" {
		return nil, fmt.Errorf("session %s names no platform", s.Name)
	}
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	env := s.Env
	if env == nil {
		env = map[string]string{}
	}
	if err := enc.Encode(header{Session: s.Name, Platform: s.Platform, Env: env}); err != nil {
		return nil, err
	}
	for _, seed := range s.Seeds {
		if err := enc.Encode(seed); err != nil {
			return nil, err
		}
	}
	deltas := append([]Delta(nil), s.Deltas...)
	sortDeltas(deltas)
	for _, st := range s.Steps {
		for len(deltas) > 0 && deltas[0].Before <= st.Step {
			if err := enc.Encode(deltas[0]); err != nil {
				return nil, fmt.Errorf("delta %s: %w", deltas[0].Path, err)
			}
			deltas = deltas[1:]
		}
		if err := enc.Encode(st); err != nil {
			return nil, fmt.Errorf("step %d: %w", st.Step, err)
		}
	}
	if len(deltas) > 0 {
		return nil, fmt.Errorf("delta %s is before step %d, which the session does not have", deltas[0].Path, deltas[0].Before)
	}
	return b.Bytes(), nil
}

// Unmarshal reads a fixture.
func Unmarshal(data []byte) (*Session, error) {
	sc := bufio.NewScanner(bytes.NewReader(data))
	sc.Buffer(make([]byte, 64<<10), 256<<20)
	s := &Session{}
	line := 0
	for sc.Scan() {
		line++
		raw := sc.Bytes()
		if len(bytes.TrimSpace(raw)) == 0 {
			continue
		}
		var probe map[string]json.RawMessage
		if err := json.Unmarshal(raw, &probe); err != nil {
			return nil, fmt.Errorf("line %d: %w", line, err)
		}
		switch {
		case line == 1:
			var h header
			if err := strictUnmarshal(raw, &h); err != nil {
				return nil, fmt.Errorf("line 1: header: %w", err)
			}
			s.Name, s.Platform, s.Env = h.Session, h.Platform, h.Env
		case probe["seed"] != nil:
			var seed Seed
			if err := strictUnmarshal(raw, &seed); err != nil {
				return nil, fmt.Errorf("line %d: seed: %w", line, err)
			}
			s.Seeds = append(s.Seeds, seed)
		case probe["delta"] != nil:
			var d Delta
			if err := strictUnmarshal(raw, &d); err != nil {
				return nil, fmt.Errorf("line %d: delta: %w", line, err)
			}
			s.Deltas = append(s.Deltas, d)
		case probe["step"] != nil:
			var st Step
			if err := strictUnmarshal(raw, &st); err != nil {
				return nil, fmt.Errorf("line %d: step: %w", line, err)
			}
			s.Steps = append(s.Steps, st)
		default:
			return nil, fmt.Errorf("line %d: neither a seed, a delta nor a step", line)
		}
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	if s.Name == "" {
		return nil, fmt.Errorf("no session header")
	}
	if s.Platform == "" {
		return nil, fmt.Errorf("session %s names no platform", s.Name)
	}
	sortDeltas(s.Deltas)
	return s, nil
}

func strictUnmarshal(data []byte, v any) error {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	return dec.Decode(v)
}

// LoadDir reads every *.jsonl fixture in dir, by name.
func LoadDir(dir string) ([]*Session, error) {
	names, err := filepath.Glob(filepath.Join(dir, "*.jsonl"))
	if err != nil {
		return nil, err
	}
	sort.Strings(names)
	out := make([]*Session, 0, len(names))
	for _, name := range names {
		data, err := os.ReadFile(name)
		if err != nil {
			return nil, err
		}
		s, err := Unmarshal(data)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", filepath.Base(name), err)
		}
		if want := strings.TrimSuffix(filepath.Base(name), ".jsonl"); s.Name != want {
			return nil, fmt.Errorf("%s: session %q, want %q", filepath.Base(name), s.Name, want)
		}
		out = append(out, s)
	}
	return out, nil
}

// RepoRoot returns the repository root above dir: the nearest directory whose go.mod declares module msime.
func RepoRoot(dir string) (string, error) {
	dir, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	for d := dir; ; d = filepath.Dir(d) {
		data, err := os.ReadFile(filepath.Join(d, "go.mod"))
		if err == nil {
			for l := range strings.SplitSeq(string(data), "\n") {
				if strings.TrimSpace(l) == "module msime" {
					return d, nil
				}
			}
		}
		if filepath.Dir(d) == d {
			return "", fmt.Errorf("no go.mod of module msime above %s", dir)
		}
	}
}

// CorpusDir is the corpus directory below the repository root.
const CorpusDir = "testdata/difftest/recorded"

// P2CorpusDir is the directory of the P2 corpus below the repository root: one directory per GOOS, each with the sessions <family>.<n>.jsonl and the manifests <family>.methods.json that core/internal/difftest/p2corpus writes.
const P2CorpusDir = "testdata/difftest/p2"

// ManifestSuffix ends the file name of a family's method manifest in a P2 corpus directory.
const ManifestSuffix = ".methods.json"

// Manifest is a family's <family>.methods.json: the methods its sessions cover on one GOOS.
type Manifest struct {
	Family  string   `json:"family"`
	GOOS    string   `json:"goos"`
	Methods []string `json:"methods"`
}

// LoadManifests reads every manifest in dir, by file name.
func LoadManifests(dir string) ([]Manifest, error) {
	names, err := filepath.Glob(filepath.Join(dir, "*"+ManifestSuffix))
	if err != nil {
		return nil, err
	}
	sort.Strings(names)
	out := make([]Manifest, 0, len(names))
	for _, name := range names {
		data, err := os.ReadFile(name)
		if err != nil {
			return nil, err
		}
		var m Manifest
		if err := strictUnmarshal(data, &m); err != nil {
			return nil, fmt.Errorf("%s: %w", filepath.Base(name), err)
		}
		if want := strings.TrimSuffix(filepath.Base(name), ManifestSuffix); m.Family != want {
			return nil, fmt.Errorf("%s: family %q, want %q", filepath.Base(name), m.Family, want)
		}
		out = append(out, m)
	}
	return out, nil
}

// LoadCorpus reads the sessions recorded on goos: those of testdata/difftest/recorded that name goos, then those of testdata/difftest/p2/<goos>, which must all name it. A missing P2 directory holds no sessions.
func LoadCorpus(repo, goos string) ([]*Session, error) {
	recorded, err := LoadDir(filepath.Join(repo, CorpusDir))
	if err != nil {
		return nil, err
	}
	var out []*Session
	for _, s := range recorded {
		if s.Platform == goos {
			out = append(out, s)
		}
	}
	p2, err := LoadDir(filepath.Join(repo, P2CorpusDir, goos))
	if err != nil {
		return nil, err
	}
	for _, s := range p2 {
		if s.Platform != goos {
			return nil, fmt.Errorf("%s/%s/%s.jsonl was recorded on %s", P2CorpusDir, goos, s.Name, s.Platform)
		}
	}
	return append(out, p2...), nil
}

// SessionMethods lists the methods a session calls, sorted: each step's method, and for a job.start the method the job runs.
func SessionMethods(s *Session) []string {
	seen := map[string]bool{}
	for _, st := range s.Steps {
		seen[st.Method] = true
		if st.Method == "job.start" {
			var p struct {
				Method string `json:"method"`
			}
			if json.Unmarshal(st.Params, &p) == nil && p.Method != "" {
				seen[p.Method] = true
			}
		}
	}
	out := make([]string, 0, len(seen))
	for m := range seen {
		out = append(out, m)
	}
	sort.Strings(out)
	return out
}
