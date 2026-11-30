package main

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// The raw session file the recorder writes, one JSON object per line, read by core/internal/difftest (raw.go), which turns it into a corpus fixture:
//
//	{"kind":"header","start":<unix ns>,"tmpdir":[...],"home":"...","env":{...}}
//	{"kind":"seed","root":"/abs","files":[{"path":"rel","mode":448,"dir":true},{"path":"rel","mode":384,"data":"<base64>"}],"error":"..."}
//	{"kind":"delta","seq":n,"root":"/abs","files":[...as in a seed...],"removed":["rel",...],"error":"..."}
//	{"kind":"call","seq":n,"method":"...","params":<json>,"envelope":<json>,"queued":<ns>,"start":<ns>,"end":<ns>}
//
// A call's seq is the order it was handed to the Rust core (see dispatch). Paths are as the caller sent them; nothing is normalised here. A seed is a snapshot of a state root taken the first time the session names it, before the call that names it is forwarded, so a replay can start from the files the test prepared. A delta is what changed in the known roots between the end of the previous call and the hand-over of call seq, which is what the caller wrote there in between (see delta); a replay applies it before that call. A call's queued, start and end are nanoseconds since the header's start, from the monotonic clock: when the caller's call reached the recorder, was handed to the Rust core and was answered; the header's start is Unix nanoseconds.
const (
	rawHeader = "header"
	rawSeed   = "seed"
	rawDelta  = "delta"
	rawCall   = "call"
)

// recordedEnv lists the environment variables a session records besides the MSIME_ ones: the ones the Rust core reads its directories from.
var recordedEnv = []string{"HOME", "XDG_DATA_HOME", "XDG_CONFIG_HOME", "XDG_CACHE_HOME", "XDG_STATE_HOME", "APPDATA", "LOCALAPPDATA"}

// Seed limits: a root bigger than this is recorded with an error rather than copied, and the corpus builder refuses the session.
const (
	maxSeedFile  = 16 << 20
	maxSeedTotal = 64 << 20
)

type rawSeedFile struct {
	Path string `json:"path"`
	Mode uint32 `json:"mode"`
	Dir  bool   `json:"dir,omitempty"`
	Data string `json:"data,omitempty"`
}

// recorder forwards calls to the child, in a canonical order (dispatch), and appends each exchange to the session file.
type recorder struct {
	next   *child
	start  time.Time
	tmpdir []string // the temporary directory as the process names it and with symbolic links resolved

	seq atomic.Uint64

	// Calls waiting for the dispatcher (see dispatch).
	qMu      sync.Mutex
	qCond    *sync.Cond
	queue    []*queued
	lastSeen time.Time
	// ending is set at end of input, when held is the number of calls the caller sent that go through the dispatcher.
	ending bool
	held   int64
	// entered counts the calls queued for the dispatcher, handed those it has written to the child, or failed to.
	entered, handed int64

	// The state roots by path, each with what it held at the last look (see delta).
	rootsMu sync.Mutex
	roots   map[string]map[string]fileState

	fileMu sync.Mutex
	file   *os.File // nil once closed
}

func newRecorder(dir string, next *child, getenv func(string) string) (*recorder, error) {
	if !filepath.IsAbs(dir) {
		return nil, fmt.Errorf("%s must be an absolute directory", EnvRecord)
	}
	start := time.Now()
	f, err := os.CreateTemp(dir, fmt.Sprintf("session-%d-%d-*.raw.jsonl", start.UnixNano(), os.Getpid()))
	if err != nil {
		return nil, err
	}
	r := &recorder{next: next, start: start, roots: map[string]map[string]fileState{}, file: f}
	r.qCond = sync.NewCond(&r.qMu)
	tmp := strings.TrimRight(os.TempDir(), string(filepath.Separator))
	r.tmpdir = []string{tmp}
	if resolved, err := filepath.EvalSymlinks(tmp); err == nil && resolved != tmp {
		r.tmpdir = append(r.tmpdir, resolved)
	}
	env := map[string]string{}
	for _, kv := range os.Environ() {
		k, v, _ := strings.Cut(kv, "=")
		if strings.HasPrefix(k, "MSIME_") && k != EnvRust && k != EnvRecord && k != "MSIME_HOST_BRIDGE" {
			env[k] = v
		}
	}
	for _, k := range recordedEnv {
		if v, ok := os.LookupEnv(k); ok {
			env[k] = v
		}
	}
	home := getenv("HOME")
	if err := r.write(map[string]any{"kind": rawHeader, "start": start.UnixNano(), "tmpdir": r.tmpdir, "home": home, "env": env}); err != nil {
		_ = f.Close()
		return nil, err
	}
	// HOME is a root of its own unless it lies in a temporary root, which the scan below finds.
	if home != "" && filepath.IsAbs(home) && r.tmpRoot(home) == "" {
		r.seedRoot(home)
	}
	keys := make([]string, 0, len(env))
	for k := range env {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		r.seedStrings(env[k])
	}
	go r.dispatch()
	return r, nil
}

func (r *recorder) since() int64 { return int64(time.Since(r.start)) }

func (r *recorder) write(v any) error {
	line, err := json.Marshal(v)
	if err != nil {
		return err
	}
	r.fileMu.Lock()
	defer r.fileMu.Unlock()
	if r.file == nil {
		// A call answered after the session ended, such as a poll abandoned at end of input.
		return nil
	}
	_, err = r.file.Write(append(line, '\n'))
	return err
}

// Call records one call. events.poll goes to the child at once: the replay reads events on its own and drops the recorded polls. Every other call waits for the dispatcher, which hands it to the child in a canonical order.
func (r *recorder) Call(ctx context.Context, method string, params []byte) ([]byte, error) {
	if method == "events.poll" {
		return r.forward(ctx, method, params, r.since(), func() {})
	}
	q := &queued{method: method, params: params, key: r.sortKey(method, params), at: r.since(), done: make(chan result, 1)}
	r.qMu.Lock()
	r.queue = append(r.queue, q)
	r.entered++
	r.lastSeen = time.Now()
	r.qCond.Broadcast()
	r.qMu.Unlock()
	select {
	case res := <-q.done:
		return res.env, res.err
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// forward sends one call to the child and writes the exchange down; sent is called once the call is written to the child, or failed to be. The sequence number is taken when the call is handed over, so it is the order the Rust core saw. Around every call but events.poll the known roots are looked at: before it, to write down what the caller changed there since the previous call ended, and after it, so what the Rust core itself wrote is not taken for the caller's.
func (r *recorder) forward(ctx context.Context, method string, params []byte, queuedAt int64, sent func()) ([]byte, error) {
	seq := r.seq.Add(1)
	r.seedStrings(string(params))
	poll := method == "events.poll"
	if !poll {
		r.delta(seq)
	}
	start := r.since()
	p, err := r.next.send(method, params)
	sent()
	if err != nil {
		return nil, err
	}
	env, err := p.wait(ctx)
	end := r.since()
	if !poll {
		r.absorb()
	}
	if err != nil {
		return nil, err
	}
	if werr := r.write(map[string]any{"kind": rawCall, "seq": seq, "method": method, "params": json.RawMessage(params), "envelope": json.RawMessage(env), "queued": queuedAt, "start": start, "end": end}); werr != nil {
		fmt.Fprintf(os.Stderr, "msime-core-bridge: recorder: %v\n", werr)
	}
	return env, nil
}

type result struct {
	env []byte
	err error
}

type queued struct {
	method string
	params []byte
	key    string
	at     int64 // when it reached the recorder, as r.since()
	done   chan result
}

// The dispatcher's timing. A batch closes once no call has arrived for batchQuiet, or batchMax after it opened; settle is how long one call may run before the next is handed over anyway, the replay's step settle (core/internal/difftest stepSettle). batchQuiet is the longest gap between calls the caller sent together that still puts them in one batch, and it is also latency every held call gets: a longer gap would batch a slow caller's calls more reliably, but at 120 ms the bridge-tagged rust.TestBridgePollWakesForAHostCall, which wants a poll to wake within 100 ms of a host call, fails while recording, and calls a test's teardown sends late miss the end of the session more often.
const (
	batchQuiet = 40 * time.Millisecond
	batchMax   = 250 * time.Millisecond
	settle     = time.Second
)

// dispatch makes a recording independent of how the caller's goroutines happened to race. Calls that arrive together (none was answered before the others were sent, so the caller let them run in any order) are collected into a batch and handed to the child one at a time in the order of sortKey, each given up to settle to finish first, which is also how the replay runs them; without this a load racing a save would land on either side of it from one recording to the next. A call still running after settle (one waiting for a host.reply the caller sends later) is left running. Once input has ended (drain) the last batch is handed over as soon as every call the caller sent has joined it, without waiting for quiet. The dispatcher runs until the process exits.
func (r *recorder) dispatch() {
	for {
		r.qMu.Lock()
		for len(r.queue) == 0 {
			r.qCond.Wait()
		}
		opened := time.Now()
		for {
			if r.ending {
				// Nothing more is coming once every held call is queued: the last batch is all of them.
				if r.entered >= r.held {
					break
				}
				r.qCond.Wait()
				continue
			}
			quiet := time.Since(r.lastSeen)
			if quiet >= batchQuiet || time.Since(opened) >= batchMax {
				break
			}
			r.qMu.Unlock()
			time.Sleep(batchQuiet - quiet)
			r.qMu.Lock()
		}
		batch := r.queue
		r.queue = nil
		r.qMu.Unlock()
		sort.SliceStable(batch, func(i, j int) bool { return batch[i].key < batch[j].key })
		for _, q := range batch {
			finished := make(chan struct{})
			go func() {
				env, err := r.forward(context.Background(), q.method, q.params, q.at, func() {
					r.qMu.Lock()
					r.handed++
					r.qCond.Broadcast()
					r.qMu.Unlock()
				})
				q.done <- result{env, err}
				close(finished)
			}()
			t := time.NewTimer(settle)
			select {
			case <-finished:
			case <-t.C:
			}
			t.Stop()
		}
	}
}

// drain waits, at end of input, until the dispatcher has handed the child all held calls the caller sent: every call but events.poll (serve's holdsExit, the calls Call queues). Without it the calls still waiting for their batch would reach a child whose input is already closed, fail, and be missing from the recording, though the Rust bridge, which has them by then, would have answered them.
func (r *recorder) drain(held int64) {
	r.qMu.Lock()
	defer r.qMu.Unlock()
	r.ending, r.held = true, held
	r.qCond.Broadcast()
	for r.handed < held {
		r.qCond.Wait()
	}
}

// sortKey orders the calls of a batch: by method, then by params with every temporary root masked, since root names are random.
func (r *recorder) sortKey(method string, params []byte) string {
	text := string(params)
	for _, t := range r.tmpdir {
		prefix := t + string(filepath.Separator)
		var b strings.Builder
		for rest := text; ; {
			i := strings.Index(rest, prefix)
			if i < 0 {
				b.WriteString(rest)
				break
			}
			b.WriteString(rest[:i])
			b.WriteString("<tmp>")
			tail := rest[i+len(prefix):]
			end := strings.IndexFunc(tail, func(c rune) bool { return c == filepath.Separator || c == '"' || c == '\\' })
			if end < 0 {
				end = len(tail)
			}
			rest = tail[end:]
		}
		text = b.String()
	}
	return method + "\x00" + text
}

// Close ends the session file.
func (r *recorder) Close() error {
	r.fileMu.Lock()
	defer r.fileMu.Unlock()
	if r.file == nil {
		return nil
	}
	err := r.file.Close()
	r.file = nil
	return err
}

// tmpRoot returns the temporary root path p lies in, the first directory below the temporary directory, or "".
func (r *recorder) tmpRoot(p string) string {
	for _, t := range r.tmpdir {
		rest, ok := strings.CutPrefix(p, t+string(filepath.Separator))
		if !ok {
			continue
		}
		first, _, _ := strings.Cut(rest, string(filepath.Separator))
		if first == "" {
			return ""
		}
		return t + string(filepath.Separator) + first
	}
	return ""
}

// seedStrings seeds every temporary root named anywhere in text, a JSON document or a plain value, that the session has not seen yet.
func (r *recorder) seedStrings(text string) {
	for _, t := range r.tmpdir {
		prefix := t + string(filepath.Separator)
		for rest := text; ; {
			i := strings.Index(rest, prefix)
			if i < 0 {
				break
			}
			tail := rest[i+len(prefix):]
			end := strings.IndexFunc(tail, func(c rune) bool {
				return c == filepath.Separator || c == '"' || c == '\\' || c == ',' || c == '}' || c == ']' || c == '\n' || c == ' ' || c == ':'
			})
			if end < 0 {
				end = len(tail)
			}
			if end > 0 {
				r.seedRoot(prefix + tail[:end])
			}
			rest = tail[end:]
		}
	}
}

// seedRoot records the files under root once per session, and keeps what it saw for delta.
func (r *recorder) seedRoot(root string) {
	r.rootsMu.Lock()
	defer r.rootsMu.Unlock()
	if _, ok := r.roots[root]; ok {
		return
	}
	files, _, state, err := scan(root, nil)
	r.roots[root] = state
	line := map[string]any{"kind": rawSeed, "root": root, "files": files}
	if err != nil {
		line["error"] = err.Error()
	}
	if werr := r.write(line); werr != nil {
		fmt.Fprintf(os.Stderr, "msime-core-bridge: recorder: %v\n", werr)
	}
}

// delta writes down, before call seq is handed over, what changed in each known root since the last look: the files and directories added or changed, with their contents, and the paths removed. The last look was the end of the previous call (absorb), so the changes are the caller's, made between two calls, such as a test writing a skin into a folder before it asks for the skin list. A change the Rust core makes on its own after a call has answered, such as a job still writing, lands here too and the replay writes it as recorded.
func (r *recorder) delta(seq uint64) {
	r.rootsMu.Lock()
	defer r.rootsMu.Unlock()
	roots := make([]string, 0, len(r.roots))
	for root := range r.roots {
		roots = append(roots, root)
	}
	sort.Strings(roots)
	for _, root := range roots {
		files, removed, state, err := scan(root, r.roots[root])
		r.roots[root] = state
		if len(files) == 0 && len(removed) == 0 && err == nil {
			continue
		}
		line := map[string]any{"kind": rawDelta, "seq": seq, "root": root, "files": files, "removed": removed}
		if err != nil {
			line["error"] = err.Error()
		}
		if werr := r.write(line); werr != nil {
			fmt.Fprintf(os.Stderr, "msime-core-bridge: recorder: %v\n", werr)
		}
	}
}

// absorb takes what the known roots hold now as the last look, without writing anything down: called when a call has answered, so what the Rust core wrote while serving it is not reported as the caller's by the next delta.
func (r *recorder) absorb() {
	r.rootsMu.Lock()
	defer r.rootsMu.Unlock()
	for root, prev := range r.roots {
		// An error here (a root over the seed limit) is reported by the next delta, which scans again.
		if _, _, state, err := scan(root, prev); err == nil {
			r.roots[root] = state
		}
	}
}

// fileState is what a look at a root saw of one entry: enough to tell whether it changed since, without keeping its contents.
type fileState struct {
	dir   bool
	mode  uint32
	size  int64
	mtime int64
	sum   [sha256.Size]byte
}

// scan lists root itself (as ".") and the directories and regular files under it that differ from prev, regular files with their contents, and the paths of prev that are gone, and returns what it saw for the next scan. With prev nil every entry is listed, which is a seed. A root that does not exist has no entries; symbolic links and other special files are left out. A file whose size, modification time and mode are what prev saw is taken as unchanged without reading it.
func scan(root string, prev map[string]fileState) ([]rawSeedFile, []string, map[string]fileState, error) {
	files := []rawSeedFile{}
	state := map[string]fileState{}
	var total int64
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			if p == root && errors.Is(err, fs.ErrNotExist) {
				return fs.SkipAll
			}
			if errors.Is(err, fs.ErrNotExist) {
				return nil
			}
			return err
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}
		info, err := d.Info()
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				return nil
			}
			return err
		}
		rel = filepath.ToSlash(rel)
		mode := uint32(info.Mode().Perm())
		old, had := prev[rel]
		switch {
		case info.IsDir():
			st := fileState{dir: true, mode: mode}
			state[rel] = st
			if !had || old != st {
				files = append(files, rawSeedFile{Path: rel, Mode: mode, Dir: true})
			}
		case info.Mode().IsRegular():
			if info.Size() > maxSeedFile {
				return fmt.Errorf("%s is %d bytes, over the %d byte seed limit", rel, info.Size(), maxSeedFile)
			}
			st := fileState{mode: mode, size: info.Size(), mtime: info.ModTime().UnixNano()}
			if had && !old.dir && old.mode == st.mode && old.size == st.size && old.mtime == st.mtime {
				state[rel] = old
				return nil
			}
			total += info.Size()
			if total > maxSeedTotal {
				return fmt.Errorf("the root holds over %d bytes", maxSeedTotal)
			}
			data, err := os.ReadFile(p)
			if err != nil {
				if errors.Is(err, fs.ErrNotExist) {
					return nil
				}
				return err
			}
			st.size, st.sum = int64(len(data)), sha256.Sum256(data)
			state[rel] = st
			if had && !old.dir && old.mode == st.mode && old.sum == st.sum {
				// Rewritten with the same contents.
				return nil
			}
			files = append(files, rawSeedFile{Path: rel, Mode: mode, Data: base64.StdEncoding.EncodeToString(data)})
		}
		return nil
	})
	var removed []string
	for rel := range prev {
		if _, ok := state[rel]; !ok {
			removed = append(removed, rel)
		}
	}
	sort.Strings(removed)
	return files, removed, state, err
}
