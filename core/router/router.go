// Package router stands in front of the Rust core while wire v1 methods move to Go (design section 6, S1 and S2). Each method is routed rust, shadow or go: rust sends it to the fallback, the Rust core reached through the app's existing transport; go answers it from a Go handler on a wire.Core; shadow sends it to both, answers with Rust's envelope and reports any difference. The states come from the generated table (routes_gen.go, from routes.json), resolved for runtime.GOOS, then Options.Routes, then the MSIME_CORE_ROUTE environment variable, the emergency switch back to Rust.
//
// Post hooks (Options.PostHooks) run after every call of their method with the envelope it produced and may replace it, as dispatch::add_post_hook does in the Rust core (crates/host-api/src/dispatch/mod.rs:426-435, run by execute at :570-582): synchronous calls, Send and job results alike. Go handlers that wrap a Rust method reach the fallback directly through the Caller Options.RegisterWithRust hands them.
//
// The Go core's event ring is the one events.poll reads. Before the first events.poll is answered, the events the Rust ring already holds are copied, renumbered, to the Go ring, so the Go ring starts as the Rust ring stands: a caller that polls from the start sees what crates/host-bridge would show it, and a caller that reads the head first (the settings client) skips them as it skips them on the Rust ring. A goroutine then long-polls the Rust ring from there and appends what it returns to the Go ring, and turns a dropped poll of the Rust ring into a loss the Go ring reports to its own readers. Job ids and host call ids the Go core issues carry GoTag, so job.result, job.cancel and host.reply reach the core that issued them. This package exists only for the transition and goes once the fallback is empty (S3).
package router

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"reflect"
	"sort"
	"sync"
	"time"

	"msime/core/wire"
)

// GoTag marks the job ids and host call ids the Go core issues. It is bit 52, the top bit of the 53-bit integers wire v1 carries (wire.MaxU53), so tagged ids still pass the Rust dispatcher's U53 check and survive a JSON number; the Rust core counts its own from 1 and never reaches it.
const GoTag uint64 = 1 << 52

// Fallback is the transport to the Rust core: the Transport of apps/settings-nsgo/internal/rust, which every platform transport and the stdio bridge implement.
type Fallback interface {
	Call(ctx context.Context, method string, params []byte) ([]byte, error)
	Close() error
}

// Sender is implemented by fallbacks that can hand a call over without waiting for its answer (the Android host channel), for closing on a goroutine that cannot wait.
type Sender interface {
	Send(method string, params []byte)
}

// Mismatch is a shadowed call whose Go envelope differs from Rust's.
type Mismatch struct {
	Method string
	Params []byte
	Rust   []byte
	Go     []byte
}

// Caller calls one wire v1 method and returns its envelope.
type Caller interface {
	Call(ctx context.Context, method string, params []byte) ([]byte, error)
}

// fallbackCaller is the Caller RegisterWithRust hands the Go handlers: straight to the fallback, with no routing and no post hooks.
type fallbackCaller struct{ f Fallback }

func (c fallbackCaller) Call(ctx context.Context, method string, params []byte) ([]byte, error) {
	return c.f.Call(ctx, method, params)
}

// Scope says which envelopes a post hook sees.
type Scope int

const (
	// GoRouted applies the hook only where the Go core answered: while the fallback is libmsime_settings_host, whose own Rust hooks already run on what it answers (crates/settings-host/src/linux_runtime.rs:34-58, macos_typing_statistics.rs:93-99).
	GoRouted Scope = iota
	// Always applies the hook to every envelope of its method, the fallback's too.
	Always
)

// Hook is a post hook: Fn runs after every call of Method, synchronous or as a job, with the call's params and the envelope it produced, and returns the envelope the caller receives. A method's hooks run in the order Options.PostHooks lists them, each on what the one before returned. A hook that panics leaves {"ok":false,"error":"internal runtime failure"} for the next, as the Rust dispatcher's catch does.
type Hook struct {
	Method string
	Scope  Scope
	Fn     func(ctx context.Context, method string, params, envelope []byte) []byte
}

// Identity is what dispatch.describe reports about the host: settings_host (nil is null) and platform, the members msime_settings_host_init sets through dispatch::set_settings_host (crates/host-api/src/dispatch/mod.rs:487-492).
type Identity struct {
	SettingsHost *int
	Platform     string
}

// Options configure New.
type Options struct {
	// Register adds the Go handlers to the Go core.
	Register func(*wire.Core)
	// RegisterWithRust adds Go handlers that also need the Rust core: rust calls the fallback directly, past routing and post hooks. It runs after Register.
	RegisterWithRust func(c *wire.Core, rust Caller)
	// PostHooks run after their method's calls; see Hook and Scope.
	PostHooks []Hook
	// Identity, when set, replaces settings_host and platform in dispatch.describe's value.
	Identity *Identity
	// Routes overrides the generated table for the methods it names, before MSIME_CORE_ROUTE.
	Routes map[string]State
	// OnMismatch receives every shadow mismatch; nil logs it.
	OnMismatch func(Mismatch)
	// RingCapacity is the Go ring's capacity; wire.RingCapacity when 0.
	RingCapacity int
}

// Router routes wire v1 calls between the Go core and the Rust fallback. It implements the same Transport shape. Its methods are safe for concurrent use.
type Router struct {
	fallback   Fallback
	core       *wire.Core
	routes     map[string]State
	onMismatch func(Mismatch)
	hooks      map[string][]Hook
	identity   *Identity

	jobsMu     sync.Mutex
	hookedJobs map[uint64]hookedJob // jobs of hooked methods by the id job.start answered, until job.result returns their envelope
	jobSeq     uint64               // start order of hookedJobs entries

	ctx    context.Context // ends at Close; the forwarder runs until then
	cancel context.CancelFunc

	startMu    sync.Mutex
	forwarding bool
	copied     uint64 // the Rust sequence the copy of the Rust ring has reached, kept across a failed start
}

// New returns a router in front of fallback. It fails when a route names an unknown state or sends to Go, on this GOOS, a method the Go core has no handler for, and when a post hook or the identity is malformed.
func New(fallback Fallback, opts Options) (*Router, error) {
	if fallback == nil {
		return nil, errors.New("router: no fallback")
	}
	hooks := map[string][]Hook{}
	for i, h := range opts.PostHooks {
		switch {
		case h.Method == "" || wire.IsAdapter(h.Method):
			return nil, fmt.Errorf("router: post hook %d: %q is not a method a hook can follow", i, h.Method)
		case h.Fn == nil:
			return nil, fmt.Errorf("router: post hook %d on %s has no Fn", i, h.Method)
		case h.Scope != GoRouted && h.Scope != Always:
			return nil, fmt.Errorf("router: post hook %d on %s: unknown scope %d", i, h.Method, h.Scope)
		}
		hooks[h.Method] = append(hooks[h.Method], h)
	}
	if opts.Identity != nil && opts.Identity.Platform == "" {
		return nil, errors.New("router: identity without a platform")
	}
	core := wire.New(wire.Options{IDTag: GoTag, RingCapacity: opts.RingCapacity})
	constructed := false
	defer func() {
		if !constructed {
			_ = core.Close()
		}
	}()
	if opts.Register != nil {
		opts.Register(core)
	}
	if opts.RegisterWithRust != nil {
		opts.RegisterWithRust(core, fallbackCaller{fallback})
	}
	routes, err := resolveRoutes(generated, hostGOOS, opts.Routes, lookupEnv(EnvRoute))
	if err != nil {
		return nil, err
	}
	for name, st := range routes {
		if st != Rust && !core.Has(name) {
			return nil, fmt.Errorf("router: %s routes %s but the Go core has no handler for it", name, st)
		}
	}
	var identity *Identity
	if opts.Identity != nil {
		identity = &Identity{Platform: opts.Identity.Platform}
		if opts.Identity.SettingsHost != nil {
			v := *opts.Identity.SettingsHost
			identity.SettingsHost = &v
		}
	}
	r := &Router{fallback: fallback, core: core, routes: routes, onMismatch: opts.OnMismatch, hooks: hooks, identity: identity, hookedJobs: map[uint64]hookedJob{}}
	if r.onMismatch == nil {
		r.onMismatch = func(m Mismatch) {
			log.Printf("router: shadow %s differs: params %s, rust %s, go %s", m.Method, m.Params, m.Rust, m.Go)
		}
	}
	r.ctx, r.cancel = context.WithCancel(context.Background())
	constructed = true
	return r, nil
}

// State returns how method is routed.
func (r *Router) State(method string) State {
	if st, ok := r.routes[method]; ok {
		return st
	}
	return Rust
}

// target says where a call goes: to the Go core, to the fallback, or to both (host.serve and host.unserve, which both cores must know).
type target int

const (
	toFallback target = iota
	toCore
	toBoth
)

func (r *Router) target(method string, params []byte) target {
	switch method {
	case "events.poll":
		return toCore
	case "host.serve", "host.unserve":
		return toBoth
	case "job.start":
		var p struct {
			Method string `json:"method"`
		}
		if json.Unmarshal(params, &p) == nil && r.State(p.Method) == Go {
			return toCore
		}
		return toFallback
	case "job.result", "job.cancel":
		return tagged(params, "job")
	case "host.reply":
		return tagged(params, "call")
	}
	if r.State(method) == Go {
		return toCore
	}
	return toFallback
}

// tagged routes by the id member key: to the Go core when it carries GoTag, else to the fallback, which also answers malformed params as it always did.
func tagged(params []byte, key string) target {
	var members map[string]json.RawMessage
	if json.Unmarshal(params, &members) != nil {
		return toFallback
	}
	var id uint64
	if json.Unmarshal(members[key], &id) == nil && id&GoTag != 0 {
		return toCore
	}
	return toFallback
}

// Call routes one call and returns its envelope, after the post hooks.
func (r *Router) Call(ctx context.Context, method string, params []byte) ([]byte, error) {
	switch method {
	case "dispatch.describe":
		return r.describe(ctx, params)
	case "events.poll":
		if reply, err := r.startForwarding(ctx); reply != nil || err != nil {
			return reply, err
		}
	}
	t := r.target(method, params)
	var reply []byte
	var err error
	switch {
	case t == toCore:
		reply, err = r.core.Call(ctx, method, params)
	case t == toBoth:
		if _, err := r.core.Call(ctx, method, params); err != nil {
			return nil, err
		}
		reply, err = r.fallback.Call(ctx, method, params)
	case r.State(method) == Shadow:
		reply, err = r.shadow(ctx, method, params)
	default:
		reply, err = r.fallback.Call(ctx, method, params)
	}
	if err != nil {
		return nil, err
	}
	return r.after(ctx, t, method, params, reply), nil
}

// shadow answers with Rust's envelope and compares the Go core's with it.
func (r *Router) shadow(ctx context.Context, method string, params []byte) ([]byte, error) {
	rust, err := r.fallback.Call(ctx, method, params)
	if err != nil {
		return nil, err
	}
	goReply, goErr := r.core.Call(ctx, method, params)
	if goErr != nil || !sameJSON(rust, goReply) {
		if goErr != nil {
			goReply = []byte(goErr.Error())
		}
		r.onMismatch(Mismatch{Method: method, Params: params, Rust: rust, Go: goReply})
	}
	return rust, nil
}

func sameJSON(a, b []byte) bool {
	var va, vb any
	if json.Unmarshal(a, &va) != nil || json.Unmarshal(b, &vb) != nil {
		return bytes.Equal(a, b)
	}
	return reflect.DeepEqual(va, vb)
}

// Send hands a call over without waiting for its answer, routed as Call routes it, and runs the post hooks on its envelope, which it then drops. The fallback's part goes through its Send when it is a Sender and no hook or hooked job needs its envelope, else through Call on a goroutine of its own; the Go core's part is answered at once, since it never blocks on anything but a poll.
func (r *Router) Send(method string, params []byte) {
	t := r.target(method, params)
	if t == toCore || t == toBoth {
		reply, err := r.core.Call(r.ctx, method, params)
		if t == toCore {
			if err == nil {
				r.after(r.ctx, t, method, params, reply)
			}
			return
		}
	}
	if s, ok := r.fallback.(Sender); ok && !r.needsFallbackEnvelope(method, params) {
		s.Send(method, params)
		return
	}
	go func() {
		ctx := context.Background()
		if reply, err := r.fallback.Call(ctx, method, params); err == nil {
			r.after(ctx, t, method, params, reply)
		}
	}()
}

// Close stops the forwarder, forgets the hooked jobs, closes the Go core and closes the fallback. A forwarder poll already inside a fallback that cannot be interrupted (the purego library) finishes on its own and is dropped.
func (r *Router) Close() error {
	r.cancel()
	r.jobsMu.Lock()
	clear(r.hookedJobs)
	r.jobsMu.Unlock()
	_ = r.core.Close()
	return r.fallback.Close()
}

// describe answers dispatch.describe with the fallback's table, every method routed go replaced by the Go core's description of it and every Go-only method added, and with Options.Identity's settings_host and platform when it is set. Without a method routed go, and with no identity or one the fallback already reports, it is the fallback's envelope as it is. A fallback that speaks other contract versions is passed through as well, for the caller to refuse.
func (r *Router) describe(ctx context.Context, params []byte) ([]byte, error) {
	reply, err := r.fallback.Call(ctx, "dispatch.describe", params)
	if err != nil {
		return nil, err
	}
	var goMethods []wire.Method
	for name, st := range r.routes {
		if st == Go {
			m, _ := r.core.Lookup(name)
			goMethods = append(goMethods, m)
		}
	}
	if len(goMethods) == 0 && r.identity == nil {
		return reply, nil
	}
	e, err := wire.ParseEnvelope(reply)
	if err != nil || !e.OK {
		return reply, nil
	}
	var top map[string]json.RawMessage
	if json.Unmarshal(e.Value, &top) != nil {
		return reply, nil
	}
	var versions struct {
		ABI      int `json:"abi"`
		Dispatch int `json:"dispatch"`
	}
	if json.Unmarshal(e.Value, &versions) != nil || versions.ABI != wire.ABI || versions.Dispatch != wire.Dispatch {
		return reply, nil
	}
	if len(goMethods) == 0 && r.reportsIdentity(top) {
		return reply, nil
	}
	if r.identity != nil {
		top["settings_host"] = mustMarshal(r.identity.SettingsHost)
		top["platform"] = mustMarshal(r.identity.Platform)
	}
	if len(goMethods) == 0 {
		return wire.EncodeOK(top), nil
	}
	var methods []json.RawMessage
	if err := json.Unmarshal(top["methods"], &methods); err != nil {
		return nil, fmt.Errorf("router: dispatch.describe: methods: %w", err)
	}
	byName := make(map[string]json.RawMessage, len(methods)+len(goMethods))
	for _, m := range methods {
		var n struct {
			Name string `json:"name"`
		}
		if err := json.Unmarshal(m, &n); err != nil {
			return nil, fmt.Errorf("router: dispatch.describe: method: %w", err)
		}
		byName[n.Name] = m
	}
	for _, m := range goMethods {
		raw, err := json.Marshal(m)
		if err != nil {
			return nil, err
		}
		byName[m.Name] = raw
	}
	names := make([]string, 0, len(byName))
	for n := range byName {
		names = append(names, n)
	}
	sort.Strings(names)
	merged := make([]json.RawMessage, 0, len(names))
	for _, n := range names {
		merged = append(merged, byName[n])
	}
	if top["methods"], err = json.Marshal(merged); err != nil {
		return nil, err
	}
	return wire.EncodeOK(top), nil
}

// reportsIdentity reports whether a describe value already carries the identity's settings_host and platform.
func (r *Router) reportsIdentity(top map[string]json.RawMessage) bool {
	var host *int
	var platform string
	if json.Unmarshal(top["settings_host"], &host) != nil || json.Unmarshal(top["platform"], &platform) != nil {
		return false
	}
	want := r.identity.SettingsHost
	return platform == r.identity.Platform && (host == nil) == (want == nil) && (host == nil || *host == *want)
}

func mustMarshal(v any) json.RawMessage {
	raw, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return raw
}

// The forwarder's polls of the Rust ring: as many events as one poll returns and the longest wait it accepts, and its backoff after a failed poll.
const (
	forwardMax  = wire.MaxPollEvents
	forwardWait = wire.MaxPollWaitMS
	retryMin    = 250 * time.Millisecond
	retryMax    = 5 * time.Second
)

// startForwarding starts the forwarder before the first events.poll is answered. It first copies the events the Rust ring holds to the Go ring, polling without waiting until it reaches the head, so a caller polling the Go ring from the start receives them, and a dropped poll among them, exactly as crates/host-bridge would answer it: msime-core-bridge stands in for that bridge, whose ring starts with the process. A caller that does not want them reads the Go ring's head first, as the settings client does (apps/settings-nsgo/internal/rust/client.go head): events the Rust core held before that client opened belong to earlier callers, and a stale host.call among them must not run again. A failed poll is returned as the poll's answer, an error or a failed envelope; the copy keeps what it has reached and the next poll goes on from there.
func (r *Router) startForwarding(ctx context.Context) ([]byte, error) {
	r.startMu.Lock()
	defer r.startMu.Unlock()
	if r.forwarding {
		return nil, nil
	}
	for {
		reply, poll, err := r.pollFallback(ctx, r.copied, 0)
		if err != nil || reply != nil {
			return reply, err
		}
		r.core.Forward(poll.Events, poll.Dropped)
		advanced := poll.Next > r.copied
		if advanced || poll.Dropped {
			r.copied = poll.Next
		}
		if len(poll.Events) < forwardMax || !advanced {
			break
		}
	}
	r.forwarding = true
	go r.forward(r.copied)
	return nil, nil
}

// pollFallback polls the Rust ring once. A failed envelope comes back as reply, with poll empty.
func (r *Router) pollFallback(ctx context.Context, after uint64, waitMS int) (reply []byte, poll wire.Poll, err error) {
	params, err := json.Marshal(map[string]any{"after": after, "max": forwardMax, "wait_ms": waitMS})
	if err != nil {
		return nil, poll, err
	}
	raw, err := r.fallback.Call(ctx, "events.poll", params)
	if err != nil {
		return nil, poll, err
	}
	e, err := wire.ParseEnvelope(raw)
	if err != nil {
		return nil, poll, fmt.Errorf("router: events.poll: %w", err)
	}
	if !e.OK {
		return raw, poll, nil
	}
	if err := json.Unmarshal(e.Value, &poll); err != nil {
		return nil, poll, fmt.Errorf("router: events.poll: %w", err)
	}
	return nil, poll, nil
}

// forward long-polls the Rust ring after the given sequence until Close, appending every event to the Go ring in order. A dropped poll is recorded as a loss before the events that came with it. After a failed poll it backs off as the settings client's pump does.
func (r *Router) forward(after uint64) {
	backoff := retryMin
	for r.ctx.Err() == nil {
		reply, poll, err := r.pollFallback(r.ctx, after, forwardWait)
		if err != nil || reply != nil {
			if r.ctx.Err() != nil {
				return
			}
			// Logged once per run of failures: a bridge that exited fails every poll until Close.
			if backoff == retryMin {
				if err != nil {
					log.Printf("router: forwarding Rust events: %v", err)
				} else {
					log.Printf("router: forwarding Rust events: %s", reply)
				}
			}
			t := time.NewTimer(backoff)
			select {
			case <-t.C:
			case <-r.ctx.Done():
				t.Stop()
				return
			}
			backoff = min(backoff*2, retryMax)
			continue
		}
		backoff = retryMin
		if r.ctx.Err() != nil {
			return
		}
		r.core.Forward(poll.Events, poll.Dropped)
		// A dropped poll's next is the Rust head even when it is behind after, as after a Rust core that restarted under the same transport.
		if poll.Dropped || poll.Next > after {
			after = poll.Next
		}
	}
}
