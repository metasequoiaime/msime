package wire

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"sync"
	"time"
)

// Handler answers one method. A returned *Error becomes a failed envelope with its code and extra members; any other error becomes {"ok":false,"error":err.Error()}. A json.RawMessage value is sent as it is.
type Handler func(ctx context.Context, params json.RawMessage) (any, error)

// JobHandler runs a method that reports progress or can be cancelled. Started with job.start it runs on a goroutine of its own, its context cancelled by job.cancel; called directly it runs on the caller's goroutine with a Job whose events go nowhere, as a Rust method called without a JobCtx.
type JobHandler func(job *Job, params json.RawMessage) (any, error)

// Options configure New.
type Options struct {
	// SettingsHost 是本进程实现的设置宿主版本；nil 保持无设置宿主的描述。
	SettingsHost *int
	// AfterCall 在实际处理器完成后执行，包括异步任务；适配方法不重复执行它。
	AfterCall func(context.Context, string, []byte, []byte) []byte
	// Platform is what dispatch.describe reports; "go" when empty.
	Platform string
	// RingCapacity is how many events the core keeps; RingCapacity when 0.
	RingCapacity int
	// IDTag is ORed into every job id and host call id the core issues, so a caller that also talks to another core (core/router in front of the Rust core) can tell whose id it holds. It must be a single bit no higher than bit 52, so every id stays within MaxU53; 0 issues plain ids.
	IDTag uint64
}

type method struct {
	desc         Method
	fn           Handler
	job          JobHandler
	cancelPolicy CancelPolicy
}

// Core is a registry of Go handlers serving wire contract v1, with the adapter methods (events.poll, job.*, host.*, dispatch.describe) served by the core itself. It implements the Transport shape of apps/settings-nsgo (Call and Close). Its zero value is not usable; call New.
type Core struct {
	platform     string
	tag          uint64
	settingsHost *int
	afterCall    func(context.Context, string, []byte, []byte) []byte

	mu         sync.Mutex
	cond       *sync.Cond // signalled on every ring change and on close
	methods    map[string]method
	ring       *ring
	closed     bool
	closeHooks []func()
	closeDone  chan struct{}

	jobs jobs
	host hostRPC
}

// Core 自己提供的适配方法与 Rust dispatcher 的描述一致（crates/host-api/src/dispatch/{events,jobs,host_rpc,mod}.rs）。events.watch 和 events.unwatch 是普通处理器，因此 Go 服务可以拥有监视器，而 events.poll 继续由 Core 作为适配方法提供。
var adapters = []Method{
	{Name: "dispatch.describe", Shape: ShapeVoid},
	{Name: "events.poll", Shape: ShapeMulti, Args: []Arg{{"after", EncU64}, {"max", EncU64}, {"wait_ms", EncU64}}},
	{Name: "host.reply", Shape: ShapeMulti, Args: []Arg{{"call", EncU64}, {"result", EncJSON}, {"error", EncOptText}}},
	{Name: "host.serve", Shape: ShapeMulti, Args: []Arg{{"ops", EncJSON}}},
	{Name: "host.unserve", Shape: ShapeMulti, Args: []Arg{{"ops", EncJSON}}},
	{Name: "job.cancel", Shape: ShapeMulti, Args: []Arg{{"job", EncU64}}},
	{Name: "job.result", Shape: ShapeMulti, Args: []Arg{{"job", EncU64}}},
	{Name: "job.start", Shape: ShapeMulti, Args: []Arg{{"method", EncText}, {"params", EncJSON}, {"request_id", EncOptText}}},
}

// IsAdapter reports whether name is an adapter method a Core serves itself.
func IsAdapter(name string) bool {
	for _, m := range adapters {
		if m.Name == name {
			return true
		}
	}
	return false
}

// New returns a core offering only the adapter methods; add the rest with Handle and HandleJob.
func New(opts Options) *Core {
	if opts.IDTag != 0 && (opts.IDTag&(opts.IDTag-1) != 0 || opts.IDTag > 1<<52) {
		panic(fmt.Sprintf("wire: IDTag %#x is not a single bit no higher than bit 52", opts.IDTag))
	}
	capacity := opts.RingCapacity
	if capacity <= 0 {
		capacity = RingCapacity
	}
	platform := opts.Platform
	if platform == "" {
		platform = "go"
	}
	c := &Core{
		platform: platform,
		tag:      opts.IDTag,
		methods:  map[string]method{},
		ring:     newRing(capacity),
	}
	if opts.SettingsHost != nil {
		version := *opts.SettingsHost
		c.settingsHost = &version
	}
	c.afterCall = opts.AfterCall
	c.cond = sync.NewCond(&c.mu)
	c.jobs.init()
	c.host.init()
	return c
}

// Handle 注册 Spec 描述的同步方法。Job 默认为 never，允许作为 job.start 启动的方法会在独立 goroutine 中运行。CancelPolicy 可为方法定义按请求变化的取消确认方式。
func (c *Core) Handle(m Method, fn Handler) {
	if m.Job == "" {
		m.Job = JobNever
	}
	policy := m.CancelPolicy
	m.CancelPolicy = nil
	c.register(method{desc: normalize(m), fn: fn, cancelPolicy: policy})
}

// HandleJob registers a method that runs as a job: job allowed unless m says required, and cancelled cooperatively through the job's context.
func (c *Core) HandleJob(m Method, fn JobHandler) {
	if m.Job == "" || m.Job == JobNever {
		m.Job = JobAllowed
	}
	if len(m.Cancel) == 0 || string(m.Cancel) == "null" {
		m.Cancel = json.RawMessage(`"cooperative"`)
	}
	policy := m.CancelPolicy
	m.CancelPolicy = nil
	c.register(method{desc: normalize(m), job: fn, cancelPolicy: policy})
}

// normalize fills what dispatch.describe always reports.
func normalize(m Method) Method {
	if m.Shape == "" {
		m.Shape = ShapeBuf
	}
	if m.Ret == "" {
		m.Ret = "envelope"
	}
	if len(m.Cancel) == 0 {
		m.Cancel = json.RawMessage("null")
	}
	return m
}

func (c *Core) register(m method) {
	if IsAdapter(m.desc.Name) {
		panic("wire: " + m.desc.Name + " is an adapter method the core serves itself")
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.methods[m.desc.Name] = m
}

// Has reports whether a handler is registered for name.
func (c *Core) Has(name string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	_, ok := c.methods[name]
	return ok
}

// Lookup returns the description of the registered method name.
func (c *Core) Lookup(name string) (Method, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	m, ok := c.methods[name]
	return m.desc, ok
}

// Describe returns what dispatch.describe answers: the contract versions, the platform and every method, adapters included, sorted by name.
func (c *Core) Describe() Describe {
	c.mu.Lock()
	ms := make([]Method, 0, len(c.methods)+len(adapters))
	for _, m := range c.methods {
		ms = append(ms, m.desc)
	}
	c.mu.Unlock()
	for _, m := range adapters {
		ms = append(ms, normalize(m))
	}
	for i := range ms {
		if ms[i].Job == "" {
			ms[i].Job = JobNever
		}
	}
	sort.Slice(ms, func(i, j int) bool { return ms[i].Name < ms[j].Name })
	var settingsHost *int
	if c.settingsHost != nil {
		version := *c.settingsHost
		settingsHost = &version
	}
	return Describe{ABI: ABI, Dispatch: Dispatch, Platform: c.platform, SettingsHost: settingsHost, Methods: ms}
}

// Emit enqueues an event of eventType with data, as the Rust emit_event does, waking every waiting poll.
func (c *Core) Emit(eventType string, data any) { c.emit(eventType, 0, mustJSON(data)) }

func (c *Core) emit(eventType string, job uint64, data json.RawMessage) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return
	}
	c.pushLocked(eventType, job, data)
}

// pushLocked pushes an event the way its type asks: a progress coalesces, a done first forgets the job's progress.
func (c *Core) pushLocked(eventType string, job uint64, data json.RawMessage) {
	switch {
	case eventType == EventJobProgress && job != 0:
		c.ring.pushProgress(job, data)
	case eventType == EventJobDone && job != 0:
		c.ring.finish(job)
		c.ring.push(eventType, job, data)
	default:
		c.ring.push(eventType, job, data)
	}
	c.cond.Broadcast()
}

// Forward appends events another core's ring returned, in their order and under this ring's numbering, keeping their type, job and data. When that ring reported dropped, the loss is recorded first, so a poll from before it is told dropped as well. It is how core/router makes this ring the one events.poll reads while the Rust core still emits events of its own.
func (c *Core) Forward(events []Event, dropped bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return
	}
	if dropped {
		c.ring.lost()
		c.cond.Broadcast()
	}
	for _, ev := range events {
		c.pushLocked(ev.Type, ev.Job, ev.Data)
	}
}

// Close wakes every waiting poll, cancels running jobs, fails waiting host calls with host_unavailable and makes later calls fail with ErrClosed.
func (c *Core) Close() error {
	c.mu.Lock()
	if c.closed {
		done := c.closeDone
		c.mu.Unlock()
		<-done
		return nil
	}
	c.closed = true
	c.closeDone = make(chan struct{})
	hooks := c.closeHooks
	c.closeHooks = nil
	c.cond.Broadcast()
	c.mu.Unlock()
	c.jobs.closeAll()
	c.host.closeAll()
	for _, hook := range hooks {
		hook()
	}
	close(c.closeDone)
	return nil
}

// Call implements the Transport shape: it answers method with params (nil is JSON null) and returns the envelope.
func (c *Core) Call(ctx context.Context, name string, params []byte) ([]byte, error) {
	c.mu.Lock()
	closed := c.closed
	c.mu.Unlock()
	if closed {
		return nil, ErrClosed
	}
	if len(params) == 0 {
		params = []byte("null")
	}
	value, err := c.dispatch(ctx, name, params)
	if err != nil {
		return EncodeErr(err), nil
	}
	if raw, ok := value.(envelopeValue); ok {
		return raw, nil
	}
	return EncodeOK(value), nil
}

// envelopeValue is a complete envelope a dispatch step already built, returned as it is (job.result splices the callee's envelope into its value).
type envelopeValue []byte

func (c *Core) dispatch(ctx context.Context, name string, params json.RawMessage) (any, error) {
	switch name {
	case "dispatch.describe":
		if !takesNoParams(params) {
			return nil, InvalidParams(name, "describe takes no params")
		}
		return c.Describe(), nil
	case "events.poll":
		return c.poll(ctx, params)
	case "job.start":
		return c.startJob(params)
	case "job.result":
		return c.jobResult(params)
	case "job.cancel":
		return c.cancelJob(params)
	case "host.serve":
		return c.host.serve(params)
	case "host.unserve":
		return c.host.unserve(params)
	case "host.reply":
		return c.host.reply(params)
	}
	c.mu.Lock()
	m, ok := c.methods[name]
	c.mu.Unlock()
	if !ok {
		return nil, Fail(CodeUnknownMethod, map[string]any{"method": name})
	}
	if m.desc.Job == JobRequired {
		return nil, Fail(CodeRequiresJob, map[string]any{"method": name})
	}
	return c.runWithPost(ctx, m, &Job{core: c, ctx: ctx}, params)
}

// run calls m's handler, turning a panic into the internal failure every Rust export answers a panic with.
func run(ctx context.Context, m method, job *Job, params json.RawMessage) (value any, err error) {
	defer func() {
		if r := recover(); r != nil {
			value, err = nil, Fail(CodeInternal, nil)
		}
	}()
	if m.job != nil {
		return m.job(job, params)
	}
	return m.fn(context.WithValue(ctx, jobContextKey{}, job), params)
}

func takesNoParams(params json.RawMessage) bool {
	var v any
	if json.Unmarshal(params, &v) != nil {
		return false
	}
	switch p := v.(type) {
	case nil:
		return true
	case map[string]any:
		return len(p) == 0
	}
	return false
}

// poll answers events.poll {after, max?: 1..256 = 64, wait_ms?: 0..25000 = 0} with {events, next, dropped}, waiting up to wait_ms for an event, ctx's end or the core's close.
func (c *Core) poll(ctx context.Context, params json.RawMessage) (any, error) {
	const name = "events.poll"
	var p struct {
		After  u53     `json:"after"`
		Max    *uint64 `json:"max"`
		WaitMS *uint64 `json:"wait_ms"`
	}
	if err := decodeParams(name, params, &p); err != nil {
		return nil, err
	}
	if err := p.After.require(name, "after"); err != nil {
		return nil, err
	}
	limit := uint64(DefaultPollEvents)
	if p.Max != nil {
		limit = *p.Max
	}
	if limit < 1 || limit > MaxPollEvents {
		return nil, InvalidParams(name, "max must be from 1 to 256")
	}
	var wait uint64
	if p.WaitMS != nil {
		wait = *p.WaitMS
	}
	if wait > MaxPollWaitMS {
		return nil, InvalidParams(name, "wait_ms must be from 0 to 25000")
	}
	deadline := time.Now().Add(time.Duration(wait) * time.Millisecond)
	wake := func() {
		c.mu.Lock()
		c.cond.Broadcast()
		c.mu.Unlock()
	}
	stop := context.AfterFunc(ctx, wake)
	defer stop()
	timer := time.AfterFunc(time.Until(deadline), wake)
	defer timer.Stop()
	c.mu.Lock()
	defer c.mu.Unlock()
	for {
		if out, ok := c.ring.collect(p.After.v, int(limit)); ok {
			return out, nil
		}
		if c.closed || ctx.Err() != nil || !time.Now().Before(deadline) {
			return Poll{Events: []Event{}, Next: p.After.v}, nil
		}
		c.cond.Wait()
	}
}

// String describes the core's state for test failures.
func (c *Core) String() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return fmt.Sprintf("wire.Core{seq: %d, events: %d, methods: %d}", c.ring.lastSeq, len(c.ring.events), len(c.methods))
}
