//go:build darwin

package svc

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"msime/core/base/hostplatform"
	"msime/core/dictionary/quiesce"
	"msime/core/edition"
	"msime/core/platform/macos"
	"msime/core/router"
	"msime/core/wire"
)

// These are the tests of crates/settings-host's macos_typing_statistics.rs (:101-185) and macos_quiesce.rs (:47-89), with the Rust core and the posters injected: nothing here posts a notification.

// macosHooksTestPoster records what the area would post.
type macosHooksTestPoster struct {
	mu         sync.Mutex
	statistics []string
	wakes      []string
}

func (p *macosHooksTestPoster) postStatistics(name string, enabled bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	state := "off"
	if enabled {
		state = "on"
	}
	p.statistics = append(p.statistics, name+" "+state)
}

func (p *macosHooksTestPoster) postWake(name string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.wakes = append(p.wakes, name)
}

// take returns and forgets what was posted.
func (p *macosHooksTestPoster) take() (statistics, wakes []string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	statistics, wakes = p.statistics, p.wakes
	p.statistics, p.wakes = nil, nil
	return statistics, wakes
}

// macosHooksTestRust is the Rust core: it records each call and answers with answer.
type macosHooksTestRust struct {
	mu     sync.Mutex
	calls  []string
	answer func(method string, params []byte) ([]byte, error)
}

func (r *macosHooksTestRust) Call(_ context.Context, method string, params []byte) ([]byte, error) {
	r.mu.Lock()
	r.calls = append(r.calls, method+" "+string(params))
	answer := r.answer
	r.mu.Unlock()
	return answer(method, params)
}

// macosHooksTestHost is an area host over rust and poster, with init having named params (none when params is nil) and a bundle declaring full.
func macosHooksTestHost(rust router.Caller, poster *macosHooksTestPoster, params *HostParams) *macosHooksHost {
	return &macosHooksHost{
		syncGo: func(r *Request) []byte {
			if rust == nil {
				return Err(wire.CodeHostUnavailable, nil)
			}
			envelope, err := rust.Call(r.Ctx, r.Method, r.Params)
			if err != nil {
				return Err(wire.CodeHostUnavailable, nil)
			}
			return envelope
		},
		params: func() (HostParams, bool) {
			if params == nil {
				return HostParams{}, false
			}
			return *params, true
		},
		bundleEdition:  func() (*edition.Edition, error) { return edition.Full(), nil },
		postStatistics: poster.postStatistics,
		postWake:       poster.postWake,
		watch:          macos.LeaseWatch{Interval: time.Millisecond},
	}
}

// TestMacosHooksATestBinaryPostsNothing is the first check of switching_the_statistics_tells_the_input_method (macos_typing_statistics.rs:140-146): the area a test binary registers has no poster, and declares its hook on typing_statistics for the envelopes the Go core answers.
func TestMacosHooksATestBinaryPostsNothing(t *testing.T) {
	h := macosHooksNewHost(&Deps{HostParams: Params})
	if h.postStatistics != nil || h.postWake != nil {
		t.Fatal("a test binary installed the real posters")
	}
	var found []router.Hook
	for _, hook := range PostHooks(&Deps{}) {
		if hook.Method == macosHooksStatisticsMethod {
			found = append(found, hook)
		}
	}
	if len(found) != 1 || found[0].Scope != router.GoRouted {
		t.Errorf("typing_statistics hooks %+v", found)
	}
}

// TestMacosHooksSwitchingTheStatisticsTellsTheInputMethod is switching_the_statistics_tells_the_input_method (macos_typing_statistics.rs:139-184) over the envelopes the export answers: an ok set_enabled posts the switch, reads, other writes, refusals and malformed calls post nothing, and the envelope passes unchanged.
func TestMacosHooksSwitchingTheStatisticsTellsTheInputMethod(t *testing.T) {
	poster := &macosHooksTestPoster{}
	h := macosHooksTestHost(nil, poster, &HostParams{Platform: hostplatform.MacOS})
	after := func(params, envelope string) {
		t.Helper()
		if got := string(h.afterTypingStatistics(context.Background(), macosHooksStatisticsMethod, []byte(params), []byte(envelope))); got != envelope {
			t.Errorf("the hook changed %s into %s", envelope, got)
		}
	}
	ok := `{"ok":true,"value":{"statistics":{"enabled":false}}}`
	after(`{"directory":"/synthetic","status":true,"action":{"operation":"set_enabled","enabled":false}}`, ok)
	after(`{"directory":"/synthetic","status":true,"action":{"operation":"set_enabled","enabled":true}}`, ok)
	name := macos.TypingStatisticsNotification
	if statistics, wakes := poster.take(); !slices.Equal(statistics, []string{name + " off", name + " on"}) || wakes != nil {
		t.Errorf("posted %v %v", statistics, wakes)
	}
	for _, params := range []string{
		`{"directory":"/synthetic","action":{"operation":"load"}}`,
		`{"directory":"/synthetic","action":{"operation":"reset"}}`,
		`{"directory":"/synthetic","action":{"operation":"set_enabled"}}`,
		`{"directory":"/synthetic","action":{"operation":"set_enabled","enabled":null}}`,
		`{"directory":"/synthetic","action":{"operation":"set_enabled","enabled":"no"}}`,
		`{"directory":"/synthetic","action":{"enabled":false}}`,
		`{"directory":"/synthetic"}`,
		`null`,
		`not json`,
	} {
		after(params, ok)
	}
	// A switch the export refused is not announced.
	after(`{"directory":"relative","action":{"operation":"set_enabled","enabled":false}}`, `{"error":"dispatch_invalid_params","ok":false}`)
	after(`{"directory":"/synthetic","action":{"operation":"set_enabled","enabled":false}}`, `{"ok":"true"}`)
	after(`{"directory":"/synthetic","action":{"operation":"set_enabled","enabled":false}}`, `not an envelope`)
	if statistics, wakes := poster.take(); statistics != nil || wakes != nil {
		t.Errorf("posted %v %v", statistics, wakes)
	}
	// Without a poster, nothing is posted and the envelope still passes.
	h.postStatistics = nil
	after(`{"action":{"operation":"set_enabled","enabled":true}}`, ok)
	if statistics, _ := poster.take(); statistics != nil {
		t.Errorf("posted %v", statistics)
	}
}

// TestMacosHooksTheNotificationsNameTheEditionInitNamedElseTheBundles is notify_input_method's choice (macos_typing_statistics.rs:27-35): the edition init named, else the bundle's, and nothing when the bundle's declaration is broken.
func TestMacosHooksTheNotificationsNameTheEditionInitNamedElseTheBundles(t *testing.T) {
	wubi := edition.ByID("wubi")
	if wubi == nil {
		t.Fatal("no wubi edition")
	}
	poster := &macosHooksTestPoster{}
	set := `{"action":{"operation":"set_enabled","enabled":true}}`
	ok := `{"ok":true,"value":null}`
	h := macosHooksTestHost(nil, poster, &HostParams{Platform: hostplatform.MacOS, Edition: wubi})
	h.afterTypingStatistics(context.Background(), macosHooksStatisticsMethod, []byte(set), []byte(ok))
	h.wake()
	if statistics, wakes := poster.take(); !slices.Equal(statistics, []string{macos.TypingStatisticsNotification + ".wubi on"}) || !slices.Equal(wakes, []string{macos.DictionaryMaintenanceNotification + ".wubi"}) {
		t.Errorf("init named wubi: %v %v", statistics, wakes)
	}
	h = macosHooksTestHost(nil, poster, nil)
	h.bundleEdition = func() (*edition.Edition, error) { return wubi, nil }
	h.afterTypingStatistics(context.Background(), macosHooksStatisticsMethod, []byte(set), []byte(ok))
	if statistics, _ := poster.take(); !slices.Equal(statistics, []string{macos.TypingStatisticsNotification + ".wubi on"}) {
		t.Errorf("the bundle declares wubi: %v", statistics)
	}
	h = macosHooksTestHost(nil, poster, &HostParams{Platform: hostplatform.MacOS})
	h.bundleEdition = func() (*edition.Edition, error) { return nil, errors.New("broken declaration") }
	h.afterTypingStatistics(context.Background(), macosHooksStatisticsMethod, []byte(set), []byte(ok))
	h.wake()
	if statistics, wakes := poster.take(); statistics != nil || wakes != nil {
		t.Errorf("a broken declaration: %v %v", statistics, wakes)
	}
}

// macosHooksTestCore is a wire core serving h's methods.
func macosHooksTestCore(h *macosHooksHost) *wire.Core {
	c := wire.New(wire.Options{})
	h.handle(c)
	return c
}

func TestMacosHooksDictionarySyncUsesGoBoundary(t *testing.T) {
	rust := &macosHooksTestRust{answer: func(string, []byte) ([]byte, error) {
		t.Fatal("dictionary.sync reached Rust after the Go boundary was installed")
		return nil, nil
	}}
	h := macosHooksNewHost(&Deps{Rust: rust})
	c := macosHooksTestCore(h)
	got, err := c.Call(context.Background(), "dictionary.sync", []byte(`{"host_options":"/synthetic/missing.json","account_directory":"/synthetic","action":{"operation":"status"}}`))
	if err != nil || string(got) != `{"error":"storage","ok":false}` {
		t.Fatalf("Go dictionary sync = %s, err=%v", got, err)
	}
}

// TestMacosHooksTheOverridesAnswerAsTheMethodsTheyReplace is the_overrides_answer_as_the_methods_they_replace (macos_quiesce.rs:56-88): every call reaches the Rust method of the same name with the same params and answers what it answers, and it is described as a job-allowed method of the same arguments.
func TestMacosHooksTheOverridesAnswerAsTheMethodsTheyReplace(t *testing.T) {
	answers := map[string]string{
		`dictionary.sync {"account_directory":"/synthetic","action":{"operation":"status"},"host_options":"/synthetic/missing.json"}`:                 `{"error":"storage","ok":false}`,
		`dictionary.sync {"account_directory":"/synthetic","action":{"operation":"status"},"host_options":"/synthetic/missing.json","p2corpus":1}`:    `{"detail":"unknown field ...","error":"dispatch_invalid_params","method":"dictionary.sync","ok":false}`,
		`dictionary.sync {"account_directory":"/synthetic","action":{"operation":"run","trigger":"manual"},"host_options":"/synthetic/options.json"}`: `{"error":"dictionary_sync_not_configured","ok":false}`,
	}
	rust := &macosHooksTestRust{answer: func(method string, params []byte) ([]byte, error) {
		answer, ok := answers[method+" "+string(params)]
		if !ok {
			t.Errorf("unexpected call %s %s", method, params)
		}
		return []byte(answer), nil
	}}
	poster := &macosHooksTestPoster{}
	c := macosHooksTestCore(macosHooksTestHost(rust, poster, nil))
	for call, want := range answers {
		method, params, _ := strings.Cut(call, " ")
		got, err := c.Call(context.Background(), method, []byte(params))
		if err != nil {
			t.Fatal(err)
		}
		if !macosHooksTestSameJSON(t, got, want) {
			t.Errorf("%s answered %s, want %s", call, got, want)
		}
	}
	if len(rust.calls) != len(answers) {
		t.Errorf("%d calls reached Rust for %d", len(rust.calls), len(answers))
	}
	if statistics, wakes := poster.take(); statistics != nil || wakes != nil {
		t.Errorf("posted %v %v", statistics, wakes)
	}
	syncMethod, _ := c.Lookup("dictionary.sync")
	if syncMethod.Job != wire.JobAllowed || syncMethod.Shape != wire.ShapeMulti || !slices.Equal(syncMethod.Args, []wire.Arg{{Name: "host_options", Enc: wire.EncText}, {Name: "account_directory", Enc: wire.EncText}, {Name: "action", Enc: wire.EncJSON}}) {
		t.Errorf("dictionary.sync described %+v", syncMethod)
	}
}

// TestMacosHooksWithoutTheRustCoreTheOverridesAreUnavailable answers host_unavailable when no Rust core is reachable, or the call to it fails.
func TestMacosHooksWithoutTheRustCoreTheOverridesAreUnavailable(t *testing.T) {
	poster := &macosHooksTestPoster{}
	c := macosHooksTestCore(macosHooksTestHost(nil, poster, nil))
	want := string(Err(wire.CodeHostUnavailable, nil))
	if got, _ := c.Call(context.Background(), "dictionary.sync", []byte(`{}`)); !macosHooksTestSameJSON(t, got, want) {
		t.Errorf("no Rust core: %s", got)
	}
	failing := &macosHooksTestRust{answer: func(string, []byte) ([]byte, error) { return nil, errors.New("transport closed") }}
	c = macosHooksTestCore(macosHooksTestHost(failing, poster, nil))
	if got, _ := c.Call(context.Background(), "dictionary.sync", []byte(`{}`)); !macosHooksTestSameJSON(t, got, want) {
		t.Errorf("a failed call: %s", got)
	}
}

// macosHooksTestOptions writes a HostOptions document naming userData into a fresh directory and returns its path.
func macosHooksTestOptions(t *testing.T, userData string) string {
	t.Helper()
	document, err := json.Marshal(map[string]any{"api_version": 1, "user_data": userData})
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "options.json")
	if err := os.WriteFile(path, document, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// TestMacosHooksAWriteWakesTheInputMethodOncePerLease has the Rust core put a real lease up in the middle of a sync's write, renew it and take it down: the input method is woken once, while the lease is live, for the edition init named; a read, or a write the lease never went up for, wakes nobody.
func TestMacosHooksAWriteWakesTheInputMethodOncePerLease(t *testing.T) {
	userData, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	options := macosHooksTestOptions(t, userData)
	busy := true
	var wokeWhileLive []bool
	poster := &macosHooksTestPoster{}
	rust := &macosHooksTestRust{answer: func(method string, params []byte) ([]byte, error) {
		if busy {
			lease, err := quiesce.Acquire(userData)
			if err != nil {
				return nil, err
			}
			time.Sleep(40 * time.Millisecond)
			if err := lease.Publish(); err != nil {
				return nil, err
			}
			time.Sleep(40 * time.Millisecond)
			lease.Release()
		}
		return []byte(`{"ok":true,"value":{"imported":1}}`), nil
	}}
	wubi := edition.ByID("wubi")
	if wubi == nil {
		t.Fatal("no wubi edition")
	}
	h := macosHooksTestHost(rust, poster, &HostParams{Platform: hostplatform.MacOS, Edition: wubi})
	post := h.postWake
	h.postWake = func(name string) {
		wokeWhileLive = append(wokeWhileLive, quiesce.Live(userData, time.Now()))
		post(name)
	}
	c := macosHooksTestCore(h)
	call := func(method, params string) {
		t.Helper()
		got, err := c.Call(context.Background(), method, []byte(params))
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != `{"ok":true,"value":{"imported":1}}` {
			t.Errorf("%s answered %s", method, got)
		}
	}
	quoted, _ := json.Marshal(options)
	call("dictionary.sync", `{"host_options":`+string(quoted)+`,"account_directory":"/synthetic","action":{"operation":"run","trigger":"manual"}}`)
	want := macos.DictionaryMaintenanceNotification + ".wubi"
	if _, wakes := poster.take(); !slices.Equal(wakes, []string{want}) || !slices.Equal(wokeWhileLive, []bool{true}) {
		t.Errorf("woke %v, live %v", wakes, wokeWhileLive)
	}
	// Reads and the background sync never release the hosts, so a lease up meanwhile is not theirs to announce.
	for _, c := range [][2]string{
		{"dictionary.sync", `{"host_options":` + string(quoted) + `,"account_directory":"/synthetic","action":{"operation":"status"}}`},
		{"dictionary.sync", `{"host_options":` + string(quoted) + `,"account_directory":"/synthetic","action":{"operation":"run","trigger":"timer"}}`},
		{"dictionary.sync", `{"host_options":"/synthetic/missing.json","account_directory":"/synthetic","action":{"operation":"reset"}}`},
	} {
		call(c[0], c[1])
	}
	busy = false
	call("dictionary.sync", `{"host_options":`+string(quoted)+`,"account_directory":"/synthetic","action":{"operation":"remove","device":"synthetic"}}`)
	if _, wakes := poster.take(); wakes != nil {
		t.Errorf("woke %v", wakes)
	}
}

// TestMacosHooksTheUserDataIsReadAsTheRustMethodsReadIt covers macosHooksUserData: an absolute user_data of a regular, bounded HostOptions document at an absolute path, else none.
func TestMacosHooksTheUserDataIsReadAsTheRustMethodsReadIt(t *testing.T) {
	options := macosHooksTestOptions(t, "/synthetic/user-data")
	if got := macosHooksUserData(map[string]any{"host_options": options}); got != "/synthetic/user-data" {
		t.Errorf("user data %q", got)
	}
	link := filepath.Join(t.TempDir(), "link.json")
	if err := os.Symlink(options, link); err != nil {
		t.Fatal(err)
	}
	large := filepath.Join(t.TempDir(), "large.json")
	if err := os.WriteFile(large, append([]byte(`{"user_data":"/synthetic/user-data","pad":"`), append(bytes.Repeat([]byte("a"), macosHooksMaxHostOptionsBytes), '"', '}')...), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, path := range []any{
		macosHooksTestOptions(t, "relative"),
		link,
		large,
		filepath.Dir(options),
		"relative.json",
		7,
		nil,
	} {
		if got := macosHooksUserData(map[string]any{"host_options": path}); got != "" {
			t.Errorf("%v: user data %q", path, got)
		}
	}
}

// macosHooksTestSameJSON compares two envelopes as JSON values.
func macosHooksTestSameJSON(t *testing.T, got []byte, want string) bool {
	t.Helper()
	var a, b any
	if err := json.Unmarshal(got, &a); err != nil {
		t.Fatalf("%s: %v", got, err)
	}
	if err := json.Unmarshal([]byte(want), &b); err != nil {
		t.Fatalf("%s: %v", want, err)
	}
	ja, _ := json.Marshal(a)
	jb, _ := json.Marshal(b)
	return string(ja) == string(jb)
}
