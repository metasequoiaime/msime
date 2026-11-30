package privacy_test

import (
	"context"
	"encoding/json"
	"sync"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"msime/settings-nsgo/internal/caps"
	"msime/settings-nsgo/internal/hostenv"
	"msime/settings-nsgo/internal/pages/privacy"
	"msime/settings-nsgo/internal/platform"
	"msime/settings-nsgo/internal/prefs"
	"msime/settings-nsgo/internal/rust"
	"msime/settings-nsgo/internal/rust/rusttest"
	"msime/settings-nsgo/internal/shell"
)

func TestMain(m *testing.M) { nsgotest.Main(m) }

const dir = "/prefs"

type recorder struct {
	can  map[platform.Capability]bool
	mu   sync.Mutex
	urls []string
}

func (r *recorder) Can(c platform.Capability) bool              { return r.can[c] }
func (r *recorder) OpenPanel(context.Context, string) error     { return platform.ErrUnavailable }
func (r *recorder) OpenLegacy(context.Context, string) error    { return platform.ErrUnavailable }
func (r *recorder) OpenDirectory(context.Context, string) error { return platform.ErrUnavailable }
func (r *recorder) OpenURL(_ context.Context, u string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.urls = append(r.urls, u)
	return nil
}
func (r *recorder) CallNative(context.Context, string, any) (any, error) {
	return nil, platform.ErrUnavailable
}

type fixture struct {
	app   *nsgotest.App
	prefs *rusttest.Preferences
	store *prefs.Store
	shell *recorder
}

func start(t *testing.T, host map[string]any, signedIn, community bool) *fixture {
	t.Helper()
	c := rusttest.New(rusttest.Options{Platform: hostenv.PlatformAndroid})
	f := &fixture{shell: &recorder{can: map[platform.Capability]bool{platform.CanOpenURL: true}}}
	f.prefs = c.ServePhonePreferences(dir, map[string]any{})
	request := []rust.Arg{{Name: "request", Enc: rust.EncJSON}}
	if community {
		c.Handle(rust.Method{Name: "community", Shape: "buf", Args: request, Ret: "envelope", Job: rust.JobAllowed, Store: true}, func(json.RawMessage) (any, error) { return nil, nil })
	}
	c.Handle(rust.Method{Name: "account", Shape: "buf", Args: request, Ret: "envelope", Store: true}, func(json.RawMessage) (any, error) {
		if signedIn {
			return map[string]any{"user": map[string]any{"id": "u"}}, nil
		}
		return map[string]any{"user": nil}, nil
	})
	raw := map[string]json.RawMessage{}
	for k, v := range host {
		b, _ := json.Marshal(v)
		raw[k] = b
	}
	f.app = nsgotest.Start(t, func(cx *core.Scope) core.Node {
		client, err := rust.NewClient(context.Background(), c, rust.Options{Graph: cx, PollWait: 200 * time.Millisecond, SessionStore: 3})
		if err != nil {
			t.Fatalf("NewClient: %v", err)
		}
		cx.Cleanup(func() { _ = client.Close() })
		f.store = prefs.Open(cx, client, dir)
		shell.Provide(cx, shell.Deps{Env: hostenv.Env{Platform: hostenv.PlatformAndroid, Mobile: true}, Paths: hostenv.Paths{PreferencesDirectory: dir},
			Client: client, Prefs: f.store, Shell: f.shell, Caps: caps.Caps{Platform: hostenv.PlatformAndroid, Mobile: true, Host: raw, Shell: f.shell}})
		return privacy.New(cx)
	}, nsgotest.Environment(core.Environment{Locale: "zh-Hans", Idiom: core.IdiomPhone}), nsgotest.Size(420, 1600))
	f.app.WaitUntil(5*time.Second, func() bool { return f.store.State() == prefs.Ready })
	return f
}

func TestTheDataSentencesFollowTheAIHost(t *testing.T) {
	f := start(t, nil, true, true)
	f.app.WaitFor("text:语音和 AI 对话只在用的时候发出", 5*time.Second)
	f.app.Find("label:打的字留在手机上的说明")
	g := start(t, map[string]any{"ai_generation": false}, true, true)
	g.app.WaitFor("text:语音只在用的时候发出", 5*time.Second)
}

func TestUsageReportingIsOnByDefaultAndSaves(t *testing.T) {
	f := start(t, nil, true, true)
	if !f.app.Find("usage-reporting-switch").Props.Checked {
		t.Fatal("usage reporting is off by default")
	}
	f.app.Press("usage-reporting-switch")
	f.app.WaitUntil(5*time.Second, func() bool { return f.prefs.Get(privacy.UsageReportingKey) == false })
}

func TestBlockedAuthorsAskForASignInFirst(t *testing.T) {
	f := start(t, nil, false, true)
	f.app.WaitFor("text:登录后可用", 5*time.Second)
	f.app.WaitFor("blocked-authors-login", 5*time.Second)
	g := start(t, nil, true, true)
	g.app.WaitFor("blocked-authors-open", 5*time.Second)
	if !g.app.Enabled("blocked-authors-open") || g.app.Exists("text:登录后可用") {
		t.Errorf("a signed-in account: %v", g.app.Texts())
	}
	h := start(t, nil, true, false)
	if h.app.Exists("blocked-authors") {
		t.Error("blocked authors show without a community service")
	}
}

func TestThePolicyOpensInTheBrowser(t *testing.T) {
	f := start(t, nil, true, true)
	f.app.Press("policy-open")
	f.app.WaitUntil(5*time.Second, func() bool {
		f.shell.mu.Lock()
		defer f.shell.mu.Unlock()
		return len(f.shell.urls) == 1 && f.shell.urls[0] == privacy.PolicyURL
	})
}
