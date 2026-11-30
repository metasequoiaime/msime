package account_test

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"msime/settings-nsgo/internal/caps"
	"msime/settings-nsgo/internal/hostenv"
	"msime/settings-nsgo/internal/pages/account"
	"msime/settings-nsgo/internal/pages/community/home"
	"msime/settings-nsgo/internal/platform"
	"msime/settings-nsgo/internal/prefs"
	"msime/settings-nsgo/internal/rust"
	"msime/settings-nsgo/internal/rust/rusttest"
	"msime/settings-nsgo/internal/shell"
)

func TestMain(m *testing.M) { nsgotest.Main(m) }

const (
	accountDir = "/state/account"
	prefsDir   = "/state/prefs"
	agent      = "msime-macos/0.1.0 (Mac14,2; macOS 15.1; edition=full)"
	userID     = "0b1d4c8e-5f3a-4e2b-9c7d-1a2b3c4d5e6f"
)

type recorder struct {
	can    map[platform.Capability]bool
	mu     sync.Mutex
	panels []string
	native []string
	urls   []string
}

func (r *recorder) Can(c platform.Capability) bool { return r.can[c] }
func (r *recorder) OpenPanel(_ context.Context, s string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.panels = append(r.panels, s)
	return nil
}
func (r *recorder) OpenLegacy(context.Context, string) error    { return platform.ErrUnavailable }
func (r *recorder) OpenDirectory(context.Context, string) error { return platform.ErrUnavailable }
func (r *recorder) OpenURL(_ context.Context, u string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.urls = append(r.urls, u)
	return nil
}
func (r *recorder) CallNative(_ context.Context, name string, _ any) (any, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.native = append(r.native, name)
	return map[string]any{}, nil
}

func (r *recorder) seen(list *[]string) []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]string(nil), *list...)
}

// server is the account service as the core answers it, by operation.
type server struct {
	mu       sync.Mutex
	requests []map[string]any
	answers  map[string]func(req map[string]any, job *rusttest.Job) (any, error)
	user     map[string]any
}

func (s *server) handle(job *rusttest.Job, params json.RawMessage) (any, error) {
	var req map[string]any
	if err := json.Unmarshal(params, &req); err != nil {
		return nil, err
	}
	action, _ := req["action"].(map[string]any)
	op, _ := action["operation"].(string)
	s.mu.Lock()
	s.requests = append(s.requests, req)
	answer := s.answers[op]
	s.mu.Unlock()
	if answer != nil {
		return answer(req, job)
	}
	return nil, rusttest.Failf("account_unavailable", nil)
}

func (s *server) set(op string, fn func(req map[string]any, job *rusttest.Job) (any, error)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.answers[op] = fn
}

// ops returns the requests of operation op.
func (s *server) ops(op string) []map[string]any {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []map[string]any
	for _, r := range s.requests {
		if a, _ := r["action"].(map[string]any); a["operation"] == op {
			out = append(out, r)
		}
	}
	return out
}

func user(name string) map[string]any {
	return map[string]any{"id": userID, "displayName": name, "preferredName": name, "createdAt": "2026-01-02T03:04:05Z", "email": "lu@example.com"}
}

func answer(v any) func(map[string]any, *rusttest.Job) (any, error) {
	return func(map[string]any, *rusttest.Job) (any, error) { return v, nil }
}

type fixture struct {
	app   *nsgotest.App
	core  *rusttest.Core
	srv   *server
	shell *recorder
	prefs *rusttest.Preferences
	// shown keeps the page on screen; setting it false leaves the page.
	shown *core.Signal[bool]
}

type options struct {
	platform string
	signedIn bool
	can      []platform.Capability
	host     map[string]any
	before   func(*server)
}

func start(t *testing.T, o options) *fixture {
	t.Helper()
	return startOn(t, rusttest.New(rusttest.Options{Platform: o.platform}), o)
}

// startOn runs the page over c, to which it adds the account methods.
func startOn(t *testing.T, c *rusttest.Core, o options) *fixture {
	t.Helper()
	mobile := hostenv.IsMobile(o.platform)
	f := &fixture{core: c, shell: &recorder{can: map[platform.Capability]bool{}},
		srv: &server{answers: map[string]func(map[string]any, *rusttest.Job) (any, error){}}}
	for _, c := range o.can {
		f.shell.can[c] = true
	}
	if mobile {
		f.prefs = f.core.ServePhonePreferences(prefsDir, map[string]any{})
	} else {
		f.prefs = f.core.ServePreferences(prefsDir, map[string]any{})
	}
	request := []rust.Arg{{Name: "request", Enc: rust.EncJSON}}
	f.core.HandleJob(rust.Method{Name: "account", Shape: "buf", Args: request, Ret: "envelope", Job: rust.JobAllowed, Store: true}, f.srv.handle)
	f.core.Handle(rust.Method{Name: "account_name", Shape: "buf", Args: request, Ret: "envelope"}, func(params json.RawMessage) (any, error) {
		var r struct {
			Name string `json:"name"`
		}
		_ = json.Unmarshal(params, &r)
		n := strings.TrimSpace(r.Name)
		valid := n != "" && len([]rune(n)) <= 64 && !strings.ContainsAny(n, "\n\r\t")
		return map[string]any{"normalized": n, "preferred": n, "valid": valid, "maximum_chars": 64, "maximum_utf16_units": 128}, nil
	})
	f.core.Handle(rust.Method{Name: "client_agent", Shape: "buf", Args: request, Ret: "envelope"}, func(json.RawMessage) (any, error) { return agent, nil })
	f.srv.set("providers", answer(map[string]any{"email": true, "phone": true, "google": true, "apple": false, "huawei": false}))
	if o.signedIn {
		f.srv.set("status", answer(map[string]any{"user": user("小鹿")}))
	} else {
		f.srv.set("status", answer(map[string]any{"user": nil}))
	}
	f.srv.set("profile", answer(map[string]any{"user": user("小鹿"), "providers": []string{"email", "google"},
		"providerNames": map[string]string{"email": "邮箱", "google": "Google"}}))
	if o.before != nil {
		o.before(f.srv)
	}
	host := map[string]json.RawMessage{"device_model": json.RawMessage(`"Mac14,2"`), "os_version": json.RawMessage(`"15.1"`),
		"edition": json.RawMessage(`{"id":"full"}`)}
	for k, v := range o.host {
		b, _ := json.Marshal(v)
		host[k] = b
	}
	idiom := core.IdiomDesktop
	if mobile {
		idiom = core.IdiomPhone
	}
	paths := hostenv.Paths{PreferencesDirectory: prefsDir, AccountDirectory: accountDir}
	if mobile {
		paths.AccountDirectory = ""
	}
	var store *prefs.Store
	f.app = nsgotest.Start(t, func(cx *core.Scope) core.Node {
		client, err := rust.NewClient(context.Background(), f.core, rust.Options{Graph: cx, PollWait: 200 * time.Millisecond, SessionStore: map[bool]uint64{true: 7}[mobile]})
		if err != nil {
			t.Fatalf("NewClient: %v", err)
		}
		cx.Cleanup(func() { _ = client.Close() })
		store = prefs.Open(cx, client, prefsDir)
		shell.Provide(cx, shell.Deps{Env: hostenv.Env{Platform: o.platform, Mobile: mobile}, Paths: paths, Client: client, Prefs: store, Shell: f.shell,
			Caps: caps.Caps{Platform: o.platform, Mobile: mobile, Host: host, Shell: f.shell}})
		f.shown = core.NewSignal(cx, true)
		return core.View{Style: core.Style{Padding: core.All(16)}, Children: []core.Node{core.Show{When: f.shown.Get, Then: account.New}}}
	}, nsgotest.Environment(core.Environment{Locale: "zh-Hans", Idiom: idiom}), nsgotest.Size(900, 2400))
	f.app.WaitUntil(5*time.Second, func() bool { return !f.app.Exists("text:正在读取账号状态…") })
	return f
}

func (f *fixture) action(req map[string]any) map[string]any {
	a, _ := req["action"].(map[string]any)
	return a
}

func TestEmailCodeSignInAsksForConsentThenSendsTheRequestsByDirectoryAndAgent(t *testing.T) {
	f := start(t, options{platform: hostenv.PlatformMacOS, can: []platform.Capability{platform.CanOpenURL}})
	f.srv.set("request_code", answer(map[string]any{"challengeId": "challenge-1", "expiresIn": 300}))
	f.srv.set("login", answer(map[string]any{"user": user("小鹿")}))
	status := f.srv.ops("status")
	if len(status) != 1 || status[0]["directory"] != accountDir || status[0]["client_agent"] != agent {
		t.Fatalf("status requests %v", status)
	}
	f.app.Press("channel-email")
	f.app.Type("target", "  lu@example.com ")
	f.app.Press("request-code")
	f.app.WaitFor("consent-prompt", 5*time.Second)
	if len(f.srv.ops("request_code")) != 0 {
		t.Fatal("a code was asked for without the consent")
	}
	f.app.Press("consent-agree")
	f.app.WaitForGone("consent-prompt", 5*time.Second)
	f.app.Press("request-code")
	f.app.WaitUntil(5*time.Second, func() bool { return len(f.srv.ops("request_code")) == 1 })
	req := f.srv.ops("request_code")[0]
	if a := f.action(req); a["provider"] != "email" || a["target"] != "lu@example.com" || req["directory"] != accountDir || req["client_agent"] != agent {
		t.Fatalf("request_code request %v", req)
	}
	if _, has := req["session_store"]; has {
		t.Errorf("a desktop request named a session store: %v", req)
	}
	f.app.WaitFor("text:验证码已发送，请查收。", 5*time.Second)
	f.app.WaitFor("text:60 秒后可重新发送", 5*time.Second)
	f.app.Type("code", "12a3-456")
	if !f.app.Enabled("sign-in-code") {
		t.Fatal("six digits do not enable the sign-in")
	}
	f.app.Press("sign-in-code")
	f.app.WaitUntil(5*time.Second, func() bool { return len(f.srv.ops("login")) == 1 })
	login := f.action(f.srv.ops("login")[0])
	if login["challenge_id"] != "challenge-1" || login["code"] != "123456" || len(login) != 3 {
		t.Fatalf("login action %v", login)
	}
	f.app.WaitFor("profile-card", 5*time.Second)
	f.app.WaitFor("text:登录成功。", 5*time.Second)
	if len(f.srv.ops("profile")) != 1 {
		t.Errorf("%d profile reads after the sign-in", len(f.srv.ops("profile")))
	}
}

func TestTheResendCountdownRunsDownAndAnExpiredCodeCannotSignIn(t *testing.T) {
	f := start(t, options{platform: hostenv.PlatformLinux})
	f.srv.set("request_code", answer(map[string]any{"challengeId": "c", "expiresIn": 30}))
	f.app.Press("consent-agree")
	f.app.Press("channel-phone")
	f.app.Type("target", "+8613800000000")
	f.app.Press("request-code")
	f.app.WaitFor("text:60 秒后可重新发送", 5*time.Second)
	f.app.Advance(31 * time.Second)
	f.app.WaitFor("text:验证码已过期，请重新获取", 5*time.Second)
	f.app.Type("code", "123456")
	if f.app.Enabled("sign-in-code") {
		t.Error("an expired code can be sent")
	}
	f.app.Advance(30 * time.Second)
	f.app.WaitFor("text:获取验证码", 5*time.Second)
}

func TestARateLimitSaysHowLongToWait(t *testing.T) {
	f := start(t, options{platform: hostenv.PlatformMacOS})
	f.srv.set("request_code", func(map[string]any, *rusttest.Job) (any, error) {
		return nil, rusttest.Failf("account_rate_limited", map[string]any{"retry_after_seconds": 90})
	})
	f.app.Press("consent-agree")
	f.app.Press("channel-email")
	f.app.Type("target", "lu@example.com")
	f.app.Press("request-code")
	f.app.WaitFor("text:操作过于频繁，请约 2 分钟后再试。", 5*time.Second)
	f.srv.set("request_code", func(map[string]any, *rusttest.Job) (any, error) {
		return nil, rusttest.Failf("account_rate_limited", nil)
	})
	f.app.Press("request-code")
	f.app.WaitFor("text:操作过于频繁，请稍后再试。", 5*time.Second)
}

func TestGoogleSignInRunsAsAJobOnTheSameSessionAndCancelEndsIt(t *testing.T) {
	f := start(t, options{platform: hostenv.PlatformMacOS, can: []platform.Capability{platform.CanOpenURL}})
	started := make(chan struct{})
	f.srv.set("google_login", func(_ map[string]any, job *rusttest.Job) (any, error) {
		close(started)
		<-job.Cancelled()
		return nil, rusttest.Failf("account_cancelled", nil)
	})
	f.app.Press("consent-agree")
	f.app.Press("google")
	f.app.WaitFor("text:正在等待浏览器完成 Google 登录…", 5*time.Second)
	<-started
	starts := f.core.CallsTo("job.start")
	if len(starts) != 1 {
		t.Fatalf("%d job starts", len(starts))
	}
	var start struct {
		Method string         `json:"method"`
		Params map[string]any `json:"params"`
	}
	if err := json.Unmarshal(starts[0].Params, &start); err != nil {
		t.Fatal(err)
	}
	status := f.srv.ops("status")[0]
	// The dispatcher's cancel copies directory and client_agent from these params; the same two as every other request make it the same session.
	if start.Method != "account" || start.Params["directory"] != status["directory"] || start.Params["client_agent"] != status["client_agent"] {
		t.Fatalf("google_login job %s, status %v", starts[0].Params, status)
	}
	f.app.Press("google-cancel")
	f.app.WaitUntil(5*time.Second, func() bool { return len(f.core.CallsTo("job.cancel")) == 1 })
	f.app.WaitFor("text:使用 Google 登录", 5*time.Second)
	if f.app.Exists("account-error") {
		t.Errorf("a cancelled sign-in said %v", f.app.Texts())
	}
}

func TestGoogleSignInShowsWhereTheBrowserCanOpen(t *testing.T) {
	f := start(t, options{platform: hostenv.PlatformMacOS})
	if f.app.Exists("google") {
		t.Error("macOS offers Google without opening URLs")
	}
	w := start(t, options{platform: hostenv.PlatformWindows})
	w.app.WaitFor("google", 5*time.Second)
	m := start(t, options{platform: hostenv.PlatformAndroid, can: []platform.Capability{platform.CanOpenURL}})
	if m.app.Exists("google") {
		t.Error("a phone offers the browser sign-in")
	}
}

func TestLeavingThePageCancelsAWaitingGoogleSignIn(t *testing.T) {
	f := start(t, options{platform: hostenv.PlatformLinux, can: []platform.Capability{platform.CanOpenURL}})
	started := make(chan struct{})
	f.srv.set("google_login", func(_ map[string]any, job *rusttest.Job) (any, error) {
		close(started)
		<-job.Cancelled()
		return nil, rusttest.Failf("account_cancelled", nil)
	})
	f.app.Press("consent-agree")
	f.app.Press("google")
	<-started
	f.app.WaitUntil(5*time.Second, func() bool {
		return len(f.core.CallsTo("job.start")) == 1
	})
	f.app.Post(func() { f.shown.Set(false) })
	f.app.Settle()
	deadline := time.Now().Add(5 * time.Second)
	for len(f.core.CallsTo("job.cancel")) == 0 {
		if time.Now().After(deadline) {
			t.Fatal("the waiting sign-in was not cancelled")
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func TestSigningOutOfAllDevicesAsksFirst(t *testing.T) {
	f := start(t, options{platform: hostenv.PlatformWindows, signedIn: true})
	f.srv.set("logout", answer(nil))
	f.app.WaitFor("profile-card", 5*time.Second)
	f.app.Press("logout-all")
	f.app.WaitFor("confirm", 5*time.Second)
	if len(f.srv.ops("logout")) != 0 {
		t.Fatal("signed out before the confirmation")
	}
	f.app.Press("confirm-ok")
	f.app.WaitUntil(5*time.Second, func() bool { return len(f.srv.ops("logout")) == 1 })
	if a := f.action(f.srv.ops("logout")[0]); a["all"] != true {
		t.Errorf("logout action %v", a)
	}
	f.app.WaitFor("text:已退出所有设备。", 5*time.Second)
	f.app.WaitFor("sign-in", 5*time.Second)
}

func TestClosingTheAccountSaysWhenVoiceSamplesStayed(t *testing.T) {
	f := start(t, options{platform: hostenv.PlatformLinux, signedIn: true})
	f.srv.set("delete", answer(map[string]any{"voice_samples": map[string]any{"ok": false, "error": "account_network"}}))
	f.app.WaitFor("profile-card", 5*time.Second)
	f.app.Press("delete-open")
	f.app.Press("confirm-ok")
	f.app.WaitFor("text:账号已注销，但这台设备匿名账号名下的语音样本这次没能删除。", 5*time.Second)
}

func TestAnUnreadableSessionOffersToClearIt(t *testing.T) {
	f := start(t, options{platform: hostenv.PlatformMacOS, before: func(s *server) {
		s.set("status", func(map[string]any, *rusttest.Job) (any, error) { return nil, rusttest.Failf("account_storage", nil) })
	}})
	f.srv.set("forget", answer(nil))
	f.app.WaitFor("text:无法安全读取登录状态，请检查设备安全设置。", 5*time.Second)
	f.app.Press("clear-expired")
	f.app.WaitUntil(5*time.Second, func() bool { return len(f.srv.ops("forget")) == 1 })
	f.app.WaitFor("text:已清除失效登录状态。", 5*time.Second)
	f.app.WaitForGone("clear-expired", 5*time.Second)
}

func TestNoProvidersOffersARefresh(t *testing.T) {
	f := start(t, options{platform: hostenv.PlatformMacOS, before: func(s *server) {
		s.set("providers", func(map[string]any, *rusttest.Job) (any, error) {
			return nil, rusttest.Failf("account_unavailable", nil)
		})
	}})
	f.app.WaitFor("text:登录方式加载失败，请重试。", 5*time.Second)
	f.srv.set("providers", answer(map[string]any{"email": true, "phone": false}))
	f.app.Press("refresh-providers")
	f.app.WaitFor("channel-email", 5*time.Second)
	if f.app.Exists("channel-phone") || f.app.Exists("refresh-providers") {
		t.Errorf("after the refresh: %v", f.app.Texts())
	}
}

func TestRenamingChecksTheSharedRuleAndSavesTheNormalizedName(t *testing.T) {
	f := start(t, options{platform: hostenv.PlatformMacOS, signedIn: true})
	f.srv.set("rename", func(req map[string]any, _ *rusttest.Job) (any, error) {
		a, _ := req["action"].(map[string]any)
		name, _ := a["display_name"].(string)
		return map[string]any{"user": user(name), "providers": []string{"email"}, "providerNames": map[string]string{"email": "邮箱"}}, nil
	})
	f.app.WaitFor("profile-card", 5*time.Second)
	f.app.Press("profile-card")
	f.app.WaitFor("profile-dialog", 5*time.Second)
	f.app.WaitFor("text:#0B1D4C", 5*time.Second)
	f.app.WaitFor("text:邮箱、Google", 5*time.Second)
	// The field is built again when the first check brings the length limit, so typing waits for that answer.
	f.app.WaitFor("text:昵称会显示在社区作品中，已发布的作品也会同步更新。", 5*time.Second)
	f.app.Clear("nickname")
	f.app.Type("nickname", "  新名字 ")
	f.app.WaitFor("text:昵称会显示在社区作品中，已发布的作品也会同步更新。", 5*time.Second)
	f.app.Press("profile-save")
	f.app.WaitUntil(5*time.Second, func() bool { return len(f.srv.ops("rename")) == 1 })
	if a := f.action(f.srv.ops("rename")[0]); a["display_name"] != "新名字" {
		t.Errorf("rename action %v", a)
	}
	f.app.WaitFor("text:昵称已更新。", 5*time.Second)
	f.app.Press("profile-card")
	f.app.Press("copy-id")
	f.app.WaitFor("text:已复制", 5*time.Second)
	if f.app.Clipboard != userID {
		t.Errorf("copied %q", f.app.Clipboard)
	}
}

func TestSettingsSyncAppliesTheCloudDocumentAsItCame(t *testing.T) {
	doc := map[string]any{"revision": 3, "settings": map[string]any{"input_scheme": "wubi", "traditional": true}}
	f := start(t, options{platform: hostenv.PlatformLinux, signedIn: true, before: func(s *server) {
		s.set("preferences_schema", answer(map[string]any{"fields": map[string]any{}, "maximumBytes": 1, "updateMode": "merge", "revisionRequired": true}))
		s.set("preferences_load", answer(doc))
		s.set("preferences_apply", answer(map[string]any{"revision": 2}))
	}})
	f.app.WaitFor("text:云端版本：3", 5*time.Second)
	f.app.Press("sync-apply")
	f.app.Press("sync-confirm-ok")
	f.app.WaitUntil(5*time.Second, func() bool { return len(f.srv.ops("preferences_apply")) == 1 })
	a := f.action(f.srv.ops("preferences_apply")[0])
	got, _ := json.Marshal(a["preferences"])
	want, _ := json.Marshal(doc)
	if a["preferences_directory"] != prefsDir || a["user_id"] != userID || string(got) != string(want) {
		t.Errorf("preferences_apply action %v", a)
	}
	f.app.WaitFor("text:已应用云端设置。", 5*time.Second)
}

func TestQQBindingTakesTheEightDigitsAndWordsItsRefusals(t *testing.T) {
	f := start(t, options{platform: hostenv.PlatformMacOS, signedIn: true, before: func(s *server) {
		s.set("qq_links", answer(map[string]any{"links": []any{}}))
	}})
	f.srv.set("qq_link_redeem", func(map[string]any, *rusttest.Job) (any, error) {
		return nil, rusttest.Failf("account_qq_link_code_not_found", nil)
	})
	f.app.WaitFor("qq-code", 5*time.Second)
	f.app.Type("qq-code", "1234-5678")
	f.app.Press("qq-bind")
	f.app.WaitFor("text:绑定码不对或已过期（10 分钟内有效，只能用一次）。请在 QQ 群里重新发 /bind 拿一个新的。", 5*time.Second)
	if a := f.action(f.srv.ops("qq_link_redeem")[0]); a["code"] != "12345678" {
		t.Errorf("redeem action %v", a)
	}
	f.srv.set("qq_link_redeem", answer(map[string]any{"id": "42", "created_at": "2026-01-02T03:04:05Z"}))
	f.srv.set("qq_links", answer(map[string]any{"links": []any{map[string]any{"id": "42", "created_at": "2026-01-02T03:04:05Z"}}}))
	f.app.Press("qq-bind")
	f.app.WaitFor("text:绑定成功。", 5*time.Second)
	f.app.WaitFor("qq-unbind-42", 5*time.Second)
}

func TestMyContentRowsOpenTheCommunityAtTheirScope(t *testing.T) {
	plain := start(t, options{platform: hostenv.PlatformLinux, signedIn: true})
	plain.app.WaitFor("profile-card", 5*time.Second)
	if plain.app.Exists("published-dictionary") {
		t.Error("the rows show without a community service")
	}
	h := startWithCommunity(t)
	h.app.WaitFor("saved-reply", 5*time.Second)
	if h.app.Exists("published-skins") {
		t.Error("a desktop lists its published skins, which its 社区 page has no gallery for")
	}
	h.app.Press("saved-reply")
	if v, ok := home.Take(home.CategoryReply); !ok || v.Scope != home.ScopeSaved {
		t.Errorf("the reply gallery was asked for %+v, %v", v, ok)
	}
	h.app.Press("published-dictionary")
	if v, ok := home.Take(home.CategoryDictionary); !ok || v.Scope != home.ScopeMine {
		t.Errorf("the dictionary gallery was asked for %+v, %v", v, ok)
	}
}

// startWithCommunity is a signed-in Linux page whose core offers the community.
func startWithCommunity(t *testing.T) *fixture {
	t.Helper()
	core0 := rusttest.New(rusttest.Options{Platform: hostenv.PlatformLinux})
	core0.Handle(rust.Method{Name: "community", Shape: "buf", Args: []rust.Arg{{Name: "request", Enc: rust.EncJSON}}, Ret: "envelope", Job: rust.JobAllowed, Store: true},
		func(json.RawMessage) (any, error) { return nil, nil })
	return startOn(t, core0, options{platform: hostenv.PlatformLinux, signedIn: true})
}

func TestPhonesUseTheInjectedStoreAndOpenTheProfileAsASubView(t *testing.T) {
	f := start(t, options{platform: hostenv.PlatformAndroid, signedIn: true, can: []platform.Capability{platform.CanCallNative}})
	f.srv.set("logout", answer(nil))
	f.app.WaitFor("profile-card", 5*time.Second)
	for _, req := range f.srv.ops("status") {
		if _, has := req["directory"]; has || req["session_store"] != float64(7) {
			t.Fatalf("a phone request %v", req)
		}
		if _, has := req["client_agent"]; has {
			t.Fatalf("a phone request named a User-Agent: %v", req)
		}
	}
	if len(f.core.CallsTo("client_agent")) != 0 {
		t.Error("a phone assembled a User-Agent")
	}
	f.app.Press("profile-card")
	f.app.WaitFor("account-profile", 5*time.Second)
	f.app.Press("action-logout")
	f.app.Press("confirm-ok")
	f.app.WaitUntil(5*time.Second, func() bool { return len(f.srv.ops("logout")) == 1 })
	f.app.WaitFor("sign-in", 5*time.Second)
	f.app.WaitUntil(5*time.Second, func() bool { return len(f.shell.seen(&f.shell.native)) == 1 })
	if got := f.shell.seen(&f.shell.native); got[0] != platform.NativeSignedOut {
		t.Errorf("told the host %v", got)
	}
}

func TestTheConsentDocumentsOpenTheirPages(t *testing.T) {
	f := start(t, options{platform: hostenv.PlatformMacOS, can: []platform.Capability{platform.CanOpenURL}})
	f.app.Press("consent-terms")
	// Each press opens its page off the graph goroutine, so the second waits for the first to keep the order checkable.
	f.app.WaitUntil(5*time.Second, func() bool { return len(f.shell.seen(&f.shell.urls)) == 1 })
	f.app.Press("consent-privacy")
	f.app.WaitUntil(5*time.Second, func() bool { return len(f.shell.seen(&f.shell.urls)) == 2 })
	if got := f.shell.seen(&f.shell.urls); got[0] != account.TermsURL || got[1] != account.PrivacyURL {
		t.Errorf("opened %v", got)
	}
}
