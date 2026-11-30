package editor_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"msime/settings-nsgo/internal/caps"
	"msime/settings-nsgo/internal/hostenv"
	"msime/settings-nsgo/internal/pages/skin"
	_ "msime/settings-nsgo/internal/pages/skin/editor"
	_ "msime/settings-nsgo/internal/pages/skin/local"
	"msime/settings-nsgo/internal/platform"
	"msime/settings-nsgo/internal/prefs"
	"msime/settings-nsgo/internal/rust"
	"msime/settings-nsgo/internal/rust/rusttest"
	"msime/settings-nsgo/internal/shell"
	"msime/settings-nsgo/internal/widgets/candidatepreview"
	"msime/settings-nsgo/internal/widgets/candidatepreview/previewtest"
)

func TestMain(m *testing.M) { nsgotest.Main(m) }

// noShell is a platform shell that can do nothing.
type noShell struct{}

func (noShell) Can(platform.Capability) bool                { return false }
func (noShell) OpenPanel(context.Context, string) error     { return platform.ErrUnavailable }
func (noShell) OpenLegacy(context.Context, string) error    { return platform.ErrUnavailable }
func (noShell) OpenURL(context.Context, string) error       { return platform.ErrUnavailable }
func (noShell) OpenDirectory(context.Context, string) error { return platform.ErrUnavailable }
func (noShell) CallNative(context.Context, string, any) (any, error) {
	return nil, platform.ErrUnavailable
}

// created is one candidate_skin_editor create the fake installer received.
type created struct {
	PackageID string            `json:"package_id"`
	Directory string            `json:"directory"`
	Manifest  string            `json:"manifest"`
	Files     map[string]string `json:"files"`
	Replace   bool              `json:"replace"`
}

type fixture struct {
	app   *nsgotest.App
	core  *rusttest.Core
	prefs *rusttest.Preferences
	fake  *previewtest.Fake
	store *prefs.Store
	dir   string

	mu      sync.Mutex
	creates []created
	// refuse is the code the next create fails with, "" to install.
	refuse, detail string
}

func (f *fixture) createCalls() []created {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]created(nil), f.creates...)
}

func start(t *testing.T, installed ...candidatepreview.Package) *fixture {
	t.Helper()
	dir := t.TempDir()
	f := &fixture{core: rusttest.New(rusttest.Options{Platform: hostenv.PlatformMacOS}), dir: dir}
	f.prefs = f.core.ServePreferences(dir, map[string]any{"global_theme": "system", "theme": "light", "candidate_layout": "vertical"})
	f.fake = previewtest.Serve(f.core, dir)
	f.fake.SetPackages(installed...)
	f.core.Handle(rust.Method{Name: "candidate_skin_editor", Shape: "buf", Args: []rust.Arg{{Name: "request", Enc: rust.EncJSON}}, Ret: "envelope"},
		func(params json.RawMessage) (any, error) {
			var req struct {
				Operation string `json:"operation"`
				created
			}
			if err := json.Unmarshal(params, &req); err != nil {
				return nil, rusttest.Failf(rust.CodeInvalidParams, nil)
			}
			if req.Operation != "create" || req.Directory != f.fake.SkinsDir() {
				return nil, rusttest.Failf("storage", nil)
			}
			f.mu.Lock()
			f.creates = append(f.creates, req.created)
			refuse, detail := f.refuse, f.detail
			f.refuse = ""
			f.mu.Unlock()
			if refuse != "" {
				extra := map[string]any{}
				if detail != "" {
					extra["detail"] = detail
				}
				return nil, rusttest.Failf(refuse, extra)
			}
			exists := false
			for _, p := range f.fake.Packages {
				if p.ID == req.PackageID {
					exists = true
				}
			}
			if exists && !req.Replace {
				return nil, rusttest.Failf("candidate_skin_exists", nil)
			}
			name := ""
			for _, line := range strings.Split(req.Manifest, "\n") {
				if v, ok := strings.CutPrefix(line, "name = "); ok {
					_ = json.Unmarshal([]byte(v), &name)
				}
			}
			var kept []candidatepreview.Package
			for _, p := range f.fake.Packages {
				if p.ID != req.PackageID {
					kept = append(kept, p)
				}
			}
			f.fake.SetPackages(append(kept, previewtest.Package(req.PackageID, name, "system", []string{"horizontal", "vertical"}, []string{"light", "dark"}))...)
			return map[string]any{"id": req.PackageID, "replaced": exists}, nil
		})
	host := map[string]json.RawMessage{"platform": json.RawMessage(`"macos"`), "candidate_skin_editor": json.RawMessage(`true`)}
	f.app = nsgotest.Start(t, func(cx *core.Scope) core.Node {
		client, err := rust.NewClient(context.Background(), f.core, rust.Options{Graph: cx, PollWait: 200 * time.Millisecond})
		if err != nil {
			t.Fatalf("NewClient: %v", err)
		}
		cx.Cleanup(func() { _ = client.Close() })
		f.store = prefs.Open(cx, client, dir)
		shell.Provide(cx, shell.Deps{Env: hostenv.Env{Platform: hostenv.PlatformMacOS}, Paths: hostenv.Paths{PreferencesDirectory: dir},
			Client: client, Prefs: f.store, Shell: noShell{}, Caps: caps.Caps{Platform: hostenv.PlatformMacOS, Host: host, Shell: noShell{}}})
		return core.View{Style: core.Style{Padding: core.All(16)}, Children: []core.Node{core.Dynamic(func(cx *core.Scope) core.Node {
			if f.store.State() != prefs.Ready {
				return core.View{}
			}
			return skin.New(cx)
		})}}
	}, nsgotest.Environment(core.Environment{Locale: "zh-Hans", Idiom: core.IdiomDesktop}), nsgotest.Size(1000, 4000))
	f.app.WaitUntil(5*time.Second, func() bool { return f.store.State() == prefs.Ready })
	f.app.WaitFor("tab-create", 5*time.Second)
	f.app.Press("tab-create")
	f.app.WaitFor("skin-editor", 5*time.Second)
	return f
}

func (f *fixture) name(text string) {
	f.app.Type("name-input", text)
	f.app.Submit("name-input")
}

func TestANewlyCreatedSkinAppearsInTheLocalList(t *testing.T) {
	f := start(t)
	f.name("Autumn Sun")
	f.app.WaitUntil(5*time.Second, func() bool { return f.app.Find("skin-id-input").Text == "autumn-sun" })
	f.app.Press("save")
	f.app.WaitFor("text:已保存「Autumn Sun」，它已出现在「本地皮肤」中。", 5*time.Second)
	calls := f.createCalls()
	if len(calls) != 1 {
		t.Fatalf("%d creates", len(calls))
	}
	c := calls[0]
	if c.PackageID != "autumn-sun" || c.Replace {
		t.Errorf("create %+v", c)
	}
	preview, err := base64.StdEncoding.DecodeString(c.Files["preview.png"])
	if err != nil || len(preview) < 8 || string(preview[1:4]) != "PNG" {
		t.Fatalf("the package's preview is not a PNG (%d bytes, %v)", len(preview), err)
	}
	for _, want := range []string{`id = "autumn-sun"`, `name = "Autumn Sun"`, `base = "system"`, `preview = "preview.png"`, "[candidate.light]", "[candidate.dark]"} {
		if !strings.Contains(c.Manifest, want) {
			t.Errorf("manifest lacks %q:\n%s", want, c.Manifest)
		}
	}
	f.app.Press("show-local")
	f.app.WaitFor("package-autumn-sun", 5*time.Second)
}

func TestSavingAgainUpdatesTheSameSkinAndUsingItFillsItsSlot(t *testing.T) {
	f := start(t)
	f.name("Mint")
	f.app.Press("save")
	f.app.WaitFor("save-notice", 5*time.Second)
	f.app.WaitFor("text:保存修改", 5*time.Second)
	f.app.Press("motion-enabled-switch")
	f.app.Press("save")
	f.app.WaitUntil(5*time.Second, func() bool { return len(f.createCalls()) == 2 })
	second := f.createCalls()[1]
	if !second.Replace || !strings.Contains(second.Manifest, "schema_version = 2") {
		t.Errorf("the second save %+v does not replace its own skin with motion on", second.Replace)
	}
	f.app.WaitFor("use-now", 5*time.Second)
	f.app.Press("use-now")
	f.app.WaitUntil(5*time.Second, func() bool { return f.prefs.Get("global_theme") == "custom" })
	custom, _ := f.prefs.Get("custom_theme").(map[string]any)
	if custom["candidate_skin"] != "mint" || custom["candidate_skin_dark"] != "mint" {
		t.Errorf("custom_theme %v", custom)
	}
	f.app.WaitForGone("use-now", 5*time.Second)
}

func TestReplacingAnotherSkinAsksFirst(t *testing.T) {
	f := start(t, previewtest.Package("mint", "薄荷", "system", []string{"vertical"}, []string{"light"}))
	f.name("Mint")
	// The derived id steps around the installed one, so replacing it takes typing its id.
	f.app.WaitUntil(5*time.Second, func() bool { return f.app.Find("skin-id-input").Text == "mint-2" })
	f.app.Clear("skin-id-input")
	f.app.Type("skin-id-input", "mint")
	f.app.Submit("skin-id-input")
	f.app.WaitFor("text:本地已有 ID 为“mint”的皮肤「薄荷」，保存时会先问你是否替换它。", 5*time.Second)
	f.app.Press("save")
	f.app.WaitFor("editor-confirm", 5*time.Second)
	f.app.Find("text:本地已有 ID 为“mint”的皮肤「薄荷」。保存会整体替换它，原来的配色和图片都不再保留。")
	f.app.Press("editor-confirm-ok")
	f.app.WaitFor("text:已替换「Mint」，它已出现在「本地皮肤」中。", 5*time.Second)
	calls := f.createCalls()
	if len(calls) != 2 || calls[0].Replace || !calls[1].Replace {
		t.Fatalf("creates %+v", calls)
	}
}

func TestProblemsAreShownBeforeAnythingIsSaved(t *testing.T) {
	f := start(t)
	f.app.Press("layout-horizontal")
	f.app.Press("layout-vertical")
	f.app.Press("save")
	f.app.WaitFor("save-problems", 5*time.Second)
	f.app.Find("text:· 请给皮肤起个名字。")
	f.app.Find("text:· 请填写皮肤 ID。")
	f.app.Find("text:· 至少选择一种候选排列（横排或竖排）。")
	if n := len(f.createCalls()); n != 0 {
		t.Errorf("%d creates with problems", n)
	}
}

func TestTheInstallersRefusalIsWordedByItsCode(t *testing.T) {
	f := start(t)
	f.name("Broken")
	f.mu.Lock()
	f.refuse, f.detail = "candidate_skin_package", "invalid decoration"
	f.mu.Unlock()
	f.app.Press("save")
	f.app.WaitFor("save-error", 5*time.Second)
	if got := f.app.Find("save-error").Text; got != "皮肤没有通过校验：装饰图的设置无效：顶部留白和宽度都要大于 0，并且要选一张图片。" {
		t.Errorf("save error %q", got)
	}
}

func TestAPickedBackgroundGoesIntoThePackage(t *testing.T) {
	f := start(t)
	f.app.PickImages = func(core.PickRequest) []core.PickedFile {
		return []core.PickedFile{{Name: "bg.png", MIME: "image/png", Data: previewtest.PNG(30, 20)}}
	}
	f.app.Press("background-pick")
	f.app.WaitFor("text:bg.png · 30×20 · 1 KB", 5*time.Second)
	f.name("Bg")
	f.app.Press("save")
	f.app.WaitUntil(5*time.Second, func() bool { return len(f.createCalls()) == 1 })
	c := f.createCalls()[0]
	if c.Files["background.png"] == "" || !strings.Contains(c.Manifest, `image = "background.png"`) || !strings.Contains(c.Manifest, `fit = "cover"`) {
		t.Errorf("the package lacks its background:\n%s", c.Manifest)
	}
}

func TestTheDraftSurvivesSwitchingTabs(t *testing.T) {
	f := start(t)
	f.name("Keep Me")
	f.app.Press("tab-local")
	f.app.WaitForGone("skin-editor", 5*time.Second)
	f.app.Press("tab-create")
	f.app.WaitFor("skin-editor", 5*time.Second)
	if got := f.app.Find("name-input").Text; got != "Keep Me" {
		t.Errorf("the name after switching back is %q", got)
	}
}
