package difftest

import (
	"bufio"
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"
)

// The raw session format cmd/msime-core-bridge writes in recorder mode (its record.go documents it).
type rawLine struct {
	Kind string `json:"kind"`

	// header: Start is when the session began, which orders the sessions of one test
	Start  int64             `json:"start"`
	Tmpdir []string          `json:"tmpdir"`
	Home   string            `json:"home"`
	Env    map[string]string `json:"env"`

	// seed and delta
	Root  string        `json:"root"`
	Files []rawSeedFile `json:"files"`
	Error string        `json:"error"`
	// delta
	Removed []string `json:"removed"`

	// call
	Seq      uint64          `json:"seq"`
	Method   string          `json:"method"`
	Params   json.RawMessage `json:"params"`
	Envelope json.RawMessage `json:"envelope"`
}

type rawSeedFile struct {
	Path string `json:"path"`
	Mode uint32 `json:"mode"`
	Dir  bool   `json:"dir"`
	Data string `json:"data"`
}

// RawSession is a raw session file, read.
type RawSession struct {
	Start  int64
	Tmpdir []string
	Home   string
	Env    map[string]string
	Seeds  []rawLine
	Deltas []rawLine // by seq, then as written
	Calls  []rawLine // by seq
}

// ReadRaw reads a raw session file.
func ReadRaw(data []byte) (*RawSession, error) {
	sc := bufio.NewScanner(bytes.NewReader(data))
	sc.Buffer(make([]byte, 64<<10), 512<<20)
	r := &RawSession{}
	header := false
	for n := 1; sc.Scan(); n++ {
		var l rawLine
		if err := json.Unmarshal(sc.Bytes(), &l); err != nil {
			return nil, fmt.Errorf("line %d: %w", n, err)
		}
		switch l.Kind {
		case "header":
			if header {
				return nil, fmt.Errorf("line %d: a second header", n)
			}
			header = true
			r.Start, r.Tmpdir, r.Home, r.Env = l.Start, l.Tmpdir, l.Home, l.Env
		case "seed":
			if l.Error != "" {
				return nil, fmt.Errorf("seed of %s: %s", l.Root, l.Error)
			}
			r.Seeds = append(r.Seeds, l)
		case "delta":
			if l.Error != "" {
				return nil, fmt.Errorf("delta of %s before call %d: %s", l.Root, l.Seq, l.Error)
			}
			r.Deltas = append(r.Deltas, l)
		case "call":
			r.Calls = append(r.Calls, l)
		default:
			return nil, fmt.Errorf("line %d: unknown kind %q", n, l.Kind)
		}
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	if !header {
		return nil, fmt.Errorf("no header")
	}
	sort.Slice(r.Calls, func(i, j int) bool { return r.Calls[i].Seq < r.Calls[j].Seq })
	sort.SliceStable(r.Deltas, func(i, j int) bool { return r.Deltas[i].Seq < r.Deltas[j].Seq })
	return r, nil
}

// ConvertOptions are the machine's paths a conversion replaces or refuses.
type ConvertOptions struct {
	// Repo is the repository root, written as {{repo}}.
	Repo string
	// Forbidden are paths no fixture may contain once the roots and the repository are replaced, such as the user's real home directory.
	Forbidden []string
	// Platform is the GOOS the session was recorded on, which the fixture names.
	Platform string
}

// Convert turns a raw session into a fixture named name: it drops the events.poll calls (their answers depend on timing; the replay reads events on its own) and the job.result calls answered dispatch_job_pending (likewise), numbers the remaining calls as steps, replaces paths and run-time ids by placeholders and normalises the recorded envelopes. A random id (normalize.go) in params that an earlier envelope of the session issued becomes that envelope's placeholder for it, {{uuid:N}} or my-{{plugin:N}}.
func Convert(name string, r *RawSession, o ConvertOptions) (*Session, error) {
	c := converter{raw: r, roots: map[string]string{}}
	c.findRoots()
	pairs := c.pairs()
	if o.Repo != "" {
		pairs = append(pairs, pathPairs(map[string]string{o.Repo: "{{repo}}"})...)
		sort.SliceStable(pairs, func(i, j int) bool { return len(pairs[i].abs) > len(pairs[j].abs) })
	}
	sub := func(s string) string { return substitutePaths(s, pairs) }
	check := func(where, s string) error {
		for _, f := range o.Forbidden {
			if f != "" && strings.Contains(s, f) {
				return fmt.Errorf("%s names %s, which a fixture must not contain", where, f)
			}
		}
		return nil
	}

	if o.Platform == "" {
		return nil, fmt.Errorf("no platform to record %s for", name)
	}
	s := &Session{Name: name, Platform: o.Platform, Env: map[string]string{}}
	for k, v := range r.Env {
		s.Env[k] = sub(v)
		if err := check("env "+k, s.Env[k]); err != nil {
			return nil, err
		}
	}

	// Seeds, by root placeholder and path, so the order does not depend on when the session named each root.
	seedFile := func(kind, root string, f rawSeedFile) (Seed, error) {
		p := root
		if f.Path != "." {
			p += "/" + f.Path
		}
		sd := Seed{Path: sub(p), Mode: fmt.Sprintf("%04o", f.Mode), Dir: f.Dir}
		if !f.Dir {
			data, err := base64.StdEncoding.DecodeString(f.Data)
			if err != nil {
				return Seed{}, fmt.Errorf("%s %s: %w", kind, p, err)
			}
			if utf8.Valid(data) {
				text := sub(string(data))
				if err := check(kind+" "+sd.Path, text); err != nil {
					return Seed{}, err
				}
				sd.Text = &text
			} else {
				sd.B64 = f.Data
			}
		}
		return sd, nil
	}
	for _, seed := range r.Seeds {
		ph := sub(seed.Root)
		if ph == seed.Root {
			return nil, fmt.Errorf("seed root %s is not a known root", seed.Root)
		}
		for _, f := range seed.Files {
			sd, err := seedFile("seed", ph, f)
			if err != nil {
				return nil, err
			}
			s.Seeds = append(s.Seeds, sd)
		}
	}
	sort.Slice(s.Seeds, func(i, j int) bool { return s.Seeds[i].Path < s.Seeds[j].Path })

	// Run-time ids: host calls by the order the core issued them, jobs and watches by the call that created them.
	callOrd := c.hostCalls()
	kept := make([]rawLine, 0, len(r.Calls))
	for _, call := range r.Calls {
		if call.Method == "events.poll" || call.Method == "job.result" && envelopeCode(call.Envelope) == "dispatch_job_pending" {
			continue
		}
		kept = append(kept, call)
	}
	jobAt, watchAt := map[string]int{}, map[string]int{}
	for i, call := range kept {
		switch call.Method {
		case "job.start":
			if id, ok := okMember(call.Envelope, "job"); ok {
				jobAt[id] = i + 1
			}
		case "events.watch":
			if id, ok := okMember(call.Envelope, "watch"); ok {
				watchAt[id] = i + 1
			}
		}
	}

	n := NewNormalizer(nil)
	n.paths = pairs
	for i, call := range kept {
		// Ids an earlier envelope issued become the placeholders that envelope's normalisation gave them, so the replay can send each backend its own.
		params, err := c.params(call, func(s string) string { return n.KnownIDs(sub(s)) }, jobAt, watchAt, callOrd)
		if err != nil {
			return nil, fmt.Errorf("call %d %s: %w", call.Seq, call.Method, err)
		}
		if err := check(fmt.Sprintf("call %d params", call.Seq), string(params)); err != nil {
			return nil, err
		}
		env, err := n.JSON(call.Envelope)
		if err != nil {
			return nil, fmt.Errorf("call %d %s: envelope: %w", call.Seq, call.Method, err)
		}
		envBytes := Encode(env)
		if err := check(fmt.Sprintf("call %d envelope", call.Seq), string(envBytes)); err != nil {
			return nil, err
		}
		s.Steps = append(s.Steps, Step{Step: i + 1, Method: call.Method, Params: params, Envelope: envBytes})
	}

	// Deltas, each before the first kept step at or after the call it was taken before; what lands before one step is reduced to its net effect, so a file written twice between two steps, or a change seen before a dropped call rather than the step after it, makes the same fixture.
	net := map[int]map[string]Delta{}
	at := 0
	for _, d := range r.Deltas {
		for at < len(kept) && kept[at].Seq < d.Seq {
			at++
		}
		if at == len(kept) {
			// After the last call: nothing reads it.
			break
		}
		ph := sub(d.Root)
		if ph == d.Root {
			return nil, fmt.Errorf("delta root %s is not a known root", d.Root)
		}
		before := at + 1
		m := net[before]
		if m == nil {
			m = map[string]Delta{}
			net[before] = m
		}
		for _, rel := range d.Removed {
			p := ph
			if rel != "." {
				p += "/" + rel
			}
			p = sub(p)
			for k := range m {
				if strings.HasPrefix(k, p+"/") {
					delete(m, k)
				}
			}
			m[p] = Delta{Before: before, Path: p, Removed: true}
		}
		for _, f := range d.Files {
			sd, err := seedFile("delta", ph, f)
			if err != nil {
				return nil, err
			}
			m[sd.Path] = Delta{Before: before, Path: sd.Path, Mode: sd.Mode, Dir: sd.Dir, Text: sd.Text, B64: sd.B64}
		}
	}
	for _, m := range net {
		for _, d := range m {
			s.Deltas = append(s.Deltas, d)
		}
	}
	sortDeltas(s.Deltas)
	return s, nil
}

type converter struct {
	raw   *RawSession
	roots map[string]string // root as named, in every form, -> placeholder
	order []string          // temporary roots by name below the temporary directory, in order of first appearance
}

// findRoots names the session's roots: HOME when it is outside the temporary directory, then every directory directly below the temporary directory, numbered in order of first appearance in the environment (by variable name), the seeds, then the calls' params and envelopes.
func (c *converter) findRoots() {
	homeInTmp := false
	for _, t := range c.raw.Tmpdir {
		if strings.HasPrefix(c.raw.Home, t+"/") {
			homeInTmp = true
		}
	}
	if c.raw.Home != "" && !homeInTmp {
		c.roots[c.raw.Home] = "{{home}}"
		if resolved, ok := resolveMissing(c.raw.Home); ok {
			c.roots[resolved] = "{{home}}"
		}
	}
	index := map[string]int{}
	scan := func(text string) {
		for _, t := range c.raw.Tmpdir {
			prefix := t + "/"
			for rest := text; ; {
				i := strings.Index(rest, prefix)
				if i < 0 {
					break
				}
				tail := rest[i+len(prefix):]
				end := strings.IndexFunc(tail, func(r rune) bool { return r < 0x80 && !continuesName(byte(r)) })
				if end < 0 {
					end = len(tail)
				}
				if name := tail[:end]; name != "" {
					if _, ok := index[name]; !ok {
						index[name] = len(c.order)
						c.order = append(c.order, name)
					}
				}
				rest = tail[end:]
			}
		}
	}
	keys := make([]string, 0, len(c.raw.Env))
	for k := range c.raw.Env {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		scan(c.raw.Env[k])
	}
	for _, s := range c.raw.Seeds {
		scan(s.Root)
	}
	for _, call := range c.raw.Calls {
		scan(string(call.Params))
		scan(string(call.Envelope))
	}
	for _, t := range c.raw.Tmpdir {
		for name, i := range index {
			c.roots[t+"/"+name] = "{{tmp:" + strconv.Itoa(i) + "}}"
		}
	}
}

func (c *converter) pairs() []pathPair {
	out := make([]pathPair, 0, len(c.roots))
	for abs, ph := range c.roots {
		out = append(out, pathPair{abs, ph})
	}
	sort.Slice(out, func(i, j int) bool {
		if len(out[i].abs) != len(out[j].abs) {
			return len(out[i].abs) > len(out[j].abs)
		}
		return out[i].abs < out[j].abs
	})
	return out
}

// hostCalls numbers the host.call events the recorded polls returned, by sequence number: call id -> K.
func (c *converter) hostCalls() map[string]int {
	type hc struct {
		seq  uint64
		call string
	}
	seen := map[uint64]bool{}
	var calls []hc
	for _, call := range c.raw.Calls {
		if call.Method != "events.poll" {
			continue
		}
		var env struct {
			OK    bool `json:"ok"`
			Value struct {
				Events []struct {
					Seq  uint64 `json:"seq"`
					Type string `json:"type"`
					Data struct {
						Call json.Number `json:"call"`
					} `json:"data"`
				} `json:"events"`
			} `json:"value"`
		}
		if json.Unmarshal(call.Envelope, &env) != nil || !env.OK {
			continue
		}
		for _, e := range env.Value.Events {
			if e.Type == "host.call" && !seen[e.Seq] {
				seen[e.Seq] = true
				calls = append(calls, hc{e.Seq, e.Data.Call.String()})
			}
		}
	}
	sort.Slice(calls, func(i, j int) bool { return calls[i].seq < calls[j].seq })
	out := map[string]int{}
	for i, h := range calls {
		out[h.call] = i + 1
	}
	return out
}

// params rewrites a call's params for the fixture: paths become placeholders and the id an adapter method names becomes the placeholder of the call or event that issued it.
func (c *converter) params(call rawLine, sub func(string) string, jobAt, watchAt, callOrd map[string]int) (json.RawMessage, error) {
	v, err := decodeJSON(call.Params)
	if err != nil {
		return nil, err
	}
	v = mapStrings(v, sub)
	if m, ok := v.(map[string]any); ok {
		replace := func(key, prefix string, at map[string]int) {
			num, ok := m[key].(json.Number)
			if !ok {
				return
			}
			if i, ok := at[num.String()]; ok {
				m[key] = fmt.Sprintf("{{%s%d}}", prefix, i)
			}
		}
		switch call.Method {
		case "job.result", "job.cancel":
			replace("job", "job@", jobAt)
		case "events.unwatch":
			replace("watch", "watch@", watchAt)
		case "host.reply":
			replace("call", "call#", callOrd)
		}
	}
	return Encode(v), nil
}

// mapStrings applies f to every string and object key in v.
func mapStrings(v any, f func(string) string) any {
	switch x := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(x))
		for k, e := range x {
			out[f(k)] = mapStrings(e, f)
		}
		return out
	case []any:
		out := make([]any, len(x))
		for i, e := range x {
			out[i] = mapStrings(e, f)
		}
		return out
	case string:
		return f(x)
	}
	return v
}

// envelopeCode returns a failed envelope's error code, "" for any other.
func envelopeCode(env []byte) string {
	var e struct {
		OK    bool   `json:"ok"`
		Error string `json:"error"`
	}
	if json.Unmarshal(env, &e) != nil || e.OK {
		return ""
	}
	return e.Error
}

// okMember returns the number under key in an ok envelope's object value.
func okMember(env []byte, key string) (string, bool) {
	var e struct {
		OK    bool                       `json:"ok"`
		Value map[string]json.RawMessage `json:"value"`
	}
	if json.Unmarshal(env, &e) != nil || !e.OK {
		return "", false
	}
	var n json.Number
	if json.Unmarshal(e.Value[key], &n) != nil {
		return "", false
	}
	return n.String(), true
}

// RootDir is the directory a placeholder root maps to below a replay side's directory.
func RootDir(side, placeholder string) (string, bool) {
	switch {
	case placeholder == "{{home}}":
		return filepath.Join(side, "home"), true
	case strings.HasPrefix(placeholder, "{{tmp:") && strings.HasSuffix(placeholder, "}}"):
		n := strings.TrimSuffix(strings.TrimPrefix(placeholder, "{{tmp:"), "}}")
		if _, err := strconv.Atoi(n); err != nil {
			return "", false
		}
		return filepath.Join(side, "t"+n), true
	}
	return "", false
}
