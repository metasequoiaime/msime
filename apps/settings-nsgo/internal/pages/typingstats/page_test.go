package typingstats_test

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"msime/settings-nsgo/internal/caps"
	"msime/settings-nsgo/internal/hostenv"
	"msime/settings-nsgo/internal/pages/typingstats"
	"msime/settings-nsgo/internal/platform"
	"msime/settings-nsgo/internal/rust"
	"msime/settings-nsgo/internal/rust/rusttest"
	"msime/settings-nsgo/internal/shell"
)

func TestMain(m *testing.M) { nsgotest.Main(m) }

const (
	dir     = "/state"
	account = "/account"
	// desktopAgent is what client_agent assembles for the desktop in these tests.
	desktopAgent = "MSIME/macOS 0.1.0 (test)"
	// today is the test clock's day: nsgotest starts at 2026-01-01 00:00 UTC.
	today = "2026-01-01"
)

// recorder is a platform shell that records what the page asks for.
type recorder struct {
	can  map[platform.Capability]bool
	mu   sync.Mutex
	dirs []string
	// native answers native.* calls; nil succeeds.
	native func(name string, data any) (any, error)
	calls  []string
}

func (r *recorder) Can(c platform.Capability) bool           { return r.can[c] }
func (r *recorder) OpenPanel(context.Context, string) error  { return platform.ErrUnavailable }
func (r *recorder) OpenLegacy(context.Context, string) error { return platform.ErrUnavailable }
func (r *recorder) OpenURL(context.Context, string) error    { return platform.ErrUnavailable }
func (r *recorder) OpenDirectory(_ context.Context, p string) error {
	r.mu.Lock()
	r.dirs = append(r.dirs, p)
	r.mu.Unlock()
	return nil
}
func (r *recorder) CallNative(_ context.Context, name string, data any) (any, error) {
	r.mu.Lock()
	r.calls = append(r.calls, name)
	answer := r.native
	r.mu.Unlock()
	if answer != nil {
		return answer(name, data)
	}
	return nil, nil
}

func (r *recorder) nativeCalls() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]string(nil), r.calls...)
}

// fixture is the page over an in-memory core whose typing_statistics keeps a document as client-services does.
type fixture struct {
	app   *nsgotest.App
	core  *rusttest.Core
	shell *recorder
	mu    sync.Mutex
	doc   typingstats.Statistics
	// upload is the account's 上传到云端 state.
	upload typingstats.UploadState
	// uploadErr fails the next typing_upload_set.
	uploadErr error
}

func sample() typingstats.Statistics {
	return typingstats.Statistics{
		Enabled: true,
		Total:   1500,
		Days:    map[string]int64{"2025-12-30": 300, "2025-12-31": 900, today: 300},
		Detail:  typingstats.Breakdown{Characters: map[string]int64{"han": 1000, "latin": 300, "punctuation": 100}, Sources: map[string]int64{"quanpin": 1200, "english": 200}},
		DailyDetails: map[string]typingstats.Breakdown{
			"2025-12-30": {Characters: map[string]int64{"han": 250, "punctuation": 50}, Sources: map[string]int64{"quanpin": 300}},
			"2025-12-31": {Characters: map[string]int64{"han": 600, "latin": 250}, Sources: map[string]int64{"quanpin": 700, "english": 200}},
			today:        {Characters: map[string]int64{"han": 150, "latin": 50, "punctuation": 50}, Sources: map[string]int64{"quanpin": 200}},
		},
		Selections:  typingstats.Selections{Ranks: []int64{80, 10, 5}, Beyond: 5},
		DailyActive: map[string]int64{"2025-12-31": 10 * 60_000, today: 2 * 60_000},
		DailyHours:  map[string][]int64{today: hours(9, 200, 10, 100), "2025-12-31": hours(9, 450, 21, 450)},
		DailyKeys:   map[string]map[string]int64{today: {"KeyA": 40, "Space": 20, "ArrowUp": 3}, "2025-12-31": {"KeyA": 10, "KeyB": 5}},
	}
}

func hours(pairs ...int64) []int64 {
	h := make([]int64, typingstats.Hours)
	for i := 0; i+1 < len(pairs); i += 2 {
		h[pairs[i]] = pairs[i+1]
	}
	return h
}

func (f *fixture) status() typingstats.Status {
	f.mu.Lock()
	defer f.mu.Unlock()
	written := int64(1767225600000)
	return typingstats.Status{Statistics: f.doc, Availability: "ready", LastWritten: &written}
}

type options struct {
	platform     string
	mobile       bool
	can          []platform.Capability
	sessionStore uint64
	doc          *typingstats.Statistics
	native       func(string, any) (any, error)
	signedOut    bool
}

func start(t *testing.T, o options) *fixture {
	t.Helper()
	if o.platform == "" {
		o.platform = hostenv.PlatformMacOS
	}
	f := &fixture{core: rusttest.New(rusttest.Options{Platform: o.platform}), shell: &recorder{can: map[platform.Capability]bool{}, native: o.native},
		doc: sample(), upload: typingstats.UploadState{SignedIn: !o.signedOut}}
	if o.doc != nil {
		f.doc = *o.doc
	}
	for _, c := range o.can {
		f.shell.can[c] = true
	}
	f.core.Handle(rust.Method{Name: typingstats.MethodStatistics, Shape: "buf", Args: []rust.Arg{{Name: "request", Enc: rust.EncJSON}}, Ret: "envelope"},
		func(raw json.RawMessage) (any, error) {
			var req struct {
				Directory string `json:"directory"`
				Status    bool   `json:"status"`
				Action    struct {
					Operation string `json:"operation"`
					Enabled   bool   `json:"enabled"`
					Retention string `json:"retention"`
					Day       string `json:"day"`
				} `json:"action"`
			}
			if err := json.Unmarshal(raw, &req); err != nil || req.Directory != dir || !req.Status {
				return nil, rusttest.Failf("invalid", nil)
			}
			f.mu.Lock()
			switch req.Action.Operation {
			case "set_enabled":
				f.doc.Enabled = req.Action.Enabled
			case "set_retention":
				f.doc.Retention = typingstats.Retention(req.Action.Retention)
			case "reset":
				enabled := f.doc.Enabled
				f.doc = typingstats.Statistics{Enabled: enabled}
			}
			f.mu.Unlock()
			return f.status(), nil
		})
	f.core.Handle(rust.Method{Name: caps.MethodClientAgent, Shape: "buf", Args: []rust.Arg{{Name: "request", Enc: rust.EncJSON}}, Ret: "envelope"},
		func(raw json.RawMessage) (any, error) {
			var req struct{ Platform, Version, Edition string }
			if err := json.Unmarshal(raw, &req); err != nil || req.Platform != o.platform {
				return nil, rusttest.Failf("account_invalid", nil)
			}
			return desktopAgent, nil
		})
	f.core.Handle(rust.Method{Name: typingstats.MethodAccount, Shape: "buf", Args: []rust.Arg{{Name: "request", Enc: rust.EncJSON}}, Ret: "envelope", Store: true, Job: rust.JobAllowed},
		func(raw json.RawMessage) (any, error) {
			var req struct {
				Action struct {
					Operation string `json:"operation"`
					Enabled   bool   `json:"enabled"`
				} `json:"action"`
			}
			_ = json.Unmarshal(raw, &req)
			f.mu.Lock()
			defer f.mu.Unlock()
			switch req.Action.Operation {
			case "typing_upload_set":
				f.upload.Enabled = req.Action.Enabled
				if req.Action.Enabled {
					at := int64(1767225600000)
					f.upload.LastUploadMs = &at
				} else {
					f.upload.LastUploadMs = nil
				}
				if err := f.uploadErr; err != nil {
					f.uploadErr = nil
					return nil, err
				}
			}
			return f.upload, nil
		})
	idiom := core.IdiomDesktop
	if o.mobile {
		idiom = core.IdiomPhone
	}
	f.app = nsgotest.Start(t, func(cx *core.Scope) core.Node {
		client, err := rust.NewClient(context.Background(), f.core, rust.Options{Graph: cx, PollWait: 200 * time.Millisecond, SessionStore: o.sessionStore})
		if err != nil {
			t.Fatalf("NewClient: %v", err)
		}
		cx.Cleanup(func() { _ = client.Close() })
		paths := hostenv.Paths{PreferencesDirectory: dir}
		if !o.mobile {
			paths.AccountDirectory = account
		}
		shell.Provide(cx, shell.Deps{
			Env:    hostenv.Env{Platform: o.platform, Mobile: o.mobile, SessionStore: o.sessionStore},
			Paths:  paths,
			Client: client,
			Caps:   caps.Caps{Platform: o.platform, Mobile: o.mobile, Shell: f.shell, Host: map[string]json.RawMessage{"ai_generation": json.RawMessage("true")}},
			Shell:  f.shell,
		})
		return core.View{Style: core.Style{Padding: core.All(16)}, Children: []core.Node{typingstats.New(cx)}}
	}, nsgotest.Environment(core.Environment{Locale: "zh-Hans", Idiom: idiom}), nsgotest.Size(900, 2400))
	return f
}

func (f *fixture) operations() []string {
	var out []string
	for _, c := range f.core.CallsTo(typingstats.MethodStatistics) {
		var req struct {
			Action struct {
				Operation string `json:"operation"`
			} `json:"action"`
		}
		_ = json.Unmarshal(c.Params, &req)
		out = append(out, req.Action.Operation)
	}
	return out
}

func (f *fixture) loaded() { f.app.WaitFor("statistics-overview", 5*time.Second) }

func TestTheOverviewShowsTheStatistics(t *testing.T) {
	f := start(t, options{can: []platform.Capability{platform.CanOpenDirectory}})
	f.loaded()
	checks := map[string]string{
		"metric-today": "300", "metric-scope": "1,500", "metric-active": "2分", "metric-speed": "100", "metric-average": "88", "metric-streak": "3",
		"metric-today-note": "单日最多 900 字符 · 12月31日", "metric-scope-note": "日均 500 字符 · 3 天有记录",
		"metric-speed-note": "单日最快 100 字 / 分钟 · 1月1日", "metric-streak-note": "最长 3 天",
	}
	for id, want := range checks {
		if got := f.app.Find(id).Text; got != want {
			t.Errorf("%s = %q, want %q", id, got, want)
		}
	}
	if got := f.app.Find("statistics-best").Text; got != "最多 12月31日，900 字符 · 最快 1月1日，100 字 / 分钟" {
		t.Errorf("best line %q", got)
	}
}

func TestTheKeyHeatmapCountsTheRecordedKeys(t *testing.T) {
	f := start(t, options{})
	f.loaded()
	f.app.Find("keyboard")
	if got := f.app.Find("keys-note").Text; got != "共 78 次按键，颜色越深按得越多" {
		t.Errorf("keys note %q", got)
	}
	if !f.app.Exists("label:A，50 次") || !f.app.Exists("label:空格，20 次") {
		t.Errorf("the drawn keys miss their counts: %v", f.app.Texts())
	}
	// The ANSI board has no arrows: the up arrow is among the other keys.
	f.app.Find("keyboard-other-ArrowUp")
	f.app.Find("keyboard-top-KeyA")
}

func TestChoosingADayScopesThePage(t *testing.T) {
	f := start(t, options{})
	f.loaded()
	f.app.Press("tab-" + typingstats.TabTrend)
	f.app.WaitFor("trend-2025-12-31", 5*time.Second)
	if got := f.app.Find("trend-note").Text; got != "最高 900 字符 / 天 · 虚线为日均 500 字符" {
		t.Errorf("trend note %q", got)
	}
	f.app.Press("trend-2025-12-31")
	f.app.WaitFor("clear-selection", 5*time.Second)
	if got := f.app.Find("metric-scope").Text; got != "900" {
		t.Errorf("the chosen day's total is %q", got)
	}
	f.app.Press("tab-" + typingstats.TabKeys)
	f.app.WaitFor("text:按键热力图 · 12月31日", 5*time.Second)
	if got := f.app.Find("keys-note").Text; got != "共 15 次按键，颜色越深按得越多" {
		t.Errorf("the chosen day's keys %q", got)
	}
	f.app.Press("tab-" + typingstats.TabTrend)
	f.app.Press("clear-selection")
	f.app.WaitForGone("clear-selection", 5*time.Second)
	if got := f.app.Find("metric-scope").Text; got != "1,500" {
		t.Errorf("after clearing the scope total is %q", got)
	}
}

func TestTheCalendarChoosesTheSameDay(t *testing.T) {
	f := start(t, options{})
	f.loaded()
	f.app.Press("tab-" + typingstats.TabTrend)
	f.app.WaitFor("calendar-2025-12-30", 5*time.Second)
	if f.app.Exists("calendar-2026-01-04") {
		t.Error("a future day is a button")
	}
	f.app.Press("calendar-2025-12-30")
	f.app.WaitUntil(5*time.Second, func() bool { return f.app.Find("metric-scope").Text == "300" })
	f.app.Find("label:热力图：12月30日，300 字符")
}

func TestTheTrendTabDrawsHoursSpeedAndDetails(t *testing.T) {
	f := start(t, options{})
	f.loaded()
	f.app.Press("tab-" + typingstats.TabTrend)
	f.app.WaitFor("hours", 5*time.Second)
	if got := f.app.Find("hours-note").Text; got != "最高 200 字符 / 小时 · 共 300 字符" {
		t.Errorf("hours note %q", got)
	}
	f.app.Find("text:平时（前 1 天平均）")
	if got := f.app.Find("speed-note").Text; got != "最快 100 · 最慢 85 · 虚线为平均 88 字 / 分钟 · 2 天有测量" {
		t.Errorf("speed note %q", got)
	}
	f.app.Find("details-2025-12-31")
	if got := len(f.app.Query("details-2025-12-30 >> text:—")); got != 2 {
		t.Errorf("a day before active time was measured shows %d dashes, want 2", got)
	}
	f.app.Find("details-2025-12-31 >> text:85 字/分钟")
}

func TestTheDistributionsAndCandidatePositions(t *testing.T) {
	f := start(t, options{})
	f.loaded()
	f.app.Press("tab-" + typingstats.TabKind)
	f.app.WaitFor("donut-kind", 5*time.Second)
	if got := f.app.Find("donut-total-kind").Text; got != "1,500" {
		t.Errorf("donut total %q", got)
	}
	f.app.Find("label:汉字 1000 字符，66.7%")
	f.app.Find("label:历史未分类 100 字符，6.7%")
	f.app.Press("tab-" + typingstats.TabScheme)
	f.app.WaitFor("ranks-scheme", 5*time.Second)
	f.app.Find("label:全拼 26 键 1200 字符，80.0%")
	f.app.Press("tab-" + typingstats.TabMode)
	f.app.WaitFor("donut-mode", 5*time.Second)
	f.app.Find("label:中文模式 1200 字符，80.0%")
	f.app.Press("tab-" + typingstats.TabRanks)
	f.app.WaitFor("candidate-ranks", 5*time.Second)
	if got := f.app.Find("first-rate").Text; got != "80.0%" {
		t.Errorf("first rate %q", got)
	}
	f.app.Find("label:第 10 条以后：5 次，5.0%")
}

func TestTheSettingsWriteThroughTypingStatistics(t *testing.T) {
	f := start(t, options{can: []platform.Capability{platform.CanOpenDirectory}})
	f.loaded()
	f.app.Press("record-switch")
	f.app.WaitFor("statistics-disabled", 5*time.Second)
	f.app.Press("statistics-enable")
	f.app.WaitForGone("statistics-disabled", 5*time.Second)
	f.app.Press("retention-select")
	f.app.Press("role:option 保留最近 90 天")
	f.app.WaitUntil(5*time.Second, func() bool { return f.status().Statistics.Retention == "90d" })
	var retention struct {
		Action struct {
			Day string `json:"day"`
		} `json:"action"`
	}
	calls := f.core.CallsTo(typingstats.MethodStatistics)
	for _, c := range calls {
		if json.Unmarshal(c.Params, &retention) == nil && retention.Action.Day != "" {
			break
		}
	}
	if retention.Action.Day != today {
		t.Errorf("set_retention counted back from %q", retention.Action.Day)
	}
	f.app.Press("open-directory")
	f.app.WaitUntil(5*time.Second, func() bool {
		f.shell.mu.Lock()
		defer f.shell.mu.Unlock()
		return len(f.shell.dirs) == 1 && f.shell.dirs[0] == dir
	})
	f.app.Press("reset")
	f.app.WaitFor("reset-confirm", 5*time.Second)
	f.app.Press("reset-yes")
	f.app.WaitUntil(5*time.Second, func() bool { return f.status().Statistics.Total == 0 })
	f.app.WaitUntil(5*time.Second, func() bool { return f.app.Find("metric-scope").Text == "0" })
	f.app.Find("statistics-no-data")
	want := []string{"set_enabled", "set_enabled", "set_retention", "reset"}
	var writes []string
	for _, op := range f.operations() {
		if op != "load" {
			writes = append(writes, op)
		}
	}
	if len(writes) != len(want) {
		t.Fatalf("writes %v, want %v", writes, want)
	}
	for i := range want {
		if writes[i] != want[i] {
			t.Fatalf("writes %v, want %v", writes, want)
		}
	}
}

func TestThePagePollsEveryFiveSeconds(t *testing.T) {
	f := start(t, options{})
	f.loaded()
	before := len(f.operations())
	f.mu.Lock()
	f.doc.Days[today] = 420
	f.mu.Unlock()
	f.app.Advance(6 * time.Second)
	f.app.WaitUntil(5*time.Second, func() bool { return f.app.Find("metric-today").Text == "420" })
	if len(f.operations()) <= before {
		t.Error("no read after five seconds")
	}
}

func TestUploadingSyncsOnEntryAndToggles(t *testing.T) {
	f := start(t, options{})
	f.loaded()
	f.app.WaitUntil(5*time.Second, func() bool { return len(f.core.CallsTo(typingstats.MethodAccount)) >= 1 })
	var first struct {
		Directory string `json:"directory"`
		Agent     string `json:"client_agent"`
		Action    struct {
			Operation  string `json:"operation"`
			Statistics string `json:"statistics_directory"`
			Day        string `json:"day"`
			Platform   string `json:"platform"`
		} `json:"action"`
	}
	_ = json.Unmarshal(f.core.CallsTo(typingstats.MethodAccount)[0].Params, &first)
	if first.Directory != account || first.Agent != desktopAgent || first.Action.Operation != "typing_upload" || first.Action.Statistics != dir || first.Action.Day != today || first.Action.Platform != "macos" {
		t.Errorf("entry upload %+v", first)
	}
	f.app.WaitUntil(5*time.Second, func() bool { return f.app.Enabled("upload-switch") })
	f.app.Press("upload-switch")
	f.app.WaitFor("upload-message", 5*time.Second)
	if got := f.app.Find("upload-message").Text; got != "已打开上传，最近 7 天的每日计数已传到你的水杉账号。" {
		t.Errorf("message %q", got)
	}
	f.app.Find("upload-last")
	f.mu.Lock()
	f.uploadErr = rusttest.Failf("account_unavailable", nil)
	f.mu.Unlock()
	f.app.Press("upload-switch")
	f.app.WaitUntil(5*time.Second, func() bool {
		return f.app.Find("upload-message").Text == "已关闭上传，但云端的数据没有删掉，请联网后打开再关闭一次。"
	})
}

func TestSignedOutUploadCannotBeTurnedOn(t *testing.T) {
	f := start(t, options{signedOut: true})
	f.loaded()
	f.app.WaitFor("text:登录水杉账号后可以打开", 5*time.Second)
	if f.app.Enabled("upload-switch") {
		t.Error("the upload switch is enabled while signed out")
	}
}

// authAnswer is one native.authenticate reply the fake host gives.
type authAnswer struct {
	value any
	err   error
}

var (
	authenticated = authAnswer{value: map[string]any{"authenticated": true}}
	dismissed     = authAnswer{value: map[string]any{"authenticated": false}}
)

func TestPhonesAuthenticateBeforeReading(t *testing.T) {
	release := make(chan authAnswer, 1)
	f := start(t, options{platform: hostenv.PlatformIOS, mobile: true, can: []platform.Capability{platform.CanCallNative}, sessionStore: 7,
		native: func(name string, data any) (any, error) {
			if name == platform.NativeAuthenticate {
				a := <-release
				return a.value, a.err
			}
			return nil, nil
		}})
	f.app.WaitFor("statistics-gate", 5*time.Second)
	f.app.WaitUntil(5*time.Second, func() bool { return len(f.shell.nativeCalls()) == 1 })
	if len(f.core.CallsTo(typingstats.MethodStatistics)) != 0 || len(f.core.CallsTo(typingstats.MethodAccount)) != 0 {
		t.Fatal("the page read the statistics before authentication")
	}
	// A dismissed prompt is an answer, not an error: it keeps the gate closed.
	release <- dismissed
	f.app.WaitFor("text:未完成身份验证，请重试。", 5*time.Second)
	f.app.WaitUntil(5*time.Second, func() bool { return f.app.Enabled("statistics-gate-verify") })
	if len(f.core.CallsTo(typingstats.MethodStatistics)) != 0 || f.app.Exists("statistics-overview") {
		t.Fatal("a dismissed authentication let the page read")
	}
	release <- authAnswer{err: errors.New("host failed")}
	f.app.Press("statistics-gate-verify")
	f.app.WaitUntil(5*time.Second, func() bool { return len(f.shell.nativeCalls()) == 2 && f.app.Enabled("statistics-gate-verify") })
	f.app.Find("text:未完成身份验证，请重试。")
	if len(f.core.CallsTo(typingstats.MethodStatistics)) != 0 {
		t.Fatal("a failed authentication let the page read")
	}
	release <- authenticated
	f.app.Press("statistics-gate-verify")
	f.loaded()
	f.app.WaitUntil(5*time.Second, func() bool { return len(f.core.CallsTo(typingstats.MethodAccount)) >= 1 })
	var req struct {
		Directory    *string `json:"directory"`
		Agent        *string `json:"client_agent"`
		SessionStore uint64  `json:"session_store"`
	}
	_ = json.Unmarshal(f.core.CallsTo(typingstats.MethodAccount)[0].Params, &req)
	if req.Directory != nil || req.Agent != nil || req.SessionStore != 7 || len(f.core.CallsTo(caps.MethodClientAgent)) != 0 {
		t.Errorf("the phone's upload went to %s", f.core.CallsTo(typingstats.MethodAccount)[0].Params)
	}
	// The phone's arrangement: the options menu, a trend line and the calendar under 趋势.
	f.app.Find("statistics-options")
	f.app.Press("tab-" + typingstats.TabTrend)
	f.app.WaitFor("trend-line", 5*time.Second)
	f.app.Find("calendar")

	// A system sheet makes the app inactive: the page stays as it was, on its tab, without asking again.
	f.app.SetEnvironment(core.Environment{Locale: "zh-Hans", Idiom: core.IdiomPhone, Lifecycle: core.LifecycleInactive})
	f.app.SetEnvironment(core.Environment{Locale: "zh-Hans", Idiom: core.IdiomPhone, Lifecycle: core.LifecycleActive})
	f.app.Find("trend-line")
	if got := len(f.shell.nativeCalls()); got != 3 {
		t.Errorf("%d authentications after the app was inactive, want 3", got)
	}

	// Going to the background locks the page until the owner authenticates again.
	f.app.SetEnvironment(core.Environment{Locale: "zh-Hans", Idiom: core.IdiomPhone, Lifecycle: core.LifecycleBackground})
	f.app.WaitForGone("statistics-overview", 5*time.Second)
	release <- authenticated
	f.app.SetEnvironment(core.Environment{Locale: "zh-Hans", Idiom: core.IdiomPhone, Lifecycle: core.LifecycleActive})
	f.loaded()
	if got := len(f.shell.nativeCalls()); got != 4 {
		t.Errorf("%d authentications, want 4", got)
	}
}

func TestPageMethodsMatchTheirDescription(t *testing.T) {
	f := start(t, options{})
	raw, err := f.core.Call(context.Background(), "dispatch.describe", nil)
	if err != nil {
		t.Fatal(err)
	}
	var env struct {
		Value rust.Describe `json:"value"`
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		t.Fatal(err)
	}
	if err := rust.CheckMethods(env.Value, typingstats.Specs()...); err != nil {
		t.Fatal(err)
	}
}
