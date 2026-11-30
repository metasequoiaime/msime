package difftest

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Options configure Replay.
type Options struct {
	// A and B are the two backends compared.
	A, B Backend
	// Repo is the repository root {{repo}} stands for.
	Repo string
	// StepTimeout bounds one step on one backend, waiting for the ids it names included; one minute when zero.
	StepTimeout time.Duration
	// Mutate runs after both backends exited and before their file trees are compared, with B's state roots by placeholder. Tests use it to inject a difference.
	Mutate func(rootsB map[string]string)
	// 私有等待参数只供行为测试压缩时钟；生产没有额外等待上限，只受请求预算及 session context 限制。
	stepSettle, stepWaitMax time.Duration
}

// Diff is one difference between the two backends.
type Diff struct {
	Session string
	// Step is the step the difference was seen at; 0 for events, the file trees and exit.
	Step   int
	Method string
	// Where is envelope, events, tree or exit.
	Where  string
	Detail string
}

func (d Diff) String() string {
	if d.Step > 0 {
		return fmt.Sprintf("%s step %d %s: %s: %s", d.Session, d.Step, d.Method, d.Where, d.Detail)
	}
	return fmt.Sprintf("%s: %s: %s", d.Session, d.Where, d.Detail)
}

// Result is what a replay found.
type Result struct {
	Diffs []Diff
	// Steps is the number of steps compared.
	Steps int
	// Files is the number of files and directories compared.
	Files int
	// AsRecorded 是 A 与录制响应一致的步骤数，只允许 replayRecordedEqual 列明的录制环境漂移；它衡量录制重现程度，A-B 仍独立完整比较。
	AsRecorded int
	// NotAsRecorded names the other steps, as "<step> <method>".
	NotAsRecorded []string
	// Notes are what the replay could not compare, such as the events of a session whose event ring overflowed on one side.
	Notes []string
}

// side is one backend's run of a session.
type side struct {
	name  string
	dir   string
	roots map[string]string // placeholder -> absolute directory
	repo  string
	proc  *proc
	pump  *pump
	norm  *Normalizer

	idMu sync.Mutex
	idCv *sync.Cond
	ids  map[string]string // "job@S", "watch@S" -> id; "" when the step failed to issue one

	// The envelopes, normalised in step order as the steps finish, so the random ids they issue are numbered as the fixture numbered the recording's and a later step's params can name them.
	normMu     sync.Mutex
	normCv     *sync.Cond
	envs       [][]byte
	finished   []bool
	fed        int
	normalized []any
	normErrs   []error
}

var placeholderRe = regexp.MustCompile(`\{\{(?:home|tmp:\d+|repo)\}\}`)
var idPlaceholderRe = regexp.MustCompile(`^\{\{(job@|watch@|call#)(\d+)\}\}$`)
var randomPlaceholderRe = regexp.MustCompile(`\{\{(uuid|plugin):(\d+)\}\}`)

// Replay runs session s on both backends and compares them.
func Replay(ctx context.Context, s *Session, o Options) (Result, error) {
	ctx, cancelReplay := context.WithCancel(ctx)
	defer cancelReplay()
	if o.StepTimeout == 0 {
		o.StepTimeout = time.Minute
	}
	if o.stepSettle == 0 {
		o.stepSettle = stepSettle
	}
	base, err := os.MkdirTemp("", "dt")
	if err != nil {
		return Result{}, err
	}
	defer os.RemoveAll(base)

	used := placeholdersOf(s)
	sides := make([]*side, 2)
	for i, b := range []Backend{o.A, o.B} {
		name := []string{"A", "B"}[i]
		sd, err := newSide(name, filepath.Join(base, strings.ToLower(name)), used, o.Repo, s)
		if err != nil {
			if i == 1 {
				_ = sides[0].proc.Close()
			}
			return Result{}, err
		}
		env := IsolatedEnv(os.Environ(), append(sd.env(s), b.Env...)...)
		sd.proc, err = startProc(b, env, sd.dir)
		if err != nil {
			if i == 1 {
				_ = sides[0].proc.Close()
			}
			return Result{}, err
		}
		sides[i] = sd
	}
	a, b := sides[0], sides[1]
	pumpCtx, stopPumps := context.WithCancel(ctx)
	var pumps sync.WaitGroup
	for _, sd := range sides {
		sd.pump = newPump(sd.proc)
		pumps.Add(1)
		go func() {
			defer pumps.Done()
			sd.pump.run(pumpCtx)
		}()
	}

	var async sync.WaitGroup
	// 所有开始回放后的退出路径都关闭后端、回收请求和事件泵；先取消使等待动态 id 的请求也能结束。
	defer func() {
		cancelReplay()
		stopPumps()
		var closed sync.WaitGroup
		for _, sd := range sides {
			closed.Add(1)
			go func() {
				defer closed.Done()
				// 先关闭管道以中断可能阻塞的 Write，避免 Close 等待 writeMu 而无法取消请求。
				_ = sd.proc.stdin.Close()
				_ = sd.proc.Close()
			}()
		}
		closed.Wait()
		async.Wait()
		pumps.Wait()
	}()
	failures := make(chan error, 1)
	failure := func(fallback error) error {
		select {
		case err := <-failures:
			return err
		default:
			return fallback
		}
	}
	deltas := s.Deltas
	replied := 0 // host.reply steps sent so far
	for i, st := range s.Steps {
		if err := ctx.Err(); err != nil {
			return Result{}, failure(err)
		}
		// What the test changed in its roots before this call, on both sides.
		for len(deltas) > 0 && deltas[0].Before <= st.Step {
			for _, sd := range sides {
				if err := sd.apply(deltas[0]); err != nil {
					return Result{}, fmt.Errorf("side %s, delta %s before step %d: %w", sd.name, deltas[0].Path, deltas[0].Before, err)
				}
			}
			deltas = deltas[1:]
		}
		var both sync.WaitGroup
		both.Add(2)
		async.Add(2)
		for _, sd := range sides {
			go func() {
				defer both.Done()
				defer async.Done()
				env, err := sd.do(ctx, st, o.StepTimeout)
				sd.complete(i, env)
				if err != nil {
					select {
					case failures <- fmt.Errorf("side %s step %d %s: %w", sd.name, st.Step, st.Method, err):
					default:
					}
					cancelReplay()
				}
			}()
		}
		done := make(chan struct{})
		async.Add(1)
		go func() { defer async.Done(); both.Wait(); close(done) }()
		if st.Method == "host.reply" {
			replied++
		}
		// 普通步骤完成才发送下一步；只有已观察到等待 host.reply 的请求可以让出执行。等待超时必须终止会话，不能把后续写入提前。
		if err := waitStep(ctx, done, func() bool {
			return a.pump.hostCallCount() > replied || b.pump.hostCallCount() > replied
		}, o.stepSettle, o.stepWaitMax); err != nil {
			return Result{}, failure(fmt.Errorf("step %d %s: %w", st.Step, st.Method, err))
		}
	}
	async.Wait()
	if err := ctx.Err(); err != nil {
		return Result{}, failure(err)
	}

	// Let the jobs and watchers the steps started report what they have: until neither ring has had a new event for 300 ms, for at most five seconds.
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); {
		if err := ctx.Err(); err != nil {
			return Result{}, failure(err)
		}
		if a.pump.quietFor() > 300*time.Millisecond && b.pump.quietFor() > 300*time.Millisecond {
			break
		}
		select {
		case <-ctx.Done():
			return Result{}, failure(ctx.Err())
		case <-time.After(50 * time.Millisecond):
		}
	}
	stopPumps()

	res := Result{Steps: len(s.Steps)}
	for i, st := range s.Steps {
		na, errA := a.normalized[i], a.normErrs[i]
		nb, errB := b.normalized[i], b.normErrs[i]
		if rec, err := decodeJSON(st.Envelope); err == nil && errA == nil && replayRecordedEqual(s.Platform, st.Method, rec, na) {
			res.AsRecorded++
		} else {
			res.NotAsRecorded = append(res.NotAsRecorded, fmt.Sprintf("%d %s", st.Step, st.Method))
		}
		switch {
		case errA != nil || errB != nil:
			res.Diffs = append(res.Diffs, Diff{s.Name, st.Step, st.Method, "envelope", fmt.Sprintf("not JSON: A %v %s, B %v %s", errA, clip(a.envs[i]), errB, clip(b.envs[i]))})
		case !reflect.DeepEqual(na, nb):
			res.Diffs = append(res.Diffs, Diff{s.Name, st.Step, st.Method, "envelope", fmt.Sprintf("A %s, B %s", clip(Encode(na)), clip(Encode(nb)))})
		}
	}

	evA, dropA := a.pump.snapshot()
	evB, dropB := b.pump.snapshot()
	if dropA || dropB {
		res.Notes = append(res.Notes, fmt.Sprintf("events not compared: the ring dropped events (A %v, B %v)", dropA, dropB))
	} else {
		sa, sb := summarize(evA, a.norm), summarize(evB, b.norm)
		if !reflect.DeepEqual(sa, sb) {
			res.Diffs = append(res.Diffs, Diff{Session: s.Name, Where: "events", Detail: fmt.Sprintf("A %s, B %s", clip(Encode(sa)), clip(Encode(sb)))})
		}
	}

	var closeWG sync.WaitGroup
	exits := make([]error, 2)
	for i, sd := range sides {
		closeWG.Add(1)
		go func() {
			defer closeWG.Done()
			exits[i] = sd.proc.Close()
		}()
	}
	closeWG.Wait()
	pumps.Wait()
	if (exits[0] == nil) != (exits[1] == nil) {
		res.Diffs = append(res.Diffs, Diff{Session: s.Name, Where: "exit", Detail: fmt.Sprintf("A %v, B %v; A stderr %q, B stderr %q", exits[0], exits[1], a.proc.stderr.String(), b.proc.stderr.String())})
	}
	if exits[0] != nil && exits[1] != nil {
		res.Notes = append(res.Notes, fmt.Sprintf("both backends exited with errors: A %v, B %v", exits[0], exits[1]))
	}

	if o.Mutate != nil {
		o.Mutate(b.roots)
	}
	files, diffs := compareTrees(a.roots, b.roots, a.norm, b.norm)
	res.Files = files
	for _, d := range diffs {
		d.Session = s.Name
		res.Diffs = append(res.Diffs, d)
	}
	return res, nil
}

// placeholdersOf lists the root placeholders a session uses.
func placeholdersOf(s *Session) []string {
	seen := map[string]bool{}
	add := func(text string) {
		for _, m := range placeholderRe.FindAllString(text, -1) {
			if m != "{{repo}}" {
				seen[m] = true
			}
		}
	}
	for _, v := range s.Env {
		add(v)
	}
	for _, sd := range s.Seeds {
		add(sd.Path)
	}
	for _, d := range s.Deltas {
		add(d.Path)
	}
	for _, st := range s.Steps {
		add(string(st.Params))
		add(string(st.Envelope))
	}
	out := make([]string, 0, len(seen))
	for p := range seen {
		out = append(out, p)
	}
	sort.Strings(out)
	return out
}

func newSide(name, dir string, used []string, repo string, s *Session) (*side, error) {
	if err := os.MkdirAll(filepath.Join(dir, "sys"), 0o700); err != nil {
		return nil, err
	}
	sd := &side{name: name, dir: dir, roots: map[string]string{}, repo: repo, ids: map[string]string{}}
	sd.idCv = sync.NewCond(&sd.idMu)
	sd.normCv = sync.NewCond(&sd.normMu)
	n := len(s.Steps)
	sd.envs, sd.finished, sd.normalized, sd.normErrs = make([][]byte, n), make([]bool, n), make([]any, n), make([]error, n)
	normRoots := map[string]string{}
	for _, ph := range used {
		abs, ok := RootDir(dir, ph)
		if !ok {
			return nil, fmt.Errorf("unknown placeholder %s", ph)
		}
		sd.roots[ph] = abs
		normRoots[abs] = ph
	}
	if repo != "" {
		normRoots[repo] = "{{repo}}"
	}
	// Anything else of the side's, such as its TMPDIR, still names the side rather than A or B.
	normRoots[dir] = "{{side}}"
	// HOME always points into the side, even for a session recorded without one.
	if _, ok := sd.roots["{{home}}"]; !ok && s.Env["HOME"] == "" {
		sd.roots["{{home}}"] = filepath.Join(dir, "home")
		normRoots[sd.roots["{{home}}"]] = "{{home}}"
	}
	for _, seed := range s.Seeds {
		if err := sd.write(seed); err != nil {
			return nil, fmt.Errorf("seed %s: %w", seed.Path, err)
		}
	}
	sd.norm = NewNormalizer(normRoots)
	return sd, nil
}

// write creates a seed's directory or file on this side, in place of whatever is at its path.
func (sd *side) write(seed Seed) error {
	p := sd.expand(seed.Path)
	mode, err := strconv.ParseUint(seed.Mode, 8, 32)
	if err != nil {
		return fmt.Errorf("mode %q", seed.Mode)
	}
	info, statErr := os.Lstat(p)
	if seed.Dir {
		if statErr == nil && !info.IsDir() {
			if err := os.Remove(p); err != nil {
				return err
			}
		}
		if err := os.MkdirAll(p, 0o700); err != nil {
			return err
		}
		return os.Chmod(p, os.FileMode(mode))
	}
	var data []byte
	if seed.Text != nil {
		data = []byte(sd.expand(*seed.Text))
	} else if data, err = base64.StdEncoding.DecodeString(seed.B64); err != nil {
		return err
	}
	if statErr == nil && info.IsDir() {
		if err := os.RemoveAll(p); err != nil {
			return err
		}
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return err
	}
	if err := os.WriteFile(p, data, os.FileMode(mode)); err != nil {
		return err
	}
	return os.Chmod(p, os.FileMode(mode))
}

// apply makes one delta on this side.
func (sd *side) apply(d Delta) error {
	if d.Removed {
		return os.RemoveAll(sd.expand(d.Path))
	}
	return sd.write(Seed{Path: d.Path, Mode: d.Mode, Dir: d.Dir, Text: d.Text, B64: d.B64})
}

// expand replaces root placeholders in text by this side's directories.
func (sd *side) expand(text string) string {
	return placeholderRe.ReplaceAllStringFunc(text, func(ph string) string {
		if ph == "{{repo}}" {
			return sd.repo
		}
		if abs, ok := sd.roots[ph]; ok {
			return abs
		}
		return ph
	})
}

// env is the session's environment on this side, with HOME and TMPDIR inside it.
func (sd *side) env(s *Session) []string {
	keys := make([]string, 0, len(s.Env))
	for k := range s.Env {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := []string{"TMPDIR=" + filepath.Join(sd.dir, "sys")}
	if s.Env["HOME"] == "" {
		out = append(out, "HOME="+sd.roots["{{home}}"])
	}
	for _, k := range keys {
		out = append(out, k+"="+sd.expand(s.Env[k]))
	}
	return out
}

func (sd *side) setID(key, id string) {
	sd.idMu.Lock()
	sd.ids[key] = id
	sd.idCv.Broadcast()
	sd.idMu.Unlock()
}

func (sd *side) waitID(ctx context.Context, key string) (string, error) {
	stop := context.AfterFunc(ctx, func() {
		sd.idMu.Lock()
		sd.idCv.Broadcast()
		sd.idMu.Unlock()
	})
	defer stop()
	sd.idMu.Lock()
	defer sd.idMu.Unlock()
	for {
		if id, ok := sd.ids[key]; ok {
			if id == "" {
				return "", fmt.Errorf("%s issued no id", key)
			}
			return id, nil
		}
		if ctx.Err() != nil {
			return "", fmt.Errorf("waiting for %s: %w", key, ctx.Err())
		}
		sd.idCv.Wait()
	}
}

// complete records step i's envelope and normalises every finished step not yet normalised, in step order.
func (sd *side) complete(i int, env []byte) {
	sd.normMu.Lock()
	defer sd.normMu.Unlock()
	sd.envs[i], sd.finished[i] = env, true
	for sd.fed < len(sd.envs) && sd.finished[sd.fed] {
		sd.normalized[sd.fed], sd.normErrs[sd.fed] = sd.norm.JSON(sd.envs[sd.fed])
		sd.fed++
	}
	sd.normCv.Broadcast()
}

// randomID waits until this side's envelopes have issued the kth random id of class and returns it.
func (sd *side) randomID(ctx context.Context, class string, k int) (string, error) {
	stop := context.AfterFunc(ctx, func() {
		sd.normMu.Lock()
		sd.normCv.Broadcast()
		sd.normMu.Unlock()
	})
	defer stop()
	sd.normMu.Lock()
	defer sd.normMu.Unlock()
	for {
		if raw, ok := sd.norm.Raw(class, k); ok {
			return raw, nil
		}
		if ctx.Err() != nil {
			return "", fmt.Errorf("waiting for %s %d: %w", class, k, ctx.Err())
		}
		sd.normCv.Wait()
	}
}

// expandIDs replaces the random id placeholders in text by this side's ids.
func (sd *side) expandIDs(ctx context.Context, text string) (string, error) {
	var errs error
	out := randomPlaceholderRe.ReplaceAllStringFunc(text, func(ph string) string {
		m := randomPlaceholderRe.FindStringSubmatch(ph)
		k, _ := strconv.Atoi(m[2])
		raw, err := sd.randomID(ctx, m[1], k)
		if err != nil {
			errs = errors.Join(errs, err)
			return ph
		}
		return raw
	})
	return out, errs
}

// params turns a step's params into this side's: root placeholders become its directories, id placeholders the ids its backend issued.
func (sd *side) params(ctx context.Context, raw json.RawMessage) ([]byte, error) {
	v, err := decodeJSON(raw)
	if err != nil {
		return nil, err
	}
	var werr error
	var walk func(v any) any
	walk = func(v any) any {
		switch x := v.(type) {
		case map[string]any:
			out := make(map[string]any, len(x))
			for k, e := range x {
				key, err := sd.expandIDs(ctx, sd.expand(k))
				if err != nil {
					werr = errors.Join(werr, err)
				}
				out[key] = walk(e)
			}
			return out
		case []any:
			out := make([]any, len(x))
			for i, e := range x {
				out[i] = walk(e)
			}
			return out
		case string:
			m := idPlaceholderRe.FindStringSubmatch(x)
			if m == nil {
				out, err := sd.expandIDs(ctx, sd.expand(x))
				if err != nil {
					werr = errors.Join(werr, err)
				}
				return out
			}
			n, _ := strconv.Atoi(m[2])
			var id string
			var err error
			switch m[1] {
			case "job@":
				id, err = sd.waitID(ctx, "job@"+m[2])
			case "watch@":
				id, err = sd.waitID(ctx, "watch@"+m[2])
			case "call#":
				var num json.Number
				num, err = sd.pump.hostCall(ctx, n)
				id = num.String()
			}
			if err != nil {
				werr = errors.Join(werr, err)
				return x
			}
			return json.Number(id)
		}
		return v
	}
	v = walk(v)
	if werr != nil {
		return nil, werr
	}
	return Encode(v), nil
}

// do 执行一侧的步骤，返回信封与独立错误；传输和超时错误必须终止会话，不能当作业务响应推进。录制已经完成的 job.result 会在任务仍 pending 时重试。
func (sd *side) do(ctx context.Context, st Step, timeout time.Duration) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	env, err := sd.call(ctx, st)
	if err != nil {
		env = harnessError(err)
	}
	switch st.Method {
	case "job.start":
		id, _ := okMember(env, "job")
		sd.setID(fmt.Sprintf("job@%d", st.Step), id)
	case "events.watch":
		id, _ := okMember(env, "watch")
		sd.setID(fmt.Sprintf("watch@%d", st.Step), id)
	}
	return env, err
}

func (sd *side) call(ctx context.Context, st Step) ([]byte, error) {
	params, err := sd.params(ctx, st.Params)
	if err != nil {
		return nil, err
	}
	for {
		env, err := sd.proc.Call(ctx, st.Method, params)
		if err != nil {
			return nil, err
		}
		if st.Method != "job.result" || envelopeCode(env) != "dispatch_job_pending" {
			return env, nil
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(10 * time.Millisecond):
		}
	}
}

// stepSettle 是检查待回复 host.call 前的稳定窗口；普通步骤不设额外的 30 秒上限，避免误拒本来允许 40 秒的 Linux 状态查询。
const stepSettle = time.Second

// waitStep 只在请求完成或发现待回复 host.call 时成功；context 取消及普通步骤超时都返回错误。
func waitStep(ctx context.Context, done <-chan struct{}, blocked func() bool, settleAfter, waitMax time.Duration) error {
	settle := time.NewTimer(settleAfter)
	defer settle.Stop()
	select {
	case <-done:
		return ctx.Err()
	case <-ctx.Done():
		return ctx.Err()
	case <-settle.C:
	}
	var limit <-chan time.Time
	if waitMax > 0 {
		timer := time.NewTimer(waitMax - settleAfter)
		defer timer.Stop()
		limit = timer.C
	}
	tick := time.NewTicker(20 * time.Millisecond)
	defer tick.Stop()
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		if blocked() {
			return nil
		}
		select {
		case <-done:
			return ctx.Err()
		case <-ctx.Done():
			return ctx.Err()
		case <-limit:
			return fmt.Errorf("waiting for step completion: %w", context.DeadlineExceeded)
		case <-tick.C:
		}
	}
}

func harnessError(err error) []byte {
	b, _ := json.Marshal(map[string]any{"ok": false, "error": "difftest", "detail": err.Error()})
	return b
}

// summary is a backend's events reduced to what does not depend on timing: the host calls in the order they were made; per job its completion, its last progress, its deltas in order and its other events; and the set of other events. Progress the ring coalesces and the order of events of different jobs depend on how fast each side polled, so they are left out.
type summary struct {
	HostCalls []any            `json:"host_calls"`
	Jobs      map[string]*jobs `json:"jobs"`
	Other     []string         `json:"other"`
}

type jobs struct {
	Done     any    `json:"done"`
	Progress any    `json:"progress"`
	Deltas   string `json:"deltas"`
	Other    []any  `json:"other"`
}

func summarize(events []event, n *Normalizer) summary {
	s := summary{HostCalls: []any{}, Jobs: map[string]*jobs{}, Other: []string{}}
	other := map[string]bool{}
	for _, e := range events {
		data, err := n.JSON(e.Data)
		if err != nil {
			data = string(e.Data)
		}
		if e.Job == "" {
			if e.Type == "host.call" {
				s.HostCalls = append(s.HostCalls, data)
				continue
			}
			other[string(Encode(map[string]any{"type": e.Type, "data": data}))] = true
			continue
		}
		key := fmt.Sprint(n.Value("job", e.Job))
		j := s.Jobs[key]
		if j == nil {
			j = &jobs{Other: []any{}}
			s.Jobs[key] = j
		}
		switch e.Type {
		case "job.done":
			j.Done = data
		case "job.progress":
			j.Progress = data
		case "job.delta":
			var d struct {
				Text string `json:"text"`
			}
			if json.Unmarshal(e.Data, &d) == nil {
				j.Deltas += d.Text
			}
		default:
			j.Other = append(j.Other, map[string]any{"type": e.Type, "data": data})
		}
	}
	for k := range other {
		s.Other = append(s.Other, k)
	}
	sort.Strings(s.Other)
	return s
}

func clip(b []byte) string {
	const max = 600
	if len(b) > max {
		return string(b[:max]) + "..."
	}
	return string(b)
}
