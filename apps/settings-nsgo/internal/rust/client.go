// Package rust is the settings app's only way into the Rust core: one generic entry, msime_client_call(method, params), reached over a per-platform Transport, with long-running work as jobs and Rust-to-Go traffic as events from a long-polling pump (wire contract v1, design section 2.6).
//
// Calls block, so they must never run on the NSGo graph goroutine: Client.Call, Client.Start and Job.Wait return ErrGraphGoroutine there. Pages read through core.NewResource, whose fetcher runs on a goroutine of its own, and write through Do, which posts the result back to the graph.
package rust

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"sync"
	"sync/atomic"
	"time"

	"github.com/nsgo-dev/nsgo/core"

	"msime/core/account"
	"msime/core/svc"
	"msime/settings-nsgo/internal/hostenv"
)

// Poster runs a function on the graph goroutine later; *core.Scope is one.
type Poster interface {
	Post(fn func())
}

// Options configure NewClient.
type Options struct {
	// Graph runs event handlers and job listeners on the graph goroutine. Required.
	Graph Poster
	// GraphGoroutine is the graph goroutine's id when the caller already knows it (Connect records it on the graph itself); 0 has NewClient learn it through Graph.Post.
	GraphGoroutine uint64
	// SessionStore is the mobile host's registered account session store, injected into store:true methods; 0 on desktop.
	SessionStore uint64
	// PollWait is the events.poll long-poll wait, 25 s when 0.
	PollWait time.Duration
}

// defaultPollWait is the longest wait events.poll accepts.
const defaultPollWait = 25 * time.Second

// Client is a connection to the Rust core. Its methods are safe for concurrent use.
type Client struct {
	t        Transport
	graph    Poster
	graphID  atomic.Uint64
	store    atomic.Uint64
	pollWait time.Duration

	desc    Describe
	methods map[string]Method

	ctx    context.Context
	cancel context.CancelFunc
	closed atomic.Bool
	pumped chan struct{}

	mu       sync.Mutex
	handlers map[string][]*handler
	jobs     map[uint64]*Job
	early    map[uint64][]Event // job events that arrived while a Start was in flight, before it registered its job
	earlyN   int
	starting int // Starts between sending job.start and registering their job
	hostOps  map[string]HostFunc

	serveMu sync.Mutex // serializes host.serve so the last call always carries every op

	watchMu sync.Mutex          // held across events.watch and events.unwatch calls, so Close's withdrawal sees every watch that reached the core
	watches map[uint64]struct{} // watches this client started and has not ended; written under watchMu and mu, so either lock reads it
}

// HostFunc serves one op of a host.call the Rust side makes (host_call), such as open_url {url}. It runs on a goroutine of its own; its result is sent back with host.reply.
type HostFunc func(ctx context.Context, data json.RawMessage) (any, error)

type handler struct {
	fn      func(Event)
	stopped atomic.Bool
}

// Open 连接 env 指定的 stdio bridge 或平台传输。原生桌面传输需先完成宿主初始化。
// 调用会阻塞，须在图 goroutine 之外执行，或使用 Connect。root 应比所有页面更早创建并更晚销毁。
func Open(ctx context.Context, root *core.Scope, env hostenv.Env) (*Client, error) {
	return open(ctx, root, env, 0)
}

func open(ctx context.Context, root *core.Scope, env hostenv.Env, graphID uint64) (*Client, error) {
	if env.CoreSocket != "" {
		return openCoreSocket(ctx, root, env, graphID)
	}
	if env.Bridge != "" {
		transport, err := openStdio(env.Bridge)
		if err != nil {
			return nil, err
		}
		// 外部 bridge 持有自己的宿主参数和路由。应用直接使用它声明的方法。
		client, err := NewClient(ctx, transport, Options{Graph: root, GraphGoroutine: graphID, SessionStore: env.SessionStore})
		if err != nil {
			_ = transport.Close()
		}
		return client, err
	}
	transport, err := platformTransport(env, root)
	if err != nil {
		return nil, err
	}
	return gocoreOpen(ctx, root, env, graphID, transport)
}

// gocoreOpen runs a client over the transport open chose, which it closes on failure. A transport that needs msime_settings_host_init (the desktop library) has core/svc initialized first with the request the library then gets, so the Go core is set up before the router exists and before any routed call, and an invalid request fails as the library fails it, without reaching the library. The router then stands in front of t with the Go areas registered (routed), and the library is initialized through it.
func gocoreOpen(ctx context.Context, graph Poster, env hostenv.Env, graphID uint64, t Transport) (*Client, error) {
	_, initializes := t.(initializer)
	var initParams []byte
	if initializes {
		var err error
		if initParams, err = gocoreInitParams(env); err != nil {
			_ = t.Close()
			return nil, err
		}
		if err := gocoreCheckInit(svc.Init(initParams)); err != nil {
			_ = t.Close()
			return nil, err
		}
	}
	setup := gocoreSetupFor(initializes)
	if source, ok := t.(interface {
		WubiCodesEngine() svc.WubiCodesEngine
	}); ok {
		setup.wubiCodesEngine = source.WubiCodesEngine()
	}
	if source, ok := t.(interface {
		PersonalDictionaryEngine() svc.PersonalDictionaryEngine
	}); ok {
		setup.personalDictionaryEngine = source.PersonalDictionaryEngine()
	}
	if source, ok := t.(interface {
		PersonalDictionaryRequestEngine() svc.PersonalDictionaryRequestEngine
	}); ok {
		setup.personalDictionaryRequest = source.PersonalDictionaryRequestEngine()
	}
	if source, ok := t.(interface {
		PersonalDictionarySyncEngine() svc.PersonalDictionarySyncEngine
	}); ok {
		setup.personalDictionarySync = source.PersonalDictionarySyncEngine()
	}
	if source, ok := t.(interface {
		AcquireMaintenanceLease(string, string, time.Duration) (io.Closer, error)
	}); ok {
		setup.maintenance = source.AcquireMaintenanceLease
	}
	if source, ok := t.(interface{ E2EEngine() account.E2ECodec }); ok {
		setup.e2eCodec = source.E2EEngine()
	}
	if source, ok := t.(interface {
		VoiceHotwordsEngine() svc.VoiceHotwordsEngine
	}); ok {
		setup.voiceHotwordsEngine = source.VoiceHotwordsEngine()
	}
	if source, ok := t.(interface {
		DictionaryRequestEngine() svc.DictionaryRequestEngine
	}); ok {
		setup.dictionaryRequestEngine = source.DictionaryRequestEngine()
	}
	if source, ok := t.(interface {
		DictionaryRequestJSONEngine() svc.DictionaryRequestJSONEngine
	}); ok {
		setup.dictionaryRequestJSON = source.DictionaryRequestJSONEngine()
	}
	if source, ok := t.(interface {
		DictionaryImportEntriesEngine() svc.DictionaryImportEntriesEngine
	}); ok {
		setup.dictionaryImportEntries = source.DictionaryImportEntriesEngine()
	}
	if source, ok := t.(interface {
		DictionaryCollectionsEngine() svc.DictionaryCollectionsEngine
	}); ok {
		setup.dictionaryCollections = source.DictionaryCollectionsEngine()
	}
	if source, ok := t.(interface {
		UserWordsMirrorEngine() svc.UserWordsMirrorEngine
	}); ok {
		setup.userWordsMirror = source.UserWordsMirrorEngine()
	}
	if source, ok := t.(interface {
		CommunityEngine() svc.CommunityEngine
	}); ok {
		setup.community = source.CommunityEngine()
	}
	if source, ok := t.(interface {
		LocalTranslationEngine() svc.LocalTranslationEngine
	}); ok {
		setup.localTranslationEngine = source.LocalTranslationEngine()
	}
	if source, ok := t.(interface {
		SessionStoreEngine() svc.SessionStoreEngine
	}); ok {
		setup.sessionStoreEngine = source.SessionStoreEngine()
	}
	if source, ok := t.(interface {
		CloudDictionaryEngine() svc.CloudDictionaryEngine
	}); ok {
		setup.cloudDictionary = source.CloudDictionaryEngine()
	}
	if source, ok := t.(interface {
		CloudSyncEngine() svc.CloudSyncEngine
	}); ok {
		setup.cloudSync = source.CloudSyncEngine()
	}
	if source, ok := t.(interface {
		AccountGlossEngine() svc.AccountGlossEngine
	}); ok {
		setup.accountGloss = source.AccountGlossEngine()
	}
	if source, ok := t.(interface {
		AccountNameEngine() svc.AccountNameEngine
	}); ok {
		setup.accountName = source.AccountNameEngine()
	}
	if source, ok := t.(interface {
		CommonPhrasesEngine() svc.CommonPhrasesEngine
	}); ok {
		setup.commonPhrases = source.CommonPhrasesEngine()
	}
	if source, ok := t.(interface {
		AccountIOSSettingsEngine() svc.AccountIOSSettingsEngine
	}); ok {
		setup.accountIOSSettings = source.AccountIOSSettingsEngine()
	}
	if source, ok := t.(interface {
		DictionaryMutationEngine() svc.DictionaryMutationEngine
	}); ok {
		setup.dictionaryMutationEngine = source.DictionaryMutationEngine()
	}
	if source, ok := t.(interface {
		ScriptModuleValidator() svc.ScriptModuleValidator
	}); ok {
		setup.scriptModuleValidator = source.ScriptModuleValidator()
	}
	if source, ok := t.(interface {
		SnapshotProcessor() svc.SnapshotProcessor
	}); ok {
		setup.snapshotProcessor = source.SnapshotProcessor()
	}
	if source, ok := t.(interface {
		SnapshotQueueEngine() svc.SnapshotQueueEngine
	}); ok {
		setup.snapshotQueueEngine = source.SnapshotQueueEngine()
	}
	if source, ok := t.(interface {
		SnapshotVersionReader() svc.SnapshotVersionReader
	}); ok {
		setup.snapshotVersionReader = source.SnapshotVersionReader()
	}
	if source, ok := t.(interface {
		TranslationGlossSaver() svc.TranslationGlossSaver
	}); ok {
		setup.translationGlossSaver = source.TranslationGlossSaver()
	}
	if source, ok := t.(interface {
		CandidateGlossProcessor() svc.CandidateGlossProcessor
	}); ok {
		setup.candidateGlossProcessor = source.CandidateGlossProcessor()
	}
	if source, ok := t.(interface {
		EmojiCatalogEngine() svc.EmojiCatalogEngine
	}); ok {
		setup.emojiCatalogEngine = source.EmojiCatalogEngine()
	}
	if source, ok := t.(interface {
		EnglishCompletionsEngine() svc.EnglishCompletionsEngine
	}); ok {
		setup.englishCompletionsEngine = source.EnglishCompletionsEngine()
	}
	if source, ok := t.(interface {
		PronunciationEngine() svc.PronunciationEngine
	}); ok {
		setup.pronunciationEngine = source.PronunciationEngine()
	}
	if source, ok := t.(interface {
		HandwritingEngine() svc.HandwritingEngine
	}); ok {
		setup.handwritingEngine = source.HandwritingEngine()
	}
	if source, ok := t.(interface {
		GlossBreakdownEngine() svc.GlossBreakdownEngine
	}); ok {
		setup.glossBreakdownEngine = source.GlossBreakdownEngine()
	}
	if source, ok := t.(interface {
		LearnedTranslationEngine() svc.LearnedTranslationEngine
	}); ok {
		setup.learnedTranslationEngine = source.LearnedTranslationEngine()
	}
	if source, ok := t.(interface {
		DictionaryHansEngine() svc.DictionaryHansEngine
	}); ok {
		setup.dictionaryHansEngine = source.DictionaryHansEngine()
	}
	if source, ok := t.(interface{ RustHooks() bool }); ok {
		setup.rustHooks = source.RustHooks()
	}
	t, err := routed(t, setup)
	if err != nil {
		return nil, err
	}
	if in, ok := t.(initializer); ok {
		if err := initHost(ctx, in, initParams); err != nil {
			_ = t.Close()
			return nil, err
		}
	}
	c, err := NewClient(ctx, t, Options{Graph: graph, GraphGoroutine: graphID, SessionStore: env.SessionStore})
	if err != nil {
		_ = t.Close()
		return nil, err
	}
	return c, nil
}

// gocoreInitParams is msime_settings_host_init's request, {platform, edition, host_options_path}; an empty edition or path is sent as null so the library resolves its own.
func gocoreInitParams(env hostenv.Env) ([]byte, error) {
	return json.Marshal(map[string]any{
		"platform":          env.Platform,
		"edition":           nullable(env.Edition),
		"host_options_path": nullable(env.HostOptions),
	})
}

// initHost calls msime_settings_host_init with params (gocoreInitParams).
func initHost(ctx context.Context, in initializer, params []byte) error {
	raw, err := in.Init(ctx, params)
	if err != nil {
		return err
	}
	return gocoreCheckInit(raw)
}

// gocoreCheckInit turns msime_settings_host_init's answer, the library's or svc.Init's, into open's error, so a request either of them refuses reaches the page as the same error.
func gocoreCheckInit(raw []byte) error {
	e, err := parseEnvelope(raw)
	if err != nil {
		return err
	}
	if !e.OK {
		return fmt.Errorf("rust: msime_settings_host_init: %w", e.Err)
	}
	return nil
}

func nullable(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// Connect opens a client off the graph goroutine and reports the result on it. Call it on the graph goroutine with the app's root scope: it records that goroutine for the ErrGraphGoroutine check and closes the client when cx is disposed. The guard belongs to cx itself, not to whichever owner runs when Connect is called, so a retry pressed in a view that the press then replaces still gets its done.
func Connect(cx *core.Scope, env hostenv.Env, done func(*Client, error)) {
	id := goid()
	var mu sync.Mutex
	var opened *Client
	disposed := false
	// Cleanup attaches to the running owner (core.Scope.Cleanup), which in a press handler is the pressed node's; Run makes it cx.
	cx.Run(func() {
		cx.Cleanup(func() {
			mu.Lock()
			disposed = true
			c := opened
			mu.Unlock()
			if c != nil {
				_ = c.Close()
			}
		})
	})
	go func() {
		c, err := open(context.Background(), cx, env, id)
		mu.Lock()
		if disposed {
			mu.Unlock()
			if c != nil {
				_ = c.Close()
			}
			return
		}
		opened = c
		mu.Unlock()
		cx.Post(func() { done(c, err) })
	}()
}

// NewClient runs a client over t: it reads dispatch.describe, checks the contract versions and starts the event pump. Tests pass in-memory transports; Open passes the platform's.
func NewClient(ctx context.Context, t Transport, opts Options) (*Client, error) {
	if opts.Graph == nil {
		return nil, errors.New("rust: Options.Graph is required")
	}
	c := &Client{
		t:        t,
		graph:    opts.Graph,
		pollWait: opts.PollWait,
		pumped:   make(chan struct{}),
		handlers: map[string][]*handler{},
		jobs:     map[uint64]*Job{},
		early:    map[uint64][]Event{},
		hostOps:  map[string]HostFunc{},
		watches:  map[uint64]struct{}{},
	}
	if c.pollWait <= 0 {
		c.pollWait = defaultPollWait
	}
	c.store.Store(opts.SessionStore)
	if opts.GraphGoroutine != 0 {
		c.graphID.Store(opts.GraphGoroutine)
	} else {
		opts.Graph.Post(func() { c.graphID.Store(goid()) })
	}
	var d Describe
	if err := c.call(ctx, "dispatch.describe", nil, &d); err != nil {
		return nil, fmt.Errorf("rust: dispatch.describe: %w", err)
	}
	if err := d.check(); err != nil {
		return nil, err
	}
	c.desc = d
	c.methods = make(map[string]Method, len(d.Methods))
	for _, m := range d.Methods {
		c.methods[m.Name] = m
	}
	after, err := c.head(ctx)
	if err != nil {
		return nil, fmt.Errorf("rust: events.poll: %w", err)
	}
	c.ctx, c.cancel = context.WithCancel(context.Background())
	go c.pump(after)
	return c, nil
}

// head returns the sequence of the newest event the core holds when the client opens, where the pump starts. The core and its event ring live as long as the process (the desktop library, iOS, the Android main process), so a client opened after another one must not replay that one's host calls, job events and preference changes: none of them are its own, and a stale host.call would run its handler again.
func (c *Client) head(ctx context.Context) (uint64, error) {
	var after uint64
	for {
		var r pollResult
		if err := c.call(ctx, "events.poll", map[string]any{"after": after, "max": maxPollBatch, "wait_ms": 0}, &r); err != nil {
			return 0, err
		}
		advanced := r.Next > after
		if advanced || r.Dropped {
			after = r.Next
		}
		if len(r.Events) < maxPollBatch || !advanced {
			return after, nil
		}
	}
}

// Describe returns what dispatch.describe reported when the client opened.
func (c *Client) Describe() Describe { return c.desc }

// Has reports whether the core offers method on this target.
func (c *Client) Has(method string) bool {
	_, ok := c.methods[method]
	return ok
}

// SetSessionStore sets the mobile account session store injected into store:true methods, as when native.session_store registers one after the client opened.
func (c *Client) SetSessionStore(id uint64) { c.store.Store(id) }

// graphSender is implemented by transports that answer through the graph goroutine (Android's host channel). On the graph goroutine such a transport cannot wait for an answer, but it can still hand a call over: Send does that without waiting, and must be called on the graph goroutine.
type graphSender interface {
	Send(method string, params []byte)
}

// Close stops the pump, withdraws the host ops this client serves, ends the watches it started and closes the transport. Calls in flight finish or fail with ErrClosed; jobs still waiting fail with ErrClosed. On the graph goroutine, where a transport that answers through the graph could not answer, the withdrawal is sent without waiting when the transport can (graphSender) and the transport closes at once; with any other transport the withdrawal and the transport's close finish on a goroutine of their own and Close returns nil.
func (c *Client) Close() error {
	if !c.closed.CompareAndSwap(false, true) {
		return nil
	}
	c.cancel()
	c.mu.Lock()
	jobs := c.jobs
	c.jobs = map[uint64]*Job{}
	c.mu.Unlock()
	for _, j := range jobs {
		j.fail(ErrClosed)
	}
	if c.onGraph() {
		if s, ok := c.t.(graphSender); ok {
			// Connect closes the client from a root scope cleanup, which runs before the root counts as disposed: calls posted to it from now on would be dropped, so the withdrawal goes out here, while the root can still send it.
			c.sendWithdrawal(s)
			return c.t.Close()
		}
		go func() {
			c.withdraw()
			_ = c.t.Close()
		}()
		return nil
	}
	c.withdraw()
	return c.t.Close()
}

// sendWithdrawal is withdraw for a graphSender on the graph goroutine: host.unserve and events.unwatch handed over without waiting for their answers. It takes neither serveMu nor watchMu, which a call waiting on the graph may hold; announce and Watch see closed and declare nothing more. A watch whose events.watch is still in flight is not known yet and stays with the core.
func (c *Client) sendWithdrawal(s graphSender) {
	c.mu.Lock()
	ops := make([]string, 0, len(c.hostOps))
	for op := range c.hostOps {
		ops = append(ops, op)
	}
	watches := make([]uint64, 0, len(c.watches))
	for id := range c.watches {
		watches = append(watches, id)
	}
	clear(c.watches)
	c.mu.Unlock()
	send := func(method string, params any) {
		raw, err := c.encode(method, params)
		if err != nil {
			log.Printf("rust: %s: %v", method, err)
			return
		}
		s.Send(method, raw)
	}
	if len(ops) > 0 && c.Has("host.unserve") {
		send("host.unserve", map[string]any{"ops": ops})
	}
	for _, id := range watches {
		send("events.unwatch", map[string]uint64{"watch": id})
	}
}

// withdrawTimeout bounds host.unserve and the events.unwatch calls while closing.
const withdrawTimeout = 2 * time.Second

// withdraw takes back what this client declared to the core: host.unserve for every op it serves and events.unwatch for every watch still running. The core outlives the client where it is linked into the process (the desktop library, iOS, the Android main process) and keeps both for as long as it lives, so without this a later host_call for an op nobody answers any more would wait out its timeout instead of falling back at once, and a watcher would keep reading a preferences file nobody follows. It holds serveMu and watchMu, and announce and Watch check closed under them, so no declaration can land after the withdrawal.
func (c *Client) withdraw() {
	ctx, cancel := context.WithTimeout(context.Background(), withdrawTimeout)
	defer cancel()
	c.unserve(ctx)
	c.unwatchAll(ctx)
}

func (c *Client) unserve(ctx context.Context) {
	c.serveMu.Lock()
	defer c.serveMu.Unlock()
	c.mu.Lock()
	ops := make([]string, 0, len(c.hostOps))
	for op := range c.hostOps {
		ops = append(ops, op)
	}
	c.mu.Unlock()
	if len(ops) == 0 || !c.Has("host.unserve") {
		return
	}
	if err := c.call(ctx, "host.unserve", map[string]any{"ops": ops}, nil); err != nil {
		log.Printf("rust: host.unserve %v: %v", ops, err)
	}
}

func (c *Client) unwatchAll(ctx context.Context) {
	c.watchMu.Lock()
	defer c.watchMu.Unlock()
	for id := range c.watches {
		if err := c.call(ctx, "events.unwatch", map[string]uint64{"watch": id}, nil); err != nil {
			log.Printf("rust: events.unwatch %d: %v", id, err)
		}
		c.mu.Lock()
		delete(c.watches, id)
		c.mu.Unlock()
	}
}

// Watch starts events.watch on the preferences in preferencesDir, and on the clipboard history in clipboardDir unless it is "", and returns the watch's id: the core then emits preferences.changed and clipboard_history.changed for them. The client remembers the watch until Unwatch ends it, and Close ends any still running. It returns ErrGraphGoroutine on the graph goroutine.
func (c *Client) Watch(ctx context.Context, preferencesDir, clipboardDir string) (uint64, error) {
	if c.onGraph() {
		return 0, ErrGraphGoroutine
	}
	params := map[string]string{"preferences_directory": preferencesDir}
	if clipboardDir != "" {
		params["clipboard_directory"] = clipboardDir
	}
	c.watchMu.Lock()
	defer c.watchMu.Unlock()
	if c.closed.Load() {
		return 0, ErrClosed
	}
	var r struct {
		Watch uint64 `json:"watch"`
	}
	if err := c.call(ctx, "events.watch", params, &r); err != nil {
		return 0, err
	}
	c.mu.Lock()
	c.watches[r.Watch] = struct{}{}
	c.mu.Unlock()
	return r.Watch, nil
}

// Unwatch ends a watch Watch started. Ending one that already ended, by an earlier Unwatch or by Close, does nothing. It returns ErrGraphGoroutine on the graph goroutine.
func (c *Client) Unwatch(ctx context.Context, id uint64) error {
	if c.onGraph() {
		return ErrGraphGoroutine
	}
	c.watchMu.Lock()
	defer c.watchMu.Unlock()
	if _, ok := c.watches[id]; !ok {
		return nil
	}
	if err := c.call(ctx, "events.unwatch", map[string]uint64{"watch": id}, nil); err != nil {
		return err
	}
	c.mu.Lock()
	delete(c.watches, id)
	c.mu.Unlock()
	return nil
}

// onGraph reports whether the caller runs on the graph goroutine.
func (c *Client) onGraph() bool {
	id := c.graphID.Load()
	return id != 0 && goid() == id
}

// Call calls method with params, which are marshalled to JSON (nil sends null, a json.RawMessage is sent as it is), and decodes the envelope's value into out unless out is nil. A failed envelope is returned as *Error. It returns ErrGraphGoroutine on the graph goroutine.
func (c *Client) Call(ctx context.Context, method string, params, out any) error {
	if c.onGraph() {
		return ErrGraphGoroutine
	}
	if c.closed.Load() {
		return ErrClosed
	}
	return c.call(ctx, method, params, out)
}

// call is Call without the graph and closed checks, for the pump and NewClient.
func (c *Client) call(ctx context.Context, method string, params, out any) error {
	raw, err := c.encode(method, params)
	if err != nil {
		return err
	}
	return c.callRaw(ctx, method, raw, out)
}

func (c *Client) callRaw(ctx context.Context, method string, raw []byte, out any) error {
	reply, err := c.t.Call(ctx, method, raw)
	if err != nil {
		if c.closed.Load() {
			return ErrClosed
		}
		return err
	}
	e, err := parseEnvelope(reply)
	if err != nil {
		return err
	}
	if !e.OK {
		return e.Err
	}
	if out == nil {
		return nil
	}
	if err := json.Unmarshal(e.Value, out); err != nil {
		return fmt.Errorf("rust: %s: decode value: %w", method, err)
	}
	return nil
}

// encode marshals params and injects the mobile session store where the contract asks for it.
func (c *Client) encode(method string, params any) ([]byte, error) {
	var raw []byte
	switch p := params.(type) {
	case nil:
	case json.RawMessage:
		raw = p
	default:
		b, err := json.Marshal(p)
		if err != nil {
			return nil, fmt.Errorf("rust: %s: encode params: %w", method, err)
		}
		raw = b
	}
	if bytes.Equal(raw, []byte("null")) {
		raw = nil
	}
	return c.injectStore(method, raw)
}

// injectStore adds session_store to an object's params when a mobile store is registered, the method is described store:true and the params name neither a directory nor a store. A job.start carries the method and params inside, so the inner params are handled the same way.
func (c *Client) injectStore(method string, raw []byte) ([]byte, error) {
	store := c.store.Load()
	if store == 0 || len(raw) == 0 || raw[0] != '{' {
		return raw, nil
	}
	if method == "job.start" {
		var start map[string]json.RawMessage
		if err := json.Unmarshal(raw, &start); err != nil {
			return raw, nil
		}
		var inner string
		if json.Unmarshal(start["method"], &inner) != nil {
			return raw, nil
		}
		params, err := c.injectStore(inner, start["params"])
		if err != nil || bytes.Equal(params, start["params"]) {
			return raw, err
		}
		start["params"] = params
		return json.Marshal(start)
	}
	if m, ok := c.methods[method]; !ok || !m.Store {
		return raw, nil
	}
	var members map[string]json.RawMessage
	if err := json.Unmarshal(raw, &members); err != nil {
		return raw, nil
	}
	if _, has := members["directory"]; has {
		return raw, nil
	}
	if _, has := members["session_store"]; has {
		return raw, nil
	}
	members["session_store"] = json.RawMessage(fmt.Sprint(store))
	return json.Marshal(members)
}

// On calls fn on the graph goroutine for every event of eventType until stop is called. Besides the contract's event types it delivers EventDropped, which the client sends after events were lost so listeners reload their state.
func (c *Client) On(eventType string, fn func(Event)) (stop func()) {
	h := &handler{fn: fn}
	c.mu.Lock()
	c.handlers[eventType] = append(c.handlers[eventType], h)
	c.mu.Unlock()
	return func() {
		if !h.stopped.CompareAndSwap(false, true) {
			return
		}
		c.mu.Lock()
		defer c.mu.Unlock()
		hs := c.handlers[eventType]
		for i, x := range hs {
			if x == h {
				c.handlers[eventType] = append(hs[:i:i], hs[i+1:]...)
				break
			}
		}
	}
}

// dispatch hands ev to its type's handlers on the graph goroutine.
func (c *Client) dispatch(ev Event) {
	c.mu.Lock()
	hs := append([]*handler(nil), c.handlers[ev.Type]...)
	c.mu.Unlock()
	if len(hs) == 0 {
		return
	}
	c.graph.Post(func() {
		for _, h := range hs {
			if !h.stopped.Load() {
				h.fn(ev)
			}
		}
	})
}

// ServeHost answers the Rust side's host.call for op with fn and declares op with host.serve, asynchronously, so it may be called on the graph goroutine. Rust queues host.call only for declared ops and answers host_unavailable otherwise.
func (c *Client) ServeHost(op string, fn HostFunc) {
	c.mu.Lock()
	c.hostOps[op] = fn
	c.mu.Unlock()
	go c.announce()
}

// announce sends host.serve with every op served so far. Calls are serialized and each takes its snapshot inside the lock, so the last to reach Rust always carries the full set.
func (c *Client) announce() {
	c.serveMu.Lock()
	defer c.serveMu.Unlock()
	c.mu.Lock()
	ops := make([]string, 0, len(c.hostOps))
	for op := range c.hostOps {
		ops = append(ops, op)
	}
	c.mu.Unlock()
	if c.closed.Load() {
		return
	}
	if err := c.call(c.ctx, "host.serve", map[string]any{"ops": ops}, nil); err != nil && !c.closed.Load() {
		log.Printf("rust: host.serve %v: %v", ops, err)
	}
}

// hostCallDeadline bounds a host op; the Rust side gives up after its own 20 s default anyway.
const hostCallDeadline = 30 * time.Second

// answerHostCall runs a host.call event's op on its own goroutine and replies with host.reply, so a slow op never holds the pump.
func (c *Client) answerHostCall(ev Event) {
	var call struct {
		Call uint64          `json:"call"`
		Op   string          `json:"op"`
		Data json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(ev.Data, &call); err != nil {
		log.Printf("rust: malformed host.call event: %v", err)
		return
	}
	c.mu.Lock()
	fn := c.hostOps[call.Op]
	c.mu.Unlock()
	reply := map[string]any{"call": call.Call}
	if fn == nil {
		reply["error"] = CodeHostUnavailable
	} else {
		ctx, cancel := context.WithTimeout(c.ctx, hostCallDeadline)
		result, err := runHostFunc(ctx, fn, call.Data)
		cancel()
		if err != nil {
			reply["error"] = err.Error()
		} else {
			reply["result"] = result
		}
	}
	if err := c.call(c.ctx, "host.reply", reply, nil); err != nil && !c.closed.Load() {
		log.Printf("rust: host.reply %d (%s): %v", call.Call, call.Op, err)
	}
}

// runHostFunc runs fn, turning a panic into an error so the Rust side still gets its reply.
func runHostFunc(ctx context.Context, fn HostFunc, data json.RawMessage) (result any, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("host op panicked: %v", r)
		}
	}()
	return fn(ctx, data)
}

// Do runs fn on a goroutine of its own with cx's context, which is cancelled when cx goes, and calls done with its error on the graph goroutine unless cx is disposed first. Call it on the graph goroutine; it is how pages write. The context is cx's own, not that of the owner running when Do is called (core.Scope.Context follows the running owner): a store that lives on the root scope and saves from a row's handler keeps its save when the row goes.
func Do(cx *core.Scope, fn func(ctx context.Context) error, done func(error)) {
	var ctx context.Context
	cx.Run(func() { ctx = cx.Context() })
	go func() {
		err := fn(ctx)
		cx.Post(func() {
			if done != nil {
				done(err)
			}
		})
	}()
}

// clientKey provides the app's client to its pages.
var clientKey = core.NewKey[*Client]("msime.rust.client", nil)

// Provide makes c the client of cx's subtree.
func Provide(cx *core.Scope, c *Client) { clientKey.Provide(cx, c) }

// Use returns the client the nearest owner provides, nil outside the app shell.
func Use(cx *core.Scope) *Client { return clientKey.Use(cx) }
