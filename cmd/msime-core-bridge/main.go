// Command msime-core-bridge serves the stdio protocol of crates/host-bridge (msime-host-bridge) from the Go side, for the differential tests of design section 7.4 (core/internal/difftest): each line on stdin is a request, {"id":n,"method":"...","params":<json>}, and each line on stdout is its answer, {"id":n,"envelope":<envelope>}, written whole and in any order. Requests run on a pool of workers, so a long events.poll does not hold up other calls. End of input ends the process: calls already sent get up to two seconds to answer, and a waiting events.poll is abandoned at once, as the Rust bridge does.
//
// Calls go through core/router in front of a child crates/host-bridge: the router answers the methods routed go from the Go areas of core/svc and forwards the rest to the child, and answers events.poll from the Go core's ring, fed from the child's. Before it starts, the bridge initializes core/svc as crates/host-bridge initializes the settings host (crates/host-bridge/src/main.rs:73-103): on the desktop, for the platform it was built for, with MSIME_CLIENT_HOST_OPTIONS as the HostOptions document when that is set, and it exits with an error when that init fails. Params of a call that reaches a Go method are first rewritten as serde_json writes them, as crates/host-bridge rewrites every call's params (Value::to_string), so a Go method sees the bytes the Rust one sees in the other bridge. MSIME_CORE_ROUTE forces routes, as it does for every router. The child is the msime-host-bridge binary named by MSIME_CORE_BRIDGE_RUST (an absolute path); it inherits this process's environment.
//
// Recorder mode: when MSIME_CORE_BRIDGE_RECORD names a directory, the bridge forwards every call to the child directly, without the router, so a caller sees what the Rust bridge answers, and appends each exchange to a raw session file in that directory (record.go). Calls the caller sent together reach the child one at a time in a canonical order, so recording the same test twice gives the same session. At end of input the recorder first hands the child every call still waiting for its turn, so they are answered and recorded as the Rust bridge would have answered them, and only then ends the child's input. core/internal/difftest/record runs the settings app's bridge-tagged tests through it and turns the raw sessions into the corpus under testdata/difftest/recorded.
package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"sync"
	"sync/atomic"
	"time"

	"msime/core/base/sjson"
	"msime/core/netx"
	"msime/core/router"
	"msime/core/svc"
	"msime/core/wire"
)

// Environment variables the bridge reads.
const (
	EnvRust   = "MSIME_CORE_BRIDGE_RUST"
	EnvRecord = "MSIME_CORE_BRIDGE_RECORD"
	// EnvHostOptions names the HostOptions document svc is initialized with, as crates/host-bridge reads it.
	EnvHostOptions = "MSIME_CLIENT_HOST_OPTIONS"
)

// workers matches the Rust bridge's THREADS: more than the dispatcher's job workers, since a worker may sit in a 25 s events.poll.
const workers = 16

// exitGrace is how long calls still running at end of input may take to answer, the Rust bridge's EXIT_GRACE.
const exitGrace = 2 * time.Second

// caller is what answers the bridge's calls: the router, or the recorder in front of the child.
type caller interface {
	Call(ctx context.Context, method string, params []byte) ([]byte, error)
}

func main() {
	os.Exit(run(os.Stdin, os.Stdout, os.LookupEnv))
}

func run(stdin io.Reader, stdout io.Writer, lookupEnv func(string) (string, bool)) int {
	getenv := func(key string) string {
		v, _ := lookupEnv(key)
		return v
	}
	path := getenv(EnvRust)
	if path == "" || !filepath.IsAbs(path) {
		fmt.Fprintf(os.Stderr, "msime-core-bridge: %s must be the absolute path of msime-host-bridge\n", EnvRust)
		return 1
	}
	selectedEngine, err := engineOpen(lookupEnv)
	if err != nil {
		fmt.Fprintf(os.Stderr, "msime-core-bridge: engine: %v\n", err)
		return 1
	}
	rust, err := startChild(path)
	if err != nil {
		fmt.Fprintf(os.Stderr, "msime-core-bridge: %v\n", err)
		return 1
	}
	var (
		backend  caller
		endInput = func(int64) { rust.endInput() }
		finish   func() error
	)
	if dir := getenv(EnvRecord); dir != "" {
		rec, err := newRecorder(dir, rust, getenv)
		if err != nil {
			_ = rust.Close()
			fmt.Fprintf(os.Stderr, "msime-core-bridge: recorder: %v\n", err)
			return 1
		}
		backend = rec
		endInput = func(held int64) {
			rec.drain(held)
			rust.endInput()
		}
		finish = func() error {
			rerr := rec.Close()
			cerr := rust.Close()
			if rerr != nil {
				return rerr
			}
			return cerr
		}
	} else {
		if err := initHost(lookupEnv); err != nil {
			_ = rust.Close()
			fmt.Fprintf(os.Stderr, "msime-core-bridge: settings host init failed: %v\n", err)
			return 1
		}
		r, err := router.New(rust, svc.RouterOptions(&svc.Deps{Network: netx.NewService(netx.Options{}), Getenv: getenv, E2ECodec: selectedEngine.e2eCodec, ScriptModuleValidator: selectedEngine.scriptValidator, WubiCodesEngine: selectedEngine.wubiCodesEngine, EmojiCatalogEngine: selectedEngine.emojiCatalogEngine, EnglishCompletionsEngine: selectedEngine.englishCompletions, PronunciationEngine: selectedEngine.pronunciationEngine, GlossBreakdownEngine: selectedEngine.glossBreakdownEngine, CandidateGlossProcessor: selectedEngine.candidateGlossProcessor, LearnedTranslationEngine: selectedEngine.learnedTranslation, LocalTranslationEngine: bridgeLocalTranslation{child: rust}, SessionStoreEngine: bridgeSessionStore{child: rust}, PersonalDictionaryEngine: selectedEngine.personalDictionary, DictionaryLearningCountEngine: selectedEngine.dictionaryLearningCount, DictionaryLearningHabitsEngine: selectedEngine.dictionaryLearningHabits, DictionaryStateStreamEngine: selectedEngine.dictionaryStateStream, DictionaryStateMergeEngine: selectedEngine.dictionaryStateMerge, DictionaryHabitsMergeEngine: selectedEngine.dictionaryHabitsMerge, HandwritingEngine: selectedEngine.handwritingEngine, SnapshotVersionReader: selectedEngine.snapshotVersion, DictionaryHansEngine: selectedEngine.dictionaryHansEngine, VoiceHotwordsEngine: selectedEngine.voiceHotwords, DictionaryRequestEngine: selectedEngine.dictionaryRequest, DictionaryMutationEngine: selectedEngine.dictionaryMutation, AcquireMaintenanceLease: selectedEngine.maintenance}))
		if err != nil {
			_ = rust.Close()
			fmt.Fprintf(os.Stderr, "msime-core-bridge: %v\n", err)
			return 1
		}
		backend = goParams{r}
		finish = r.Close
	}
	serve(stdin, stdout, backend, endInput)
	if err := finish(); err != nil {
		fmt.Fprintf(os.Stderr, "msime-core-bridge: %v\n", err)
		return 1
	}
	return 0
}

// hostPlatform is the platform crates/host-bridge initializes the settings host for: the one it was built for, on the desktop only (main.rs:73-81).
func hostPlatform() (string, bool) {
	switch runtime.GOOS {
	case "darwin":
		return "macos", true
	case "windows":
		return "windows", true
	case "linux":
		return "linux", true
	}
	return "", false
}

// initRequest is the request crates/host-bridge hands msime_settings_host_init.
type initRequest struct {
	Platform        string  `json:"platform"`
	HostOptionsPath *string `json:"host_options_path,omitzero"`
}

// initHost initializes svc as crates/host-bridge initializes the settings host (main.rs:73-103): for the desktop platform it was built for, with the HostOptions document MSIME_CLIENT_HOST_OPTIONS names when it is set, empty or not. Elsewhere there is nothing to initialize.
func initHost(lookupEnv func(string) (string, bool)) error {
	platform, ok := hostPlatform()
	if !ok {
		return nil
	}
	req := initRequest{Platform: platform}
	if path, set := lookupEnv(EnvHostOptions); set {
		req.HostOptionsPath = &path
	}
	raw, err := sjson.Marshal(req)
	if err != nil {
		return err
	}
	env := svc.Init(raw)
	e, err := wire.ParseEnvelope(env)
	if err != nil {
		return err
	}
	if !e.OK {
		return errors.New(string(env))
	}
	return nil
}

// goParams hands the router every call, the params of those it sends to a Go method rewritten as serde_json writes them. crates/host-bridge gives the dispatcher Value::to_string of every call's params (main.rs:59), so a Go method's parse errors name the line and column the Rust method's do. The other calls keep their params: the Rust core rewrites them itself.
type goParams struct{ r *router.Router }

type bridgeLocalTranslation struct{ child *child }

var _ svc.LocalTranslationEngine = bridgeLocalTranslation{}

func (e bridgeLocalTranslation) LocalTranslation(ctx context.Context, method string, request []byte) ([]byte, error) {
	return e.child.Call(ctx, method, request)
}

type bridgeSessionStore struct{ child *child }

var _ svc.SessionStoreEngine = bridgeSessionStore{}

func (e bridgeSessionStore) SessionStore(ctx context.Context, request []byte) ([]byte, error) {
	return e.child.Call(ctx, "session_store", request)
}

func (g goParams) Call(ctx context.Context, method string, params []byte) ([]byte, error) {
	if g.reachesGo(method, params) {
		if canonical, err := svc.CanonicalJSON(params); err == nil {
			params = canonical
		}
	}
	return g.r.Call(ctx, method, params)
}

// reachesGo reports whether the router sends the call to a Go method: one routed go or shadow, or a job.start of one.
func (g goParams) reachesGo(method string, params []byte) bool {
	if method == "job.start" {
		var p struct {
			Method string `json:"method"`
		}
		if json.Unmarshal(params, &p) != nil {
			return false
		}
		method = p.Method
	}
	st := g.r.State(method)
	return st == router.Go || st == router.Shadow
}

// call is one request line, decoded.
type call struct {
	id     json.RawMessage
	method string
	params []byte
}

// holdsExit reports whether end of input waits for the call: everything but events.poll, as in the Rust bridge.
func (c call) holdsExit() bool { return c.method != "events.poll" }

// parse decodes one request line as the Rust bridge does (crates/host-bridge/src/main.rs parse), or returns the id and envelope to answer a line that is not a request with. The Rust bridge's detail for a line that is not JSON quotes serde_json's error; this one quotes encoding/json's.
func parse(line []byte) (call, json.RawMessage, []byte) {
	null := json.RawMessage("null")
	var v any
	if err := json.Unmarshal(line, &v); err != nil {
		return call{}, null, wire.EncodeErr(wire.InvalidParams("", "request is not JSON: "+err.Error()))
	}
	if _, ok := v.(map[string]any); !ok {
		return call{}, null, wire.EncodeErr(wire.InvalidParams("", "request must be an object"))
	}
	var members map[string]json.RawMessage
	if err := json.Unmarshal(line, &members); err != nil {
		return call{}, null, wire.EncodeErr(wire.InvalidParams("", "request is not JSON: "+err.Error()))
	}
	id := null
	if raw, ok := members["id"]; ok {
		id = compact(raw)
	}
	delete(members, "id")
	var method string
	raw, ok := members["method"]
	if !ok || json.Unmarshal(raw, &method) != nil {
		return call{}, id, wire.EncodeErr(wire.InvalidParams("", "method must be a string"))
	}
	delete(members, "method")
	params := []byte("null")
	if raw, ok := members["params"]; ok {
		params = compact(raw)
	}
	delete(members, "params")
	if len(members) > 0 {
		// serde_json's map is ordered by key, so the Rust bridge names the first unknown key in that order.
		keys := make([]string, 0, len(members))
		for k := range members {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		return call{}, id, wire.EncodeErr(wire.InvalidParams(method, "unknown key "+keys[0]))
	}
	return call{id: id, method: method, params: params}, nil, nil
}

func compact(raw json.RawMessage) json.RawMessage {
	var b bytes.Buffer
	if err := json.Compact(&b, raw); err != nil {
		return raw
	}
	return b.Bytes()
}

// writer writes answer lines whole, until it is closed.
type writer struct {
	mu     sync.Mutex
	out    *bufio.Writer
	closed bool
}

func (w *writer) answer(id json.RawMessage, envelope []byte) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.closed {
		// The session is over, as it is for the Rust bridge once it exits: a poll abandoned at end of input gets no answer.
		return
	}
	// A closed stdout means the caller is gone; nothing is left to tell.
	_, _ = w.out.WriteString(`{"id":`)
	_, _ = w.out.Write(id)
	_, _ = w.out.WriteString(`,"envelope":`)
	_, _ = w.out.Write(envelope)
	_, _ = w.out.WriteString("}\n")
	_ = w.out.Flush()
}

// serve answers request lines from stdin until it ends, then waits up to exitGrace for the calls that hold exit. endInput is called at end of input, before that wait, with the number of calls read that hold exit, so the backend can hand the child every one of them (the recorder's drain) before the child starts its own drain.
func serve(stdin io.Reader, stdout io.Writer, backend caller, endInput func(held int64)) {
	w := &writer{out: bufio.NewWriter(stdout)}
	queue := make(chan call, 4096)
	var inFlight atomic.Int64
	var held int64
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	for range workers {
		go func() {
			for c := range queue {
				env, err := backend.Call(ctx, c.method, c.params)
				if err != nil {
					env = wire.EncodeErr(err)
				}
				w.answer(c.id, env)
				if c.holdsExit() {
					inFlight.Add(-1)
				}
			}
		}()
	}
	in := bufio.NewReaderSize(stdin, 64<<10)
	for {
		line, err := in.ReadBytes('\n')
		if trimmed := bytes.TrimSpace(line); len(trimmed) > 0 {
			c, id, env := parse(trimmed)
			if env != nil {
				w.answer(id, env)
			} else {
				if c.holdsExit() {
					inFlight.Add(1)
					held++
				}
				queue <- c
			}
		}
		if err != nil {
			break
		}
	}
	close(queue)
	endInput(held)
	deadline := time.Now().Add(exitGrace)
	for inFlight.Load() > 0 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	w.mu.Lock()
	_ = w.out.Flush()
	w.closed = true
	w.mu.Unlock()
}
