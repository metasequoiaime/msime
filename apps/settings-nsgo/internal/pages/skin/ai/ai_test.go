package ai_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"math/rand/v2"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"msime/settings-nsgo/internal/caps"
	"msime/settings-nsgo/internal/hostenv"
	"msime/settings-nsgo/internal/pages/skin/ai"
	"msime/settings-nsgo/internal/pages/skin/editor/keyboard"
	"msime/settings-nsgo/internal/platform"
	"msime/settings-nsgo/internal/prefs"
	"msime/settings-nsgo/internal/rust"
	"msime/settings-nsgo/internal/rust/rusttest"
	"msime/settings-nsgo/internal/shell"
	"msime/settings-nsgo/internal/widgets/candidatepreview/previewtest"
)

func TestMain(m *testing.M) { nsgotest.Main(m) }

type noShell struct{}

func (noShell) Can(platform.Capability) bool                { return false }
func (noShell) OpenPanel(context.Context, string) error     { return platform.ErrUnavailable }
func (noShell) OpenLegacy(context.Context, string) error    { return platform.ErrUnavailable }
func (noShell) OpenURL(context.Context, string) error       { return platform.ErrUnavailable }
func (noShell) OpenDirectory(context.Context, string) error { return platform.ErrUnavailable }
func (noShell) CallNative(context.Context, string, any) (any, error) {
	return nil, platform.ErrUnavailable
}

type fixture struct {
	app   *nsgotest.App
	core  *rusttest.Core
	prefs *rusttest.Preferences

	mu       sync.Mutex
	requests []map[string]any
	release  chan []ai.Proposal
	cancels  int
	saved    []map[string]any
	publish  []map[string]any

	// shown unmounts the tab when set false, as leaving it does.
	shown *core.Signal[bool]
	// held, when set before a draw, holds job.start's reply once the core queued the job, closing reached, until it is closed.
	held    chan struct{}
	reached chan struct{}
}

// heldCore is the fixture's core as the client's transport, holding job.start's reply while the fixture asks, as a slow host channel does.
type heldCore struct {
	*rusttest.Core
	f *fixture
}

func (h heldCore) Call(ctx context.Context, method string, params []byte) ([]byte, error) {
	reply, err := h.Core.Call(ctx, method, params)
	if method == "job.start" {
		h.f.mu.Lock()
		held, reached := h.f.held, h.f.reached
		h.f.mu.Unlock()
		if held != nil {
			close(reached)
			<-held
		}
	}
	return reply, err
}

func proposals() []ai.Proposal {
	art := base64.StdEncoding.EncodeToString(previewtest.PNG(32, 24))
	var out []ai.Proposal
	for i, name := range []string{"狐狸茶屋", "鲸鱼邮局", "猫咪书店"} {
		d := keyboard.Default()
		d.Background = uint32(0x102030 + i)
		out = append(out, ai.Proposal{Name: name, Description: name + "的说明", Design: d, ArtworkPrompt: "p",
			Artwork: ai.Artwork{B64JSON: art, MimeType: "image/png", Width: 32, Height: 24}})
	}
	return out
}

func start(t *testing.T, host map[string]any) *fixture {
	t.Helper()
	dir := t.TempDir()
	f := &fixture{core: rusttest.New(rusttest.Options{Platform: hostenv.PlatformIOS}), release: make(chan []ai.Proposal, 1)}
	f.prefs = f.core.ServePhonePreferences(dir, map[string]any{"global_theme": "system"})
	f.core.HandleJob(rust.Method{Name: "ai_skin_generate", Shape: "buf", Args: []rust.Arg{{Name: "request", Enc: rust.EncJSON}}, Ret: "envelope", Job: rust.JobRequired, Store: true},
		func(job *rusttest.Job, params json.RawMessage) (any, error) {
			var req map[string]any
			_ = json.Unmarshal(params, &req)
			f.mu.Lock()
			f.requests = append(f.requests, req)
			f.mu.Unlock()
			job.Progress(map[string]int{"completed": 1})
			select {
			case p := <-f.release:
				return p, nil
			case <-job.Cancelled():
				f.mu.Lock()
				f.cancels++
				f.mu.Unlock()
				return nil, rusttest.Failf("ai_skin_cancelled", nil)
			}
		})
	f.core.Handle(rust.Method{Name: "custom_skin_library", Shape: "buf", Args: []rust.Arg{{Name: "request", Enc: rust.EncJSON}}, Ret: "envelope"},
		func(params json.RawMessage) (any, error) {
			var req map[string]any
			_ = json.Unmarshal(params, &req)
			f.mu.Lock()
			defer f.mu.Unlock()
			if a, ok := req["action"].(map[string]any); ok {
				f.saved = append(f.saved, a)
			}
			var items []map[string]any
			for i, a := range f.saved {
				items = append(items, map[string]any{"id": "00000000-0000-4000-8000-00000000000" + string(rune('1'+i)), "name": a["name"], "design": a["design"]})
			}
			if items == nil {
				items = []map[string]any{}
			}
			return items, nil
		})
	f.core.Handle(rust.Method{Name: "community", Shape: "buf", Args: []rust.Arg{{Name: "request", Enc: rust.EncJSON}}, Ret: "envelope", Job: rust.JobAllowed, Store: true},
		func(params json.RawMessage) (any, error) {
			var req map[string]any
			_ = json.Unmarshal(params, &req)
			f.mu.Lock()
			f.publish = append(f.publish, req)
			f.mu.Unlock()
			return nil, nil
		})
	f.core.Handle(rust.Method{Name: "typing_statistics", Shape: "buf", Args: []rust.Arg{{Name: "request", Enc: rust.EncJSON}}, Ret: "envelope"},
		func(json.RawMessage) (any, error) { return map[string]bool{"recorded": true}, nil })
	raw := map[string]json.RawMessage{}
	for k, v := range host {
		b, _ := json.Marshal(v)
		raw[k] = b
	}
	var store *prefs.Store
	f.app = nsgotest.Start(t, func(cx *core.Scope) core.Node {
		client, err := rust.NewClient(context.Background(), heldCore{Core: f.core, f: f}, rust.Options{Graph: cx, PollWait: 200 * time.Millisecond})
		if err != nil {
			t.Fatalf("NewClient: %v", err)
		}
		cx.Cleanup(func() { _ = client.Close() })
		store = prefs.Open(cx, client, dir)
		f.shown = core.NewSignal(cx, true)
		shell.Provide(cx, shell.Deps{Env: hostenv.Env{Platform: hostenv.PlatformIOS, Mobile: true}, Paths: hostenv.Paths{PreferencesDirectory: dir},
			Client: client, Prefs: store, Shell: noShell{}, Caps: caps.Caps{Platform: hostenv.PlatformIOS, Mobile: true, Host: raw, Shell: noShell{}}})
		return core.View{Style: core.Style{Padding: core.All(16)}, Children: []core.Node{core.Dynamic(func(cx *core.Scope) core.Node {
			if store.State() != prefs.Ready || !f.shown.Get() {
				return core.View{}
			}
			if !ai.Offered(cx) {
				return core.Text{Content: "—", TestID: "not-offered"}
			}
			return ai.New(cx)
		})}}
	}, nsgotest.Environment(core.Environment{Locale: "zh-Hans", Idiom: core.IdiomPhone}), nsgotest.Size(420, 4000))
	f.app.WaitUntil(5*time.Second, func() bool { return f.app.Exists("ai-skins") || f.app.Exists("not-offered") })
	return f
}

func TestAIGenerationCanBeCancelled(t *testing.T) {
	f := start(t, nil)
	f.app.Press("ai-draw")
	f.app.WaitFor("ai-progress", 5*time.Second)
	f.app.WaitUntil(5*time.Second, func() bool {
		return f.app.Find("ai-progress").Text == "主题插画已完成 1/3，可能需要几分钟…"
	})
	if f.app.Enabled("ai-draw") {
		t.Error("a second draw can start while one runs")
	}
	f.app.Press("ai-cancel")
	f.app.WaitFor("text:已取消生成", 5*time.Second)
	f.app.WaitForGone("ai-progress", 5*time.Second)
	f.app.WaitUntil(5*time.Second, func() bool { f.mu.Lock(); defer f.mu.Unlock(); return f.cancels == 1 })
	if !f.app.Enabled("ai-draw") {
		t.Error("the draw button stays locked after cancelling")
	}
	if n := len(f.core.CallsTo("job.cancel")); n != 1 {
		t.Errorf("%d job.cancel calls", n)
	}
	f.mu.Lock()
	req := f.requests[0]
	f.mu.Unlock()
	id, _ := req["request_id"].(string)
	prompt, _ := req["prompt"].(string)
	if !strings.HasPrefix(id, "ai-skin-") || len(id) > 96 || !strings.Contains(prompt, "随机皮肤抽卡") {
		t.Errorf("ai_skin_generate %v", req)
	}
	if _, ok := req["directory"]; ok {
		t.Error("a phone's request names an account directory; its core injects the session store")
	}
	// A late cancellation result never shows as a failure.
	if f.app.Exists("text:已取消这次抽卡。") {
		t.Error("the cancelled job's failure was shown")
	}
}

func TestLeavingTheTabWhileADrawStartsCancelsIt(t *testing.T) {
	f := start(t, nil)
	f.mu.Lock()
	f.held, f.reached = make(chan struct{}), make(chan struct{})
	f.mu.Unlock()
	f.app.Press("ai-draw")
	select {
	case <-f.reached:
	case <-time.After(5 * time.Second):
		t.Fatal("the draw never reached the core")
	}
	f.app.Post(func() { f.shown.Set(false) })
	f.app.WaitForGone("ai-skins", 5*time.Second)
	close(f.held)
	f.app.WaitUntil(5*time.Second, func() bool { f.mu.Lock(); defer f.mu.Unlock(); return f.cancels == 1 })
}

func TestLeavingTheTabCancelsARunningDraw(t *testing.T) {
	f := start(t, nil)
	f.app.Press("ai-draw")
	f.app.WaitFor("ai-progress", 5*time.Second)
	f.app.Post(func() { f.shown.Set(false) })
	f.app.WaitForGone("ai-skins", 5*time.Second)
	f.app.WaitUntil(5*time.Second, func() bool { f.mu.Lock(); defer f.mu.Unlock(); return f.cancels == 1 })
}

func TestADrawShowsThreeSkinsToWearKeepAndPublish(t *testing.T) {
	f := start(t, nil)
	f.app.Press("ai-draw")
	f.app.WaitFor("ai-progress", 5*time.Second)
	f.release <- proposals()
	f.app.WaitFor("ai-proposal-2", 5*time.Second)
	f.app.Find("text:再抽三张")
	f.app.Press("ai-save-0")
	f.app.WaitFor("text:已保存到“我的皮肤”。", 5*time.Second)
	f.app.WaitUntil(5*time.Second, func() bool { return !f.app.Enabled("ai-save-0") })
	f.mu.Lock()
	saved := f.saved[0]
	f.mu.Unlock()
	design, _ := saved["design"].(map[string]any)
	if saved["name"] != "狐狸茶屋" || design["photo"] == nil || design["keyOpacity"] != 0.92 || design["photoShade"] != 0.08 {
		t.Errorf("saved %v", saved)
	}
	f.app.Press("ai-use-1")
	f.app.WaitUntil(5*time.Second, func() bool { return f.prefs.Get("global_theme") == "custom" })
	custom, _ := f.prefs.Get("custom_theme").(map[string]any)
	if d, ok := keyboard.FromValue(custom["keyboard"]); !ok || d.Background != 0x102031 {
		t.Errorf("custom_theme %v", custom)
	}
	f.app.Press("ai-publish-0")
	f.app.WaitFor("ai-publish-dialog", 5*time.Second)
	if f.app.Enabled("ai-publish-submit") {
		t.Error("publishing is possible before agreeing")
	}
	f.app.Press("publish-agree")
	f.app.Press("ai-publish-submit")
	f.app.WaitFor("text:已发布到社区。", 5*time.Second)
	f.mu.Lock()
	req := f.publish[0]
	f.mu.Unlock()
	action, _ := req["action"].(map[string]any)
	if action["operation"] != "keyboard_skin_publish" || action["name"] != "狐狸茶屋" || action["description"] != "狐狸茶屋的说明" || action["category"] != "other" ||
		action["id"] != "00000000-0000-4000-8000-000000000001" {
		t.Errorf("publish %v", req)
	}
}

func TestHostsWithoutAIGenerationOfferNoTab(t *testing.T) {
	f := start(t, map[string]any{"ai_generation": false})
	f.app.Find("not-offered")
}

func TestAGenerationErrorIsWordedByItsCode(t *testing.T) {
	f := start(t, nil)
	f.core.HandleJob(rust.Method{Name: "ai_skin_generate", Job: rust.JobRequired}, func(*rusttest.Job, json.RawMessage) (any, error) {
		return nil, rusttest.Failf("account_rate_limited", map[string]any{"retry_after_seconds": 60})
	})
	f.app.Press("ai-draw")
	f.app.WaitFor("text:请求过于频繁，请稍后再试。", 5*time.Second)
}

func TestThePromptNamesThreeDifferentScenes(t *testing.T) {
	r := rand.New(rand.NewPCG(3, 4))
	p := ai.Prompt(r.Shuffle)
	_, scenes, _ := strings.Cut(p, "每套对应一个场景：")
	scenes, _, _ = strings.Cut(scenes, "。")
	parts := strings.Split(scenes, "；")
	if len(parts) != 3 || parts[0] == parts[1] || parts[1] == parts[2] || parts[0] == parts[2] {
		t.Errorf("prompt scenes %v", parts)
	}
}
