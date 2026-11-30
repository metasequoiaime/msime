package svc

import (
	"bufio"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"msime/core/router"
	"msime/core/wire"
)

// svcTestRepoRoot is the repository root: the nearest directory above whose go.mod declares module msime.
func svcTestRepoRoot(t *testing.T) string {
	t.Helper()
	dir, err := filepath.Abs(".")
	if err != nil {
		t.Fatal(err)
	}
	for d := dir; ; d = filepath.Dir(d) {
		if data, err := os.ReadFile(filepath.Join(d, "go.mod")); err == nil {
			for l := range strings.SplitSeq(string(data), "\n") {
				if strings.TrimSpace(l) == "module msime" {
					return d
				}
			}
		}
		if filepath.Dir(d) == d {
			t.Fatal("no go.mod of module msime above the test")
		}
	}
}

// svcTestRecordedMethods returns the methods of the first dispatch.describe a recorded session answered, by name.
func svcTestRecordedMethods(t *testing.T) map[string]json.RawMessage {
	t.Helper()
	f, err := os.Open(filepath.Join(svcTestRepoRoot(t), "testdata/difftest/recorded/fuzz.describe.1.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 64<<20)
	for sc.Scan() {
		var step struct {
			Method   string `json:"method"`
			Envelope struct {
				Value struct {
					Methods []json.RawMessage `json:"methods"`
				} `json:"value"`
			} `json:"envelope"`
		}
		if json.Unmarshal(sc.Bytes(), &step) != nil || step.Method != "dispatch.describe" {
			continue
		}
		out := map[string]json.RawMessage{}
		for _, m := range step.Envelope.Value.Methods {
			var n struct {
				Name string `json:"name"`
			}
			if err := json.Unmarshal(m, &n); err != nil {
				t.Fatal(err)
			}
			out[n.Name] = m
		}
		return out
	}
	t.Fatal("the recorded session answers no dispatch.describe")
	return nil
}

func svcTestSameJSON(t *testing.T, a, b []byte) bool {
	t.Helper()
	var va, vb any
	if err := json.Unmarshal(a, &va); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, &vb); err != nil {
		t.Fatal(err)
	}
	return reflect.DeepEqual(va, vb)
}

// Specs written as the Rust registrations are written describe what the recorded Rust describe answered for them: every shape, job mode, cancel kind and flag the dispatcher reports.
func TestSvcSpecsDescribeAsTheRecordedRustDescribe(t *testing.T) {
	recorded := svcTestRecordedMethods(t)
	specs := []Spec{
		// crates/host-api/src/dispatch/debug.rs:142-178
		{Name: "debug.echo", Flags: FlagJobAllowed},
		{Name: "debug.progress", Flags: FlagJobRequired | FlagCancellable, Shape: wire.ShapeMulti, Args: []wire.Arg{{Name: "steps", Enc: wire.EncU64}, {Name: "delay_ms", Enc: wire.EncU64}, {Name: "delta", Enc: wire.EncBool}}},
		{Name: "debug.host_call", Flags: FlagJobAllowed, Shape: wire.ShapeMulti, Args: []wire.Arg{{Name: "op", Enc: wire.EncText}, {Name: "data", Enc: wire.EncJSON}, {Name: "timeout_ms", Enc: wire.EncU64}}},
		{Name: "debug.cancel_probe", Flags: FlagJobRequired, Shape: wire.ShapeMulti, Args: []wire.Arg{{Name: "mode", Enc: wire.EncOptText}, {Name: "timeout_ms", Enc: wire.EncU64}}, CancelTarget: "debug.echo"},
		// crates/host-api/src/dispatch/mod.rs:576-580
		{Name: "dispatch.describe", Shape: wire.ShapeVoid},
		// crates/host-api/src/dispatch/table.rs rows
		{Name: "parse_surface_route", Args: RowArgs([]RowArg{{Name: "value", Kind: KindText}})},
		{Name: "ai_provider_catalog", Shape: wire.ShapeVoid},
		{Name: "parse_tencent_translation_response", Shape: wire.ShapeMulti, Args: RowArgs([]RowArg{{Name: "body", Kind: KindText}, {Name: "expected", Kind: KindUsize}})},
		{Name: "account", Flags: FlagJobAllowed | FlagAcceptsStore | FlagWritesPreferences, Args: RowArgs([]RowArg{{Name: "request", Kind: KindJSON}}), CancelTarget: "account"},
		{Name: "account_chat_stream", Flags: FlagJobRequired, Args: RowArgs([]RowArg{{Name: "request", Kind: KindJSON}}), CancelTarget: "account_chat_cancel", RequestID: true},
		{Name: "ai_skin_cancel", Args: RowArgs([]RowArg{{Name: "request", Kind: KindJSON}})},
		{Name: "ai_skin_generate", Flags: FlagJobRequired | FlagAcceptsStore, Args: RowArgs([]RowArg{{Name: "request", Kind: KindJSON}}), CancelTarget: "ai_skin_cancel", RequestID: true},
		{Name: "ai_skin_job", Flags: FlagAcceptsStore, Args: RowArgs([]RowArg{{Name: "request", Kind: KindJSON}})},
		{Name: "cloud_dictionary", Flags: FlagJobAllowed | FlagAcceptsStore, Args: RowArgs([]RowArg{{Name: "request", Kind: KindJSON}})},
		{Name: "community", Flags: FlagJobAllowed | FlagAcceptsStore, Args: RowArgs([]RowArg{{Name: "request", Kind: KindJSON}})},
		{Name: "dictionary_sync", Flags: FlagJobRequired, Args: RowArgs([]RowArg{{Name: "request", Kind: KindJSON}})},
		{Name: "relay_cloud_clipboard", Args: RowArgs([]RowArg{{Name: "request", Kind: KindJSON}})},
		{Name: "relay_cloud_clipboard_exchange", Args: RowArgs([]RowArg{{Name: "request", Kind: KindJSON}})},
		{Name: "user_words_mirror", Args: RowArgs([]RowArg{{Name: "request", Kind: KindJSON}})},
		// crates/settings-host/src/settings.rs registrations
		{Name: "settings.host_paths", Shape: wire.ShapeVoid},
		{Name: "settings.restored_draft", Shape: wire.ShapeMulti, Args: []wire.Arg{{Name: "directory", Enc: wire.EncText}}},
	}
	for _, s := range specs {
		want, ok := recorded[s.Name]
		if !ok {
			t.Errorf("%s: not in the recorded describe", s.Name)
			continue
		}
		got, err := json.Marshal(s.Describe())
		if err != nil {
			t.Fatal(err)
		}
		if !svcTestSameJSON(t, got, want) {
			t.Errorf("%s: %s, recorded %s", s.Name, got, want)
		}
	}
	if d := (Spec{Name: "x", Shape: wire.ShapeMulti}).Describe(); d.Args == nil {
		t.Error("a multi method without args describes args null, Rust writes []")
	}
}

// svcTestArea registers an area for one test and removes it afterwards, so the package's areas stay as the build made them.
func svcTestArea(t *testing.T, name string, register func(*wire.Core, *Deps), hooks func(*Deps) []router.Hook) {
	t.Helper()
	if register != nil {
		addArea(name, register)
	}
	if hooks != nil {
		addPostHooks(name, hooks)
	}
	t.Cleanup(func() {
		areasMu.Lock()
		delete(areas, name)
		areasMu.Unlock()
	})
}

func TestSvcAreasRegisterInNameOrderWithoutACentralList(t *testing.T) {
	var order []string
	for _, name := range []string{"svctest_b", "svctest_a"} {
		svcTestArea(t, name, func(c *wire.Core, d *Deps) {
			order = append(order, name)
			if d.Getenv == nil || d.Now == nil || d.HostParams == nil {
				t.Errorf("%s: Deps not filled: %+v", name, d)
			}
		}, func(*Deps) []router.Hook {
			return []router.Hook{{Method: name + ".m", Fn: func(_ context.Context, _ string, _, e []byte) []byte { return e }}}
		})
	}
	Register(wire.New(wire.Options{}), &Deps{})
	if strings.Join(order, ",") != "svctest_a,svctest_b" {
		t.Errorf("registered %v", order)
	}
	var hooked []string
	for _, h := range PostHooks(&Deps{}) {
		// The areas the build contains may declare hooks of their own (macos_hooks on darwin); only this test's are checked.
		if strings.HasPrefix(h.Method, "svctest_") {
			hooked = append(hooked, h.Method)
		}
	}
	if strings.Join(hooked, ",") != "svctest_a.m,svctest_b.m" {
		t.Errorf("hooks %v", hooked)
	}
	if names := strings.Join(Areas(), ","); !strings.Contains(names, "svctest_a,svctest_b") {
		t.Errorf("areas %s", names)
	}
	for _, again := range []func(){
		func() { addArea("svctest_a", func(*wire.Core, *Deps) {}) },
		func() { addPostHooks("svctest_b", func(*Deps) []router.Hook { return nil }) },
		func() { addArea("", func(*wire.Core, *Deps) {}) },
	} {
		func() {
			defer func() {
				if recover() == nil {
					t.Error("a second registration of an area's part, or a nameless area, did not panic")
				}
			}()
			again()
		}()
	}
}

func TestSvcHandleServesSpecsAsTheDispatcherDoes(t *testing.T) {
	c := wire.New(wire.Options{})
	type params struct {
		_     Serde  `serde:"EchoParams,deny_unknown_fields"`
		Value string `serde:"value"`
	}
	Handle(c, Spec{Name: "svctest.echo", Shape: wire.ShapeMulti, Args: []wire.Arg{{Name: "value", Enc: wire.EncText}}}, func(r *Request) []byte {
		var p params
		if env := r.Parse(&p); env != nil {
			return env
		}
		return OK(map[string]string{"value": p.Value, "method": r.Method})
	})
	Handle(c, Spec{Name: "svctest.fail", Shape: wire.ShapeVoid}, func(*Request) []byte {
		return Err("svctest_failed", map[string]int{"z": 1, "a": 2})
	})
	progressed := make(chan bool, 1)
	Handle(c, Spec{Name: "svctest.job", Flags: FlagJobRequired | FlagCancellable, Shape: wire.ShapeVoid}, func(r *Request) []byte {
		progressed <- r.Job != nil
		<-r.Ctx.Done()
		return OK("stopped")
	})
	ctx := context.Background()
	call := func(method, params string) string {
		env, err := c.Call(ctx, method, []byte(params))
		if err != nil {
			t.Fatal(err)
		}
		return string(env)
	}
	if got := call("svctest.echo", `{"value":"v"}`); got != `{"ok":true,"value":{"method":"svctest.echo","value":"v"}}` {
		t.Errorf("echo: %s", got)
	}
	if got := call("svctest.echo", `{"value":7}`); got != `{"detail":"invalid type: integer `+"`7`"+`, expected a string at line 1 column 10","error":"dispatch_invalid_params","method":"svctest.echo","ok":false}` {
		t.Errorf("echo with a bad value: %s", got)
	}
	if got := call("svctest.fail", "null"); got != `{"a":2,"error":"svctest_failed","ok":false,"z":1}` {
		t.Errorf("fail: %s", got)
	}
	if got := call("svctest.job", "null"); got != `{"error":"dispatch_requires_job","method":"svctest.job","ok":false}` {
		t.Errorf("a required job called directly: %s", got)
	}
	started := call("job.start", `{"method":"svctest.job","params":null}`)
	var start struct {
		Value struct {
			Job         uint64 `json:"job"`
			Cancellable bool   `json:"cancellable"`
		} `json:"value"`
	}
	if err := json.Unmarshal([]byte(started), &start); err != nil || !start.Value.Cancellable {
		t.Fatalf("job.start: %s", started)
	}
	select {
	case hasJob := <-progressed:
		if !hasJob {
			t.Error("a cooperative job's Request has no Job")
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the job never ran")
	}
	call("job.cancel", `{"job":`+jsonNumber(start.Value.Job)+`}`)
	deadline := time.Now().Add(10 * time.Second)
	for {
		res := call("job.result", `{"job":`+jsonNumber(start.Value.Job)+`}`)
		if strings.Contains(res, `"ok":true`) {
			if res != `{"ok":true,"value":{"ok":true,"value":"stopped"}}` {
				t.Errorf("job.result: %s", res)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("job.result: %s", res)
		}
		time.Sleep(5 * time.Millisecond)
	}
	described := map[string]wire.Method{}
	for _, m := range c.Describe().Methods {
		described[m.Name] = m
	}
	if m := described["svctest.job"]; m.Job != wire.JobRequired || string(m.Cancel) != `"cooperative"` || m.Args != nil || m.Shape != wire.ShapeVoid {
		t.Errorf("svctest.job described %+v", m)
	}
	func() {
		defer func() {
			if recover() == nil {
				t.Error("a cancellable spec that never runs as a job did not panic")
			}
		}()
		Handle(c, Spec{Name: "svctest.never", Flags: FlagCancellable}, func(*Request) []byte { return OK(nil) })
	}()
}

func jsonNumber(v uint64) string {
	b, _ := json.Marshal(v)
	return string(b)
}

// svcTestFallback is a Rust core that answers every call with the method's name and records it.
type svcTestFallback struct{ calls []string }

func (f *svcTestFallback) Call(_ context.Context, method string, params []byte) ([]byte, error) {
	f.calls = append(f.calls, method)
	if method == "dispatch.describe" {
		return []byte(`{"ok":true,"value":{"abi":3,"dispatch":1,"platform":"rust","settings_host":null,"methods":[]}}`), nil
	}
	return OK("rust " + method + " " + string(params)), nil
}

func (f *svcTestFallback) Close() error { return nil }

func TestSvcRouterOptionsServeTheAreasInFrontOfRust(t *testing.T) {
	svcTestInit(t, `{"platform":"`+svcTestPlatform(t)+`"}`)
	svcTestArea(t, "svctest_router", func(c *wire.Core, d *Deps) {
		Handle(c, Spec{Name: "svctest.wrap"}, func(r *Request) []byte {
			env, err := d.Rust.Call(r.Ctx, "svctest.inner", r.Params)
			if err != nil {
				return Err("host_unavailable", nil)
			}
			return env
		})
	}, func(d *Deps) []router.Hook {
		return []router.Hook{{Method: "svctest.wrap", Scope: router.GoRouted, Fn: func(_ context.Context, _ string, _, e []byte) []byte {
			return OK("hooked " + string(e))
		}}}
	})
	fallback := &svcTestFallback{}
	opts := RouterOptions(&Deps{})
	opts.Routes = map[string]router.State{"svctest.wrap": router.Go}
	r, err := router.New(fallback, opts)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	env, err := r.Call(context.Background(), "svctest.wrap", []byte(`{"a":1}`))
	if err != nil {
		t.Fatal(err)
	}
	if want := `{"ok":true,"value":"hooked {\"ok\":true,\"value\":\"rust svctest.inner {\\\"a\\\":1}\"}"}`; string(env) != want {
		t.Errorf("wrap: %s, want %s", env, want)
	}
	desc, err := r.Call(context.Background(), "dispatch.describe", nil)
	if err != nil {
		t.Fatal(err)
	}
	var v struct {
		Value struct {
			SettingsHost *int   `json:"settings_host"`
			Platform     string `json:"platform"`
		} `json:"value"`
	}
	if err := json.Unmarshal(desc, &v); err != nil || v.Value.SettingsHost == nil || *v.Value.SettingsHost != 1 || v.Value.Platform != svcTestPlatform(t) {
		t.Errorf("describe identity: %s", desc)
	}
}
