package difftest

import (
	"bytes"
	"encoding/json"
	"fmt"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// The normalisation rules, applied to envelopes, event data and the JSON files of a state root. They remove what differs between two correct runs and nothing else:
//
//   - paths: a backend's state roots become their placeholders ({{home}}, {{tmp:N}}, {{repo}}), in strings and object keys, whether the core reports a root as it was given or with symbolic links resolved (macOS temporary directories live under /private);
//   - ids: numbers under the keys job, call and watch, and the job-<id> request ids the dispatcher fills in, become ordinals in order of first appearance ({{job:1}}, ...), as do UUIDs anywhere in a string, hyphenated or in the 32-digit simple form of the vocabulary's user-<uuid> word books ({{uuid:1}}, ...), the my-<8 hex digits> ids the plugin editor draws (my-{{plugin:1}}) and the random clear generation of the typing statistics (a number under generation, {{generation:1}});
//   - revisions: numbers under revision keys become ordinals too ({{revision:N}}), so two runs that write the same sequence of revisions match even when one restarted its count from the clock after a corrupt file;
//   - timestamps: numbers under time keys become {{ts}}, integers in the range of Unix seconds or milliseconds since 2001 become {{epoch}}, RFC 3339 date-times become {{time}} and the YYYYMMDD-HHMMSS stamps of backup names become {{stamp}}.
//
// One Normalizer serves one backend for one session, so its ordinals are consistent across the session's envelopes, events and files. Objects are visited in key order, so ordinals depend only on the data.
type Normalizer struct {
	paths []pathPair
	ords  map[string]*ordinals
}

type pathPair struct {
	abs, placeholder string
}

var (
	uuidRe     = regexp.MustCompile(`(?i)\b[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}\b`)
	dateTimeRe = regexp.MustCompile(`\b\d{4}-\d{2}-\d{2}[T ]\d{2}:\d{2}(?::\d{2}(?:\.\d+)?)?(?:Z|[+-]\d{2}:?\d{2})?`)
	stampRe    = regexp.MustCompile(`\b\d{8}-\d{6}\b`)
	jobIDRe    = regexp.MustCompile(`\bjob-(\d+)\b`)
	simpleRe   = regexp.MustCompile(`(?i)\b[0-9a-f]{32}\b`)
	pluginIDRe = regexp.MustCompile(`\bmy-[0-9a-f]{8}\b`)
	timeKeyRe  = regexp.MustCompile(`(?i)(?:^|_)(?:at|time|times|timestamp|ts|mtime|ctime|modified|created|updated|expires|expiry|since|until|elapsed|duration|latency|took)(?:_ms|_secs|_seconds|_ns|_us)?$`)
)

// idKeys are the members whose numbers are run-time ids.
var idKeys = map[string]string{"job": "job", "call": "call", "watch": "watch", "generation": "generation"}

// revisionKeys are the members whose numbers are revisions.
var revisionKeys = map[string]bool{"revision": true, "expected_revision": true, "base_revision": true, "current_revision": true, "latest_revision": true}

// NewNormalizer returns a normaliser that turns each absolute root of roots into its placeholder.
func NewNormalizer(roots map[string]string) *Normalizer {
	return &Normalizer{paths: pathPairs(roots), ords: map[string]*ordinals{}}
}

// pathPairs lists each root as given and with symbolic links resolved, longest first.
func pathPairs(roots map[string]string) []pathPair {
	seen := map[string]bool{}
	var out []pathPair
	add := func(abs, ph string) {
		if abs == "" || seen[abs] {
			return
		}
		seen[abs] = true
		out = append(out, pathPair{abs, ph})
	}
	for abs, ph := range roots {
		add(abs, ph)
		if resolved, err := filepath.EvalSymlinks(abs); err == nil {
			add(resolved, ph)
		}
		// A root that does not exist yet resolves through its nearest existing parent.
		if alt, ok := resolveMissing(abs); ok {
			add(alt, ph)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if len(out[i].abs) != len(out[j].abs) {
			return len(out[i].abs) > len(out[j].abs)
		}
		return out[i].abs < out[j].abs
	})
	return out
}

// resolveMissing resolves the symbolic links of the longest existing prefix of p and appends the rest.
func resolveMissing(p string) (string, bool) {
	rest := ""
	for d := p; ; d = filepath.Dir(d) {
		if resolved, err := filepath.EvalSymlinks(d); err == nil {
			if resolved == d {
				return "", false
			}
			return resolved + rest, true
		}
		if filepath.Dir(d) == d {
			return "", false
		}
		rest = string(filepath.Separator) + filepath.Base(d) + rest
	}
}

// substitutePaths replaces every occurrence of a root in s by its placeholder, where the occurrence ends the string or is followed by a character that cannot continue a file name.
func substitutePaths(s string, pairs []pathPair) string {
	for _, p := range pairs {
		if !strings.Contains(s, p.abs) {
			continue
		}
		var b strings.Builder
		rest := s
		for {
			i := strings.Index(rest, p.abs)
			if i < 0 {
				b.WriteString(rest)
				break
			}
			end := i + len(p.abs)
			if end < len(rest) && continuesName(rest[end]) {
				b.WriteString(rest[:end])
				rest = rest[end:]
				continue
			}
			b.WriteString(rest[:i])
			b.WriteString(p.placeholder)
			rest = rest[end:]
		}
		s = b.String()
	}
	return s
}

func continuesName(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '.' || c == '_' || c == '-' || c >= 0x80
}

// ordinals numbers the values of one class in order of first appearance.
type ordinals struct {
	index map[string]int
	raw   []string // by ordinal - 1, as first seen
}

func (n *Normalizer) ordinal(class, raw string) string {
	return n.ordinalKey(class, raw, raw)
}

// ordinalKey numbers raw under key, which may fold spellings of one value together.
func (n *Normalizer) ordinalKey(class, key, raw string) string {
	o := n.ords[class]
	if o == nil {
		o = &ordinals{index: map[string]int{}}
		n.ords[class] = o
	}
	k, ok := o.index[key]
	if !ok {
		o.raw = append(o.raw, raw)
		k = len(o.raw)
		o.index[key] = k
	}
	return fmt.Sprintf("{{%s:%d}}", class, k)
}

// Raw returns the value the kth ordinal of class stands for, as first seen.
func (n *Normalizer) Raw(class string, k int) (string, bool) {
	o := n.ords[class]
	if o == nil || k < 1 || k > len(o.raw) {
		return "", false
	}
	return o.raw[k-1], true
}

// randomIDs are the rules for ids a backend draws at random, which a later call may send back: the replay maps them between the recording and each backend (KnownIDs, Raw).
func (n *Normalizer) randomIDs(s string, known bool) string {
	repl := func(re *regexp.Regexp, class, prefix string, key func(string) string) {
		s = re.ReplaceAllStringFunc(s, func(m string) string {
			raw := m[len(prefix):]
			if known {
				o := n.ords[class]
				if o == nil {
					return m
				}
				if _, ok := o.index[key(raw)]; !ok {
					return m
				}
			}
			return prefix + n.ordinalKey(class, key(raw), raw)
		})
	}
	repl(uuidRe, "uuid", "", strings.ToLower)
	repl(simpleRe, "uuid", "", strings.ToLower)
	repl(pluginIDRe, "plugin", "my-", func(x string) string { return x })
	return s
}

// KnownIDs replaces the random ids in s that the normaliser has already numbered by their placeholders, leaving any other id as it is: params refer by placeholder only to ids a backend issued earlier in the session.
func (n *Normalizer) KnownIDs(s string) string { return n.randomIDs(s, true) }

// Text replaces the roots and the random ids in s by their placeholders and leaves everything else, timestamps included, as it is: what a byte comparison sees.
func (n *Normalizer) Text(s string) string { return n.randomIDs(substitutePaths(s, n.paths), false) }

// String normalises a string value.
func (n *Normalizer) String(s string) string {
	s = substitutePaths(s, n.paths)
	s = n.randomIDs(s, false)
	s = dateTimeRe.ReplaceAllString(s, "{{time}}")
	s = stampRe.ReplaceAllString(s, "{{stamp}}")
	s = jobIDRe.ReplaceAllStringFunc(s, func(m string) string { return "job-" + n.ordinal("job", m[len("job-"):]) })
	return s
}

// JSON decodes and normalises a JSON document.
func (n *Normalizer) JSON(data []byte) (any, error) {
	v, err := decodeJSON(data)
	if err != nil {
		return nil, err
	}
	return n.Value("", v), nil
}

func decodeJSON(data []byte) (any, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return nil, err
	}
	if _, err := dec.Token(); err == nil {
		return nil, fmt.Errorf("trailing data after the document")
	}
	return v, nil
}

// Value normalises a decoded value found under key ("" at the top or in an array).
func (n *Normalizer) Value(key string, v any) any {
	switch x := v.(type) {
	case map[string]any:
		keys := make([]string, 0, len(x))
		for k := range x {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		out := make(map[string]any, len(x))
		for _, k := range keys {
			out[n.String(k)] = n.Value(k, x[k])
		}
		return out
	case []any:
		out := make([]any, len(x))
		for i, e := range x {
			out[i] = n.Value(key, e)
		}
		return out
	case string:
		return n.String(x)
	case json.Number:
		return n.number(key, x)
	}
	return v
}

func (n *Normalizer) number(key string, x json.Number) any {
	if class, ok := idKeys[key]; ok {
		return n.ordinal(class, x.String())
	}
	if revisionKeys[key] {
		return n.ordinal("revision", x.String())
	}
	if timeKeyRe.MatchString(key) {
		return "{{ts}}"
	}
	if i, err := strconv.ParseInt(x.String(), 10, 64); err == nil {
		if i >= 1e9 && i < 1e10 || i >= 1e12 && i < 1e13 {
			return "{{epoch}}"
		}
	}
	return x
}

// Encode writes a normalised value as compact JSON with object keys in order and no HTML escaping.
func Encode(v any) []byte {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		panic(err)
	}
	return bytes.TrimSuffix(b.Bytes(), []byte("\n"))
}
