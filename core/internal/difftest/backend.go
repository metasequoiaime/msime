package difftest

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Backend is a program that speaks the stdio protocol of crates/host-bridge: msime-host-bridge itself, or cmd/msime-core-bridge in front of it.
type Backend struct {
	// Path is the absolute path of the executable.
	Path string
	// Env is added to the environment the replay builds for each run, such as MSIME_CORE_BRIDGE_RUST for cmd/msime-core-bridge.
	Env []string
}

// proc is one running backend.
type proc struct {
	cmd    *exec.Cmd
	stdin  io.WriteCloser
	stderr *tailBuffer

	writeMu sync.Mutex
	mu      sync.Mutex
	next    uint64
	waiting map[uint64]chan []byte
	err     error
	done    chan struct{}

	closeOnce sync.Once
	exitErr   error
}

func startProc(b Backend, env []string, dir string) (*proc, error) {
	cmd := exec.Command(b.Path)
	cmd.Env = env
	cmd.Dir = dir
	tail := &tailBuffer{max: 16 << 10}
	cmd.Stderr = tail
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("start %s: %w", b.Path, err)
	}
	p := &proc{cmd: cmd, stdin: stdin, stderr: tail, waiting: map[uint64]chan []byte{}, done: make(chan struct{})}
	go p.read(stdout)
	return p, nil
}

func (p *proc) read(stdout io.Reader) {
	sc := bufio.NewScanner(stdout)
	sc.Buffer(make([]byte, 64<<10), 256<<20)
	for sc.Scan() {
		var r struct {
			ID       uint64          `json:"id"`
			Envelope json.RawMessage `json:"envelope"`
		}
		if err := json.Unmarshal(sc.Bytes(), &r); err != nil || len(r.Envelope) == 0 {
			continue
		}
		p.mu.Lock()
		ch := p.waiting[r.ID]
		delete(p.waiting, r.ID)
		p.mu.Unlock()
		if ch != nil {
			ch <- append([]byte(nil), r.Envelope...)
		}
	}
	err := sc.Err()
	if err == nil {
		err = io.EOF
	}
	p.mu.Lock()
	p.err = fmt.Errorf("backend exited: %w", err)
	p.waiting = map[uint64]chan []byte{}
	p.mu.Unlock()
	close(p.done)
}

// Call sends one call and waits for its envelope.
func (p *proc) Call(ctx context.Context, method string, params []byte) ([]byte, error) {
	if len(params) == 0 {
		params = []byte("null")
	}
	ch := make(chan []byte, 1)
	p.mu.Lock()
	if p.err != nil {
		err := p.err
		p.mu.Unlock()
		return nil, err
	}
	p.next++
	id := p.next
	p.waiting[id] = ch
	p.mu.Unlock()
	line, err := json.Marshal(struct {
		ID     uint64          `json:"id"`
		Method string          `json:"method"`
		Params json.RawMessage `json:"params"`
	}{id, method, params})
	if err != nil {
		p.forget(id)
		return nil, err
	}
	p.writeMu.Lock()
	_, err = p.stdin.Write(append(line, '\n'))
	p.writeMu.Unlock()
	if err != nil {
		p.forget(id)
		return nil, fmt.Errorf("write to backend: %w", err)
	}
	select {
	case env := <-ch:
		return env, nil
	case <-p.done:
		select {
		case env := <-ch:
			return env, nil
		default:
		}
		p.mu.Lock()
		defer p.mu.Unlock()
		return nil, p.err
	case <-ctx.Done():
		p.forget(id)
		return nil, ctx.Err()
	}
}

func (p *proc) forget(id uint64) {
	p.mu.Lock()
	delete(p.waiting, id)
	p.mu.Unlock()
}

// procExitWait bounds how long Close waits for a backend to exit at end of input: the Rust bridge gives running calls two seconds, cmd/msime-core-bridge two more for its child.
const procExitWait = 10 * time.Second

// Close ends the backend's input and waits for it to exit, killing it after procExitWait. It returns the exit error, if any.
func (p *proc) Close() error {
	p.closeOnce.Do(func() {
		p.writeMu.Lock()
		_ = p.stdin.Close()
		p.writeMu.Unlock()
		select {
		case <-p.done:
		case <-time.After(procExitWait):
			_ = p.cmd.Process.Kill()
			<-p.done
		}
		p.exitErr = p.cmd.Wait()
	})
	return p.exitErr
}

// tailBuffer keeps the last max bytes written to it.
type tailBuffer struct {
	mu  sync.Mutex
	max int
	b   []byte
}

func (t *tailBuffer) Write(p []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.b = append(t.b, p...)
	if len(t.b) > t.max {
		t.b = append([]byte(nil), t.b[len(t.b)-t.max:]...)
	}
	return len(p), nil
}

func (t *tailBuffer) String() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return string(t.b)
}

// Proxy settings every backend runs with: a network call the corpus did not expect fails at once on a closed local port instead of leaving the machine. Loopback stays direct.
var deadProxyEnv = []string{
	"HTTP_PROXY=http://127.0.0.1:9", "HTTPS_PROXY=http://127.0.0.1:9", "ALL_PROXY=http://127.0.0.1:9",
	"http_proxy=http://127.0.0.1:9", "https_proxy=http://127.0.0.1:9", "all_proxy=http://127.0.0.1:9",
	"NO_PROXY=localhost,127.0.0.1,::1", "no_proxy=localhost,127.0.0.1,::1",
}

// IsolatedEnv 去掉 base 中的用户目录、MSIME_ 设置和代理，并剔除继承 PATH 的 Mise shim 目录，再追加调用方显式提供的 set。替换 HOME 后 shim 无法使用原工具配置，可能重新进入自身；直接工具目录和 fixture 主动设置的 PATH 保持不变。
func IsolatedEnv(base []string, set ...string) []string {
	out := make([]string, 0, len(base)+len(set)+len(deadProxyEnv))
	shims := isolatedMiseShimDirs(base)
	for _, kv := range base {
		k, v, _ := strings.Cut(kv, "=")
		if isolatedKey(k) {
			continue
		}
		if k == "PATH" {
			kv = k + "=" + isolatedPathWithoutShims(v, shims)
		}
		out = append(out, kv)
	}
	out = append(out, deadProxyEnv...)
	return append(out, set...)
}

// shim 的位置必须用替换前的环境推导，不能查询进程 HOME 或运行 Mise。CACHE、CONFIG、STATE 目录不决定 shim 位置，也不据此删除 PATH 项。
func isolatedMiseShimDirs(base []string) map[string]bool {
	env := make(map[string]string)
	for _, kv := range base {
		if k, v, ok := strings.Cut(kv, "="); ok {
			env[k] = v
		}
	}
	home := env["HOME"]
	if home == "" {
		home = env["USERPROFILE"]
	}
	dirs := make(map[string]bool)
	add := func(path string) {
		if path == "~" {
			path = home
		} else if strings.HasPrefix(path, "~/") {
			path = filepath.Join(home, path[2:])
		}
		if path = isolatedCanonicalDir(path); path != "" {
			dirs[path] = true
		}
	}
	for _, c := range []struct{ root, suffix string }{
		{home, ".local/share/mise/shims"},
		{env["LOCALAPPDATA"], "mise/shims"},
		{env["XDG_DATA_HOME"], "mise/shims"},
		{env["MISE_DATA_DIR"], "shims"},
		{env["MISE_SYSTEM_DATA_DIR"], "shims"},
	} {
		if c.root != "" {
			add(filepath.Join(c.root, c.suffix))
		}
	}
	add(env["MISE_SHIMS_DIR"])
	add(env["MISE_SYSTEM_SHIMS_DIR"])
	add("/usr/local/share/mise/shims")
	return dirs
}

func isolatedCanonicalDir(path string) string {
	if !filepath.IsAbs(path) {
		return ""
	}
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		return filepath.Clean(resolved)
	}
	return filepath.Clean(path)
}

func isolatedPathWithoutShims(path string, shims map[string]bool) string {
	parts := filepath.SplitList(path)
	kept := make([]string, 0, len(parts))
	for _, part := range parts {
		if !shims[isolatedCanonicalDir(part)] {
			kept = append(kept, part)
		}
	}
	if len(kept) == len(parts) {
		return path
	}
	return strings.Join(kept, string(os.PathListSeparator))
}

func isolatedKey(k string) bool {
	switch k {
	case "HOME", "TMPDIR", "APPDATA", "LOCALAPPDATA", "USERPROFILE":
		return true
	}
	if strings.HasPrefix(k, "XDG_") || strings.HasPrefix(k, "MSIME_") {
		return true
	}
	switch strings.ToUpper(k) {
	case "HTTP_PROXY", "HTTPS_PROXY", "ALL_PROXY", "NO_PROXY":
		return true
	}
	return false
}

// pump reads a backend's event ring for the whole replay, as the settings client's pump does, so host calls can be answered and the events compared.
type pump struct {
	p *proc

	mu      sync.Mutex
	cond    *sync.Cond
	events  []event
	dropped bool
	calls   []json.Number // host.call ids in ring order
	last    time.Time     // when the last event arrived
	stopped bool
}

type event struct {
	Seq  uint64          `json:"seq"`
	Type string          `json:"type"`
	Job  json.Number     `json:"job"`
	Data json.RawMessage `json:"data"`
}

func newPump(p *proc) *pump {
	pm := &pump{p: p, last: time.Now()}
	pm.cond = sync.NewCond(&pm.mu)
	return pm
}

// run polls until ctx ends or the backend exits.
func (pm *pump) run(ctx context.Context) {
	defer func() {
		pm.mu.Lock()
		pm.stopped = true
		pm.cond.Broadcast()
		pm.mu.Unlock()
	}()
	var after uint64
	for ctx.Err() == nil {
		params, _ := json.Marshal(map[string]any{"after": after, "max": 256, "wait_ms": 200})
		raw, err := pm.p.Call(ctx, "events.poll", params)
		if err != nil {
			return
		}
		var env struct {
			OK    bool `json:"ok"`
			Value struct {
				Events  []event `json:"events"`
				Next    uint64  `json:"next"`
				Dropped bool    `json:"dropped"`
			} `json:"value"`
		}
		if json.Unmarshal(raw, &env) != nil || !env.OK {
			return
		}
		pm.mu.Lock()
		if env.Value.Dropped {
			pm.dropped = true
		}
		for _, e := range env.Value.Events {
			pm.events = append(pm.events, e)
			if e.Type == "host.call" {
				var d struct {
					Call json.Number `json:"call"`
				}
				if json.Unmarshal(e.Data, &d) == nil {
					pm.calls = append(pm.calls, d.Call)
				}
			}
		}
		if len(env.Value.Events) > 0 {
			pm.last = time.Now()
			pm.cond.Broadcast()
		}
		pm.mu.Unlock()
		if env.Value.Dropped || env.Value.Next > after {
			after = env.Value.Next
		}
	}
}

// hostCall waits for the kth host.call (1-based) and returns its id.
func (pm *pump) hostCall(ctx context.Context, k int) (json.Number, error) {
	stop := context.AfterFunc(ctx, func() {
		pm.mu.Lock()
		pm.cond.Broadcast()
		pm.mu.Unlock()
	})
	defer stop()
	pm.mu.Lock()
	defer pm.mu.Unlock()
	for len(pm.calls) < k {
		if ctx.Err() != nil {
			return "", fmt.Errorf("host call %d never arrived: %w", k, ctx.Err())
		}
		if pm.stopped {
			return "", fmt.Errorf("host call %d never arrived: the event pump stopped", k)
		}
		pm.cond.Wait()
	}
	return pm.calls[k-1], nil
}

// hostCallCount is the number of host.call events seen so far.
func (pm *pump) hostCallCount() int {
	pm.mu.Lock()
	defer pm.mu.Unlock()
	return len(pm.calls)
}

// quietFor reports how long no event has arrived.
func (pm *pump) quietFor() time.Duration {
	pm.mu.Lock()
	defer pm.mu.Unlock()
	return time.Since(pm.last)
}

func (pm *pump) snapshot() ([]event, bool) {
	pm.mu.Lock()
	defer pm.mu.Unlock()
	return append([]event(nil), pm.events...), pm.dropped
}
