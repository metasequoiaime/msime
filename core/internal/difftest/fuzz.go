package difftest

import (
	"context"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"sort"
	"strings"
	"time"
)

// Call is one generated call.
type Call struct {
	Method string
	Params json.RawMessage
}

// fuzzSkipPrefixes are the namespaces the generator leaves alone even with malformed params: the macOS and desktop host methods reach the user's session (Finder, System Settings, input sources, audio devices, file monitors), providers.* reach the network, and debug.* and the adapters are exercised by the recorded tests.
var fuzzSkipPrefixes = []string{"macos.", "desktop.", "providers.", "debug.", "events.", "job.", "host.", "dispatch."}

// fuzzSkip are single methods left alone for the same reasons: installing MCP configuration and listing capture devices touch the user's machine outside the state roots.
var fuzzSkip = map[string]bool{"mcp_install": true, "voice_capture_devices": true}

// describeMethod is one entry of dispatch.describe, as far as the generator reads it.
type describeMethod struct {
	Name  string `json:"name"`
	Shape string `json:"shape"`
	Args  []struct {
		Name string `json:"name"`
		Enc  string `json:"enc"`
	} `json:"args"`
}

// FuzzCalls derives calls from a dispatch.describe envelope that every backend must refuse before doing any work: params of the wrong JSON type for the method's shape and, for the exports the dispatcher's table decodes strictly (names without a dot), an unknown key, a missing key, an argument of the wrong type or out of range, with the other arguments well formed (random text, numbers and booleans from seed). A buf method whose single argument is JSON hands its params to the export unparsed, so it gets only a number and a boolean, which no request struct, list or enum the exports decode accepts. The output depends only on the description and seed.
func FuzzCalls(describe []byte, seed uint64) ([]Call, error) {
	var env struct {
		OK    bool `json:"ok"`
		Value struct {
			Methods []describeMethod `json:"methods"`
		} `json:"value"`
	}
	if err := json.Unmarshal(describe, &env); err != nil || !env.OK {
		return nil, fmt.Errorf("not a dispatch.describe envelope: %v %s", err, clip(describe))
	}
	methods := env.Value.Methods
	sort.Slice(methods, func(i, j int) bool { return methods[i].Name < methods[j].Name })
	rng := rand.New(rand.NewPCG(seed, seed^0x9e3779b97f4a7c15))
	var out []Call
	add := func(m string, v any) { out = append(out, Call{m, Encode(v)}) }
	for _, m := range methods {
		if skipFuzz(m.Name) {
			continue
		}
		switch m.Shape {
		case "void":
			add(m.Name, map[string]any{"fuzz": randText(rng)})
			add(m.Name, []any{})
			add(m.Name, rng.IntN(1000))
		case "buf":
			if len(m.Args) != 1 {
				return nil, fmt.Errorf("%s: buf with %d args", m.Name, len(m.Args))
			}
			if m.Args[0].Enc == "json" {
				add(m.Name, rng.IntN(1<<20))
				add(m.Name, rng.IntN(2) == 0)
				continue
			}
			for _, v := range wrongFor(m.Args[0].Enc, rng) {
				add(m.Name, v)
			}
		case "multi":
			add(m.Name, []any{randText(rng)})
			add(m.Name, randText(rng))
			if strings.Contains(m.Name, ".") {
				// Extension methods decode their params with serde on their own, and a struct without deny_unknown_fields would run with an unknown key: they only get params that are not an object.
				continue
			}
			valid := func() map[string]any {
				o := map[string]any{}
				for _, a := range m.Args {
					o[a.Name] = validFor(a.Enc, rng)
				}
				return o
			}
			unknown := valid()
			unknown["fuzz_"+randWord(rng)] = randText(rng)
			add(m.Name, unknown)
			for i, a := range m.Args {
				if a.Enc != "opt_text" {
					missing := valid()
					delete(missing, a.Name)
					add(m.Name, missing)
				}
				for _, w := range wrongFor(a.Enc, rng) {
					o := valid()
					o[m.Args[i].Name] = w
					add(m.Name, o)
				}
			}
		default:
			return nil, fmt.Errorf("%s: unknown shape %q", m.Name, m.Shape)
		}
	}
	return out, nil
}

func skipFuzz(name string) bool {
	if fuzzSkip[name] {
		return true
	}
	for _, p := range fuzzSkipPrefixes {
		if strings.HasPrefix(name, p) {
			return true
		}
	}
	return false
}

// validFor returns a well-formed value of an encoding. JSON arguments get an object: a JSON argument is never the one made wrong, and an object is what most of them take.
func validFor(enc string, rng *rand.Rand) any {
	switch enc {
	case "text", "opt_text":
		return randText(rng)
	case "u64":
		return rng.IntN(1 << 16)
	case "i32":
		return rng.IntN(1<<16) - 1<<15
	case "bool":
		return rng.IntN(2) == 0
	}
	return map[string]any{}
}

// wrongFor returns values the dispatcher refuses for an encoding; none for JSON, which accepts anything.
func wrongFor(enc string, rng *rand.Rand) []any {
	switch enc {
	case "text":
		return []any{rng.IntN(1000), nil, []any{randText(rng)}}
	case "opt_text":
		return []any{rng.IntN(1000), map[string]any{}}
	case "u64":
		return []any{randText(rng), -1 - rng.IntN(1000), json.Number("9007199254740992"), json.Number("1.5")}
	case "i32":
		return []any{randText(rng), json.Number("2147483648"), json.Number("-2147483649")}
	case "bool":
		return []any{rng.IntN(2), randText(rng)}
	}
	return nil
}

var fuzzRunes = []rune("abcxyz019 _-./\\\"'中文字符😀 \u0000é")

func randText(rng *rand.Rand) string {
	n := rng.IntN(12)
	r := make([]rune, n)
	for i := range r {
		r[i] = fuzzRunes[rng.IntN(len(fuzzRunes))]
	}
	return string(r)
}

func randWord(rng *rand.Rand) string {
	const letters = "abcdefghijklmnopqrstuvwxyz"
	b := make([]byte, 1+rng.IntN(8))
	for i := range b {
		b[i] = letters[rng.IntN(len(letters))]
	}
	return string(b)
}

// RunCalls starts backend b with env in dir, asks it for dispatch.describe, and sends the calls gen derives from the answer one at a time, each bounded by a minute. With b a cmd/msime-core-bridge in recorder mode it records a session of generated calls.
func RunCalls(b Backend, env []string, dir string, gen func(describe []byte) ([]Call, error)) (int, error) {
	p, err := startProc(b, env, dir)
	if err != nil {
		return 0, err
	}
	call := func(method string, params []byte) ([]byte, error) {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		return p.Call(ctx, method, params)
	}
	describe, err := call("dispatch.describe", nil)
	if err != nil {
		_ = p.Close()
		return 0, err
	}
	calls, err := gen(describe)
	if err != nil {
		_ = p.Close()
		return 0, err
	}
	for _, c := range calls {
		if _, err := call(c.Method, c.Params); err != nil {
			_ = p.Close()
			return 0, fmt.Errorf("%s %s: %w; stderr %q", c.Method, c.Params, err, p.stderr.String())
		}
	}
	if err := p.Close(); err != nil {
		return 0, fmt.Errorf("backend exit: %w; stderr %q", err, p.stderr.String())
	}
	return len(calls) + 1, nil
}
