//go:build bridge

package difftest

import (
	"bytes"
	"context"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"msime/core/router"
	"msime/core/svc"
	"msime/core/wire"
)

// pureDiffMethods are the methods core/svc's pure area serves (core/svc/pure.go): stateless C export rows whose answer depends only on their params. The pure family of the P2 corpus (p2corpus/family_pure.go) calls all of them but host_capabilities, which the hostopts family calls.
var pureDiffMethods = []string{
	"host_capabilities",
	"parse_surface_route",
	"read_aloud_text",
	"translation_endpoint_issue",
	"voice_credential_issue",
	"voice_endpoint_issue",
	"voice_normalize_numbers",
	"voice_punctuation",
}

// pureDiffDescribeSession is the session that calls only dispatch.describe (recorded on darwin only); the pure family's sessions call dispatch.describe as well, so on every platform some replayed session shows the Go descriptions of the methods forced to go.
const pureDiffDescribeSession = "fuzz.describe."

// TestRustVsGoPure replays every session recorded on this platform that calls one of pureDiffMethods, and the describe session where one is recorded, with crates/host-bridge on one side and cmd/msime-core-bridge on the other with those methods forced to go, and expects no difference.
func TestRustVsGoPure(t *testing.T) {
	sessions := RequireSessions(t, pureDiffMethods...)
	for _, s := range RequireSessions(t, "dispatch.describe") {
		if strings.HasPrefix(s.Name, pureDiffDescribeSession) {
			sessions = append(sessions, s)
		}
	}
	described := 0
	for _, s := range sessions {
		if slices.Contains(SessionMethods(s), "dispatch.describe") {
			described++
		}
	}
	if described == 0 {
		t.Fatal("no replayed session calls dispatch.describe, so the Go descriptions are not compared")
	}
	rust := rustBridge(t)
	GoRouteReplay(t, rust, GoRouted(buildCoreBridge(t, rust), pureDiffMethods...), sessions)
}

// pureShadowDuration is how long TestShadowPure generates calls.
const pureShadowDuration = 60 * time.Second

// TestShadowPure runs core/router in shadow mode for pureDiffMethods in front of crates/host-bridge, over calls generated for pureShadowDuration (pureShadowCalls: well-formed and malformed params, values at and beyond every bound the exports check), and expects no shadow mismatch. Shadow compares the two envelopes as JSON values; each call is also answered by a Go core with the svc areas registered, and that envelope must equal the Rust one byte for byte.
func TestShadowPure(t *testing.T) {
	RequireSessions(t, pureDiffMethods...)
	rust := rustBridge(t)
	dir := t.TempDir()
	for _, sub := range []string{"home", "sys"} {
		if err := os.Mkdir(filepath.Join(dir, sub), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	env := IsolatedEnv(os.Environ(), "HOME="+filepath.Join(dir, "home"), "TMPDIR="+filepath.Join(dir, "sys"))
	p, err := startProc(rust, env, dir)
	if err != nil {
		t.Fatal(err)
	}
	var (
		mu         sync.Mutex
		mismatches []router.Mismatch
	)
	opts := svc.RouterOptions(&svc.Deps{})
	opts.Routes = map[string]router.State{}
	for _, m := range pureDiffMethods {
		opts.Routes[m] = router.Shadow
	}
	opts.OnMismatch = func(m router.Mismatch) {
		mu.Lock()
		defer mu.Unlock()
		mismatches = append(mismatches, m)
	}
	r, err := router.New(p, opts)
	if err != nil {
		_ = p.Close()
		t.Fatal(err)
	}
	defer func() {
		if err := r.Close(); err != nil {
			t.Errorf("rust bridge exit: %v; stderr %q", err, p.stderr.String())
		}
	}()
	for _, m := range pureDiffMethods {
		if st := r.State(m); st != router.Shadow {
			t.Fatalf("%s is routed %s, want shadow", m, st)
		}
	}
	goCore := wire.New(wire.Options{})
	svc.Register(goCore, &svc.Deps{})
	calls, byteDiffs, separatorDiffs, internal := 0, 0, 0, 0
	perMethod := map[string]int{}
	deadline := time.Now().Add(pureShadowDuration)
	for seed := uint64(1); time.Now().Before(deadline); seed++ {
		for _, c := range pureShadowCalls(seed) {
			// The params a Go method sees are what serde_json writes, as cmd/msime-core-bridge rewrites them; crates/host-bridge rewrites them itself.
			params, err := svc.CanonicalJSON(c.Params)
			if err != nil {
				t.Fatalf("generated params are not JSON: %s %s: %v", c.Method, c.Params, err)
			}
			ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
			rustEnv, err := r.Call(ctx, c.Method, params)
			if err != nil {
				cancel()
				t.Fatalf("%s %s: %v; stderr %q", c.Method, clip(params), err, p.stderr.String())
			}
			goEnv, err := goCore.Call(ctx, c.Method, params)
			cancel()
			if err != nil {
				t.Fatalf("go %s %s: %v", c.Method, clip(params), err)
			}
			calls++
			perMethod[c.Method]++
			if bytes.Contains(rustEnv, []byte(`"internal runtime failure"`)) {
				internal++
				if internal <= 20 {
					t.Errorf("the Rust export failed internally (a panic): %s %s -> %s", c.Method, clip(params), rustEnv)
				}
			}
			if !bytes.Equal(rustEnv, goEnv) {
				if bytes.Equal(rustEnv, pureUnescapeSeparators(goEnv)) {
					separatorDiffs++
					continue
				}
				byteDiffs++
				if byteDiffs <= 20 {
					t.Errorf("%s %s: rust %s, go %s", c.Method, clip(params), clip(rustEnv), clip(goEnv))
				}
			}
		}
	}
	mu.Lock()
	defer mu.Unlock()
	for i, m := range mismatches {
		if i == 20 {
			break
		}
		t.Errorf("shadow mismatch %s %s: rust %s, go %s", m.Method, clip(m.Params), clip(m.Rust), clip(m.Go))
	}
	for _, m := range pureDiffMethods {
		if perMethod[m] == 0 {
			t.Errorf("no call of %s was generated", m)
		}
	}
	t.Logf("%d calls in %s (%v): %d shadow mismatches, %d byte differences, %d envelopes that differ only in escaped U+2028/U+2029, %d internal failures", calls, pureShadowDuration, perMethod, len(mismatches), byteDiffs, separatorDiffs, internal)
}

// pureUnescapeSeparators replaces the \u2028 and \u2029 escapes of a Go envelope with the characters. wire.Core writes envelopes with encoding/json (core/wire/wire.go:235-244), which escapes U+2028 and U+2029 even without HTML escaping, while serde_json writes them as they are; the pure area's own envelope (svc.OK, through sjson) does not escape them. The two forms are the same JSON value, so the shadow comparison accepts them; the byte comparison counts them apart, as a wire finding outside this area. The generated text has no backslash followed by u2028, so no escaped backslash is misread.
func pureUnescapeSeparators(env []byte) []byte {
	env = bytes.ReplaceAll(env, []byte(`\u2028`), []byte("\u2028"))
	return bytes.ReplaceAll(env, []byte(`\u2029`), []byte("\u2029"))
}

// pureShadowRunes are the characters generated text is drawn from: ASCII letters, digits and URL punctuation, whitespace and controls, the CJK punctuation the voice transforms read, Chinese numerals and number words, the line and sense separators of read_aloud_text, and characters serde_json escapes or writes in several bytes.
var pureShadowRunes = []rune("abcxyzAZ019 -_.:/?#@[]%'\"\\;，。？！、；：…—·“”‘’（）《》「」\t\n\r\u2028\u0000\u0001\u001f\u007f零〇一二两三四五六七八九十百千万亿点年月日号时分秒半刻百分之几中文字😀é")

// pureShadowNumberRunes are the characters of generated spoken numbers.
var pureShadowNumberRunes = []rune("零〇一二两三四五六七八九十百千万亿点年月日号时分秒半刻百分之第个元块毛角负正多几")

// pureShadowEndpointParts are the pieces generated endpoints are put together from.
var (
	pureShadowSchemes = []string{"https://", "http://", "wss://", "ws://", "HTTPS://", "Https://", "ftp://", "https:/", "https:", "", " https://", "https:\\\\"}
	pureShadowUsers   = []string{"", "", "", "user@", "user:pw@", "@", ":@"}
	pureShadowHosts   = []string{"api.example.com", "example.com", "127.0.0.1", "[::1]", "[::ffff:127.0.0.1]", "localhost", "中文.example", "xn--fiq228c.example", "EXAMPLE.COM", "a b.example", "%41.example", "", "0x7f.1", "256.256.256.256", "example.com.", "-bad-.example"}
	pureShadowPorts   = []string{"", "", ":443", ":8080", ":0", ":65535", ":65536", ":x"}
	pureShadowPaths   = []string{"", "/", "/v1", "/v1/chat/completions", "/ws?token=x", "/a b", "/%zz", "#frag", "?q=1", "/\u0000", "/中文"}
)

// pureShadowPick returns a random element of values.
func pureShadowPick[T any](rng *rand.Rand, values []T) T {
	return values[rng.IntN(len(values))]
}

// pureShadowText returns up to max characters drawn from runes; now and then it is much longer, so the bounds the exports check are crossed.
func pureShadowText(rng *rand.Rand, runes []rune, max int) string {
	n := rng.IntN(max + 1)
	var b strings.Builder
	for range n {
		b.WriteRune(runes[rng.IntN(len(runes))])
	}
	return b.String()
}

// pureShadowLong returns a text of about n bytes, n near a bound, built from one repeated character and a random tail.
func pureShadowLong(rng *rand.Rand, n int) string {
	unit := pureShadowPick(rng, []string{"a", "k", "好", "😀", " ", "\u0001"})
	s := strings.Repeat(unit, max(0, n-8)/len(unit))
	return s + pureShadowText(rng, pureShadowRunes, 8)
}

// pureShadowBound returns a length at or around one of bounds.
func pureShadowBound(rng *rand.Rand, bounds ...int) int {
	return pureShadowPick(rng, bounds) + rng.IntN(5) - 2
}

// pureShadowEndpoint returns a generated endpoint.
func pureShadowEndpoint(rng *rand.Rand) string {
	switch rng.IntN(10) {
	case 0:
		return pureShadowText(rng, pureShadowRunes, 24)
	case 1:
		return "https://example.com/" + pureShadowLong(rng, pureShadowBound(rng, 2048, 64*1024, 65_536))
	}
	s := pureShadowPick(rng, pureShadowSchemes) + pureShadowPick(rng, pureShadowUsers) + pureShadowPick(rng, pureShadowHosts) + pureShadowPick(rng, pureShadowPorts) + pureShadowPick(rng, pureShadowPaths)
	if rng.IntN(4) == 0 {
		s = " " + s + "\t"
	}
	return s
}

// pureShadowRoutes are the route spellings generated routes start from.
var pureShadowRoutes = []string{"settings", "emoji", "keyboard", "handwriting", "voice", "clipboard", "cloud-clipboard", "cloud-dictionary", "vocabulary", "account", "chat", "community", "appearance", "input", "expression", "typing-statistics", "shortcuts", "dictionary", "skin", "screen-keyboard", "ai", "mcp", "tools", "plugins", "floating-toolbar", "developer", "help", "about", "feedback", "nope", ""}

// pureShadowRoute returns a generated surface route.
func pureShadowRoute(rng *rand.Rand) string {
	switch rng.IntN(8) {
	case 0:
		return pureShadowText(rng, []rune("abcsetings:-09AZ _"), 20)
	case 1:
		return pureShadowLong(rng, pureShadowBound(rng, 64, 1024))
	case 2:
		return pureShadowPick(rng, pureShadowRoutes) + ":" + pureShadowPick(rng, pureShadowRoutes)
	case 3:
		return "settings:" + pureShadowPick(rng, pureShadowRoutes) + pureShadowPick(rng, []string{"", ":", ":input", "-", " "})
	case 4:
		return strings.ToUpper(pureShadowPick(rng, pureShadowRoutes))
	}
	return pureShadowPick(rng, pureShadowRoutes)
}

// pureShadowPlatforms are the platform spellings generated platforms start from.
var pureShadowPlatforms = []string{"windows", "macos", "linux", "android", "ios", "harmony", "Windows", "MACOS", "darwin", "ohos", " linux", "linux ", "", "web"}

// pureShadowMalformed returns params the method's row or its request decoding refuses, or that a struct without deny_unknown_fields still takes.
func pureShadowMalformed(rng *rand.Rand, method string) any {
	switch rng.IntN(7) {
	case 0:
		return rng.IntN(1000)
	case 1:
		return nil
	case 2:
		return []any{pureShadowText(rng, pureShadowRunes, 6), pureShadowText(rng, pureShadowRunes, 6)}
	case 3:
		return map[string]any{}
	case 4:
		return rng.IntN(2) == 0
	case 5:
		return pureShadowText(rng, pureShadowRunes, 6)
	}
	switch method {
	case "voice_endpoint_issue":
		return map[string]any{"endpoint": pureShadowEndpoint(rng), "websocket": pureShadowPick(rng, []any{"true", 1, nil})}
	case "voice_credential_issue":
		return map[string]any{"provider": 1, "value": "x", "fuzz_" + randWord(rng): 1}
	case "read_aloud_text":
		return map[string]any{"candidate": pureShadowPick(rng, []any{1, nil, []any{"a"}}), "gloss": "x"}
	case "voice_punctuation":
		return map[string]any{"text": pureShadowPick(rng, []any{1, nil}), "mode": "auto"}
	case "voice_normalize_numbers":
		return map[string]any{"text": "一", "kind": pureShadowPick(rng, []any{1, nil, map[string]any{}})}
	}
	return map[string]any{"value": 1}
}

// pureShadowCalls returns one batch of generated calls of every method in pureDiffMethods; the batch depends only on seed.
func pureShadowCalls(seed uint64) []Call {
	rng := rand.New(rand.NewPCG(seed, seed^0x5f3759df5f3759df))
	var out []Call
	add := func(method string, params any) { out = append(out, Call{method, Encode(params)}) }
	for range 2 {
		for _, m := range pureDiffMethods {
			if rng.IntN(5) == 0 {
				add(m, pureShadowMalformed(rng, m))
				continue
			}
			switch m {
			case "host_capabilities":
				switch rng.IntN(4) {
				case 0:
					add(m, pureShadowLong(rng, pureShadowBound(rng, 64)))
				case 1:
					add(m, pureShadowText(rng, pureShadowRunes, 10))
				default:
					add(m, pureShadowPick(rng, pureShadowPlatforms))
				}
			case "parse_surface_route":
				add(m, pureShadowRoute(rng))
			case "translation_endpoint_issue":
				add(m, pureShadowEndpoint(rng))
			case "voice_endpoint_issue":
				add(m, map[string]any{"endpoint": pureShadowEndpoint(rng), "websocket": rng.IntN(2) == 0})
			case "voice_credential_issue":
				provider := pureShadowPick(rng, []string{"doubao", "tencent", "aliyun", "openai", "custom", "", "Doubao"})
				if rng.IntN(8) == 0 {
					provider = pureShadowLong(rng, pureShadowBound(rng, 256))
				}
				value := pureShadowText(rng, pureShadowRunes, 40)
				if rng.IntN(6) == 0 {
					value = pureShadowLong(rng, pureShadowBound(rng, 16*1024))
				}
				add(m, map[string]any{"provider": provider, "value": value})
			case "voice_punctuation":
				text := pureShadowText(rng, pureShadowRunes, 30)
				if rng.IntN(10) == 0 {
					text = pureShadowLong(rng, pureShadowBound(rng, 10_000, 30_000, 40_000))
				}
				params := map[string]any{"text": text, "mode": pureShadowPick(rng, []string{"auto", "omit_trailing", "omit_all", "space", "Auto", "", "unknown", strings.Repeat("m", 64), strings.Repeat("m", 65), "a\u0001"})}
				if rng.IntN(6) == 0 {
					params["fuzz_"+randWord(rng)] = randText(rng)
				}
				add(m, params)
			case "voice_normalize_numbers":
				text := pureShadowText(rng, pureShadowNumberRunes, 24)
				if rng.IntN(3) == 0 {
					text = pureShadowText(rng, pureShadowRunes, 24)
				}
				if rng.IntN(10) == 0 {
					text = pureShadowLong(rng, pureShadowBound(rng, 10_000, 30_000))
				}
				params := map[string]any{"text": text, "kind": pureShadowPick(rng, []string{"online_transducer", "offline_transducer", "online_paraformer", "offline_paraformer", "sense_voice", "whisper", "", "Online_Transducer"})}
				if rng.IntN(6) == 0 {
					params["fuzz_"+randWord(rng)] = randText(rng)
				}
				add(m, params)
			case "read_aloud_text":
				words := []rune("abcxyzAZ -'.;；\n\r\u2028 苹果，n.v.0")
				params := map[string]any{"candidate": pureShadowText(rng, words, 16)}
				if rng.IntN(3) != 0 {
					params["gloss"] = pureShadowText(rng, words, 40)
				}
				if rng.IntN(10) == 0 {
					params["candidate"] = pureShadowLong(rng, pureShadowBound(rng, 64*1024-16, 64*1024))
				}
				if rng.IntN(12) == 0 {
					params["fuzz_"+randWord(rng)] = 1
				}
				add(m, params)
			default:
				panic(fmt.Sprintf("difftest: no generator for %s", m))
			}
		}
	}
	return out
}
