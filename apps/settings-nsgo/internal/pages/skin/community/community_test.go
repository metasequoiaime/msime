package community_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"regexp"
	"sync"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"msime/settings-nsgo/internal/caps"
	"msime/settings-nsgo/internal/hostenv"
	"msime/settings-nsgo/internal/pages/skin/community"
	"msime/settings-nsgo/internal/platform"
	"msime/settings-nsgo/internal/prefs"
	"msime/settings-nsgo/internal/rust"
	"msime/settings-nsgo/internal/rust/rusttest"
	"msime/settings-nsgo/internal/shell"
	"msime/settings-nsgo/internal/widgets/candidatepreview"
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

// recorded is one community request: its top level and its action.
type recorded struct {
	Request map[string]any
	Action  map[string]any
}

// answer is how the fake community answers an operation: a value, or a code to fail with.
type answer struct {
	value any
	code  string
}

type fixture struct {
	app  *nsgotest.App
	core *rusttest.Core
	fake *previewtest.Fake
	dir  string
	acct string

	mu       sync.Mutex
	requests []recorded
	answers  map[string][]answer
}

// on queues answers for an operation; the last one keeps answering.
func (f *fixture) on(op string, answers ...answer) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.answers[op] = append(f.answers[op], answers...)
}

func (f *fixture) ops(op string) []recorded {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []recorded
	for _, r := range f.requests {
		if r.Action["operation"] == op {
			out = append(out, r)
		}
	}
	return out
}

func skinEntry(id, packageID, name string, owned bool) community.Skin {
	return community.Skin{ID: id, PackageID: packageID, Name: name, Author: "作者", Version: "1.0", Downloads: 1234, RatingCount: 2, RatingAverage: 4.5,
		Owned: owned, Visibility: community.Public, UpdatedAt: "2026-11-01T00:00:00Z", Category: "nature", License: community.License{Assets: "CC-BY-4.0"}}
}

func start(t *testing.T, installed ...candidatepreview.Package) *fixture {
	t.Helper()
	dir := t.TempDir()
	f := &fixture{core: rusttest.New(rusttest.Options{Platform: hostenv.PlatformMacOS}), dir: dir, acct: t.TempDir(), answers: map[string][]answer{}}
	f.core.ServePreferences(dir, map[string]any{"global_theme": "system"})
	f.fake = previewtest.Serve(f.core, dir)
	f.fake.SetPackages(installed...)
	preview := "data:image/png;base64," + base64.StdEncoding.EncodeToString(previewtest.PNG(40, 20))
	f.on("candidate_skin_list", answer{value: map[string]any{"skins": []community.Skin{skinEntry("11111111-1111-4111-8111-111111111111", "warm", "暖阳", false),
		skinEntry("22222222-2222-4222-8222-222222222222", "mine", "我的皮肤", true)}, "has_more": false}})
	f.on("candidate_skin_preview", answer{value: map[string]string{"dataUrl": preview}})
	f.core.Handle(rust.Method{Name: "community", Shape: "buf", Args: []rust.Arg{{Name: "request", Enc: rust.EncJSON}}, Ret: "envelope", Job: rust.JobAllowed, Store: true},
		func(params json.RawMessage) (any, error) {
			var req map[string]any
			if err := json.Unmarshal(params, &req); err != nil {
				return nil, rusttest.Failf("community_invalid", nil)
			}
			action, _ := req["action"].(map[string]any)
			op, _ := action["operation"].(string)
			f.mu.Lock()
			defer f.mu.Unlock()
			f.requests = append(f.requests, recorded{Request: req, Action: action})
			queue := f.answers[op]
			if len(queue) == 0 {
				switch op {
				case "candidate_skin_detail":
					id, _ := action["id"].(string)
					s := skinEntry(id, "warm", "暖阳", id == "22222222-2222-4222-8222-222222222222")
					s.MyRating = 0
					return s, nil
				case "candidate_skin_install", "candidate_skin_add_preview", "candidate_skin_add_license":
					return candidatepreview.Catalog{Directory: f.fake.SkinsDir(), Packages: f.fake.Packages, Issues: []candidatepreview.Issue{}}, nil
				}
				return nil, nil
			}
			a := queue[0]
			if len(queue) > 1 {
				f.answers[op] = queue[1:]
			}
			if a.code != "" {
				return nil, rusttest.Failf(a.code, nil)
			}
			return a.value, nil
		})
	f.core.Handle(rust.Method{Name: "account", Shape: "buf", Args: []rust.Arg{{Name: "request", Enc: rust.EncJSON}}, Ret: "envelope", Job: rust.JobAllowed, Store: true},
		func(json.RawMessage) (any, error) { return map[string]any{"user": map[string]string{"id": "u"}}, nil })
	var store *prefs.Store
	host := map[string]json.RawMessage{"platform": json.RawMessage(`"macos"`)}
	f.app = nsgotest.Start(t, func(cx *core.Scope) core.Node {
		client, err := rust.NewClient(context.Background(), f.core, rust.Options{Graph: cx, PollWait: 200 * time.Millisecond})
		if err != nil {
			t.Fatalf("NewClient: %v", err)
		}
		cx.Cleanup(func() { _ = client.Close() })
		store = prefs.Open(cx, client, dir)
		shell.Provide(cx, shell.Deps{Env: hostenv.Env{Platform: hostenv.PlatformMacOS}, Paths: hostenv.Paths{PreferencesDirectory: dir, AccountDirectory: f.acct},
			Client: client, Prefs: store, Shell: noShell{}, Caps: caps.Caps{Platform: hostenv.PlatformMacOS, Host: host, Shell: noShell{}}})
		return core.View{Style: core.Style{Padding: core.All(16)}, Children: []core.Node{core.Dynamic(func(cx *core.Scope) core.Node {
			if store.State() != prefs.Ready {
				return core.View{}
			}
			return community.New(cx)
		})}}
	}, nsgotest.Environment(core.Environment{Locale: "zh-Hans", Idiom: core.IdiomDesktop}), nsgotest.Size(1000, 3000))
	f.app.WaitFor("candidate-gallery", 5*time.Second)
	return f
}

// openDetail opens the skin card selector names and waits until its full entry has been read: until then the actions are disabled, and the detail is built again with the full entry, which drops a press made in between.
func (f *fixture) openDetail(selector string) {
	f.app.Press(selector)
	f.app.WaitFor("candidate-detail", 5*time.Second)
	f.app.WaitForGone("text:正在读取皮肤详情…", 5*time.Second)
}

var uuid = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)

func TestTheGalleryListsReadsPreviewsAndRates(t *testing.T) {
	f := start(t)
	f.app.WaitFor("skin-11111111-1111-4111-8111-111111111111", 5*time.Second)
	f.app.Find("text:自然 · 作者")
	f.app.Find("text:自然 · 我的作品")
	f.app.WaitFor("preview-11111111-1111-4111-8111-111111111111", 5*time.Second)
	list := f.ops("candidate_skin_list")[0]
	if list.Request["directory"] != f.acct || list.Action["offset"] != 0.0 || list.Action["mine"] != false || list.Action["category"] != nil {
		t.Errorf("list %+v", list)
	}
	f.app.Press("category-cute")
	f.app.WaitUntil(5*time.Second, func() bool { return len(f.ops("candidate_skin_list")) == 2 })
	if got := f.ops("candidate_skin_list")[1].Action["category"]; got != "cute" {
		t.Errorf("the category filter sent %v", got)
	}
	f.openDetail("skin-11111111-1111-4111-8111-111111111111")
	f.app.Find("text:1,234 人下载 · 4.5 分 · 2 人评分")
	f.app.Press("rate-4")
	f.app.WaitFor("text:已评分：4 星。", 5*time.Second)
	rate := f.ops("candidate_skin_rate")
	if len(rate) != 1 || rate[0].Action["stars"] != 4.0 || rate[0].Action["id"] != "11111111-1111-4111-8111-111111111111" {
		t.Errorf("rate %+v", rate)
	}
	f.app.Press("detail-back")
	f.app.WaitFor("candidate-gallery", 5*time.Second)
}

func TestInstallingOverAnInstalledPackageAsksBeforeDownloading(t *testing.T) {
	f := start(t, previewtest.Package("warm", "暖阳", "system", []string{"vertical"}, []string{"light"}))
	f.app.WaitFor("skin-11111111-1111-4111-8111-111111111111", 5*time.Second)
	f.openDetail("skin-11111111-1111-4111-8111-111111111111")
	f.app.Press("install")
	f.app.WaitFor("replace-confirm", 5*time.Second)
	f.app.Find("text:已存在同名皮肤“warm”，安装会整体替换它。")
	if n := len(f.ops("candidate_skin_install")); n != 0 {
		t.Fatalf("%d installs before the answer", n)
	}
	f.app.Press("replace-ok")
	f.app.WaitFor("text:已安装到外部皮肤。", 5*time.Second)
	install := f.ops("candidate_skin_install")
	if len(install) != 1 || install[0].Action["replace"] != true || install[0].Request["skins_directory"] != f.fake.SkinsDir() {
		t.Errorf("install %+v", install)
	}
}

func TestSyncReportsWhatMovedOrAsksToSignIn(t *testing.T) {
	f := start(t)
	f.on("candidate_skin_sync", answer{code: "community_unauthorized"},
		answer{value: map[string]any{"uploaded": []string{"a"}, "downloaded": []string{"b", "c"}, "deleted_local": []string{}, "deleted_cloud": []string{},
			"skipped": []map[string]string{{"package_id": "d", "code": "candidate_skin_too_large"}}, "stopped": nil}})
	f.app.Press("sync")
	f.app.WaitFor("text:请先登录后执行此操作。", 5*time.Second)
	f.app.Find("sync-error-login")
	f.app.Press("sync")
	f.app.WaitFor("text:同步已完成：下载 2 款，上传 1 款，本机删除 0 款，云端删除 0 款，跳过 1 款。", 5*time.Second)
}

// The publish dialog's repairs follow the codes msime_client_community answers candidate_skin_pack_preview with: a missing asset licence offers the licences to write into skin.toml, a missing preview offers to draw one, and any other package code is only said.
func TestThePublishDialogFollowsTheHostsPackageCodes(t *testing.T) {
	f := start(t, previewtest.Package("nolic", "无授权", "system", []string{"horizontal"}, []string{"light"}))
	f.on("candidate_skin_pack_preview", answer{code: "candidate_skin_license_required"},
		answer{value: map[string]any{"suggestedName": "无授权皮肤名字超过三十二个字的话会被截断到三十二个字为止的这样一个名字", "license": map[string]any{"code": nil, "assets": "CC-BY-4.0", "source": nil},
			"fileCount": 3, "size": 524288}})
	f.app.Press("publish-open")
	f.app.WaitFor("license-repair", 5*time.Second)
	if f.app.Exists("publish-submit") {
		t.Error("a package the host refused can be published")
	}
	first := f.ops("candidate_skin_pack_preview")[0]
	if first.Action["skin_id"] != "nolic" || first.Action["visibility"] != "public" || first.Request["skins_directory"] != f.fake.SkinsDir() {
		t.Errorf("pack preview %+v", first)
	}
	f.app.Press("write-license")
	f.app.WaitFor("publish-name", 5*time.Second)
	add := f.ops("candidate_skin_add_license")
	if len(add) != 1 || add[0].Action["assets"] != "CC-BY-4.0" || add[0].Action["skin_id"] != "nolic" {
		t.Fatalf("add license %+v", add)
	}
	if got := f.app.Find("pack-size").Text; got != "3 个文件 · 0.5 MB / 2 MB" {
		t.Errorf("pack size %q", got)
	}
	if got := f.app.Find("pack-license").Text; got != "素材授权 CC-BY-4.0" {
		t.Errorf("pack licence %q", got)
	}
	if got := []rune(f.app.Find("publish-name").Text); len(got) != 32 {
		t.Errorf("the suggested name keeps %d characters, want 32", len(got))
	}
	if f.app.Enabled("publish-submit") {
		t.Error("publishing is possible before agreeing")
	}
	f.app.Press("publish-agree")
	f.on("candidate_skin_publish", answer{code: "community_invalid"}, answer{value: skinEntry("33333333-3333-4333-8333-333333333333", "nolic", "无授权", true)})
	f.app.Press("publish-submit")
	f.app.WaitFor("text:服务器未接受这款皮肤：请确认图片每边不超过 2048 像素、能被正常解码，且皮肤 ID 不与内置主题重名。", 5*time.Second)
	f.app.Press("publish-submit")
	f.app.WaitFor("text:已发布到社区。", 5*time.Second)
	publishes := f.ops("candidate_skin_publish")
	if len(publishes) != 2 {
		t.Fatalf("%d publishes", len(publishes))
	}
	a := publishes[1].Action
	if a["skin_id"] != "nolic" || a["visibility"] != "public" || a["category"] != "other" || !uuid.MatchString(a["id"].(string)) {
		t.Errorf("publish %v", a)
	}
	if publishes[0].Action["id"] != a["id"] {
		t.Error("a retry of the same publication changed its id")
	}
}

func TestAPackageWithoutPreviewGetsOneDrawnBeforePublishing(t *testing.T) {
	f := start(t, previewtest.Package("noprev", "无预览", "system", []string{"horizontal"}, []string{"light", "dark"}))
	f.on("candidate_skin_pack_preview", answer{code: "candidate_skin_preview_required"},
		answer{value: map[string]any{"suggestedName": "无预览", "license": map[string]any{}, "fileCount": 2, "size": 2048}})
	f.app.Press("publish-open")
	f.app.WaitFor("preview-repair", 5*time.Second)
	f.app.Press("draw-preview")
	f.app.WaitFor("publish-name", 5*time.Second)
	add := f.ops("candidate_skin_add_preview")
	if len(add) != 1 || add[0].Action["skin_id"] != "noprev" {
		t.Fatalf("add preview %+v", add)
	}
	png, err := base64.StdEncoding.DecodeString(add[0].Action["image"].(string))
	if err != nil || len(png) < 8 || string(png[1:4]) != "PNG" || len(png) > 256*1024 {
		t.Errorf("the drawn preview is %d bytes (%v)", len(png), err)
	}
	if n := len(f.ops("candidate_skin_pack_preview")); n != 2 {
		t.Errorf("%d package checks, want one again after the preview", n)
	}
}

func TestAnotherPackageCodeIsOnlySaid(t *testing.T) {
	f := start(t, previewtest.Package("big", "太大", "system", []string{"horizontal"}, []string{"light"}))
	f.on("candidate_skin_pack_preview", answer{code: "candidate_skin_too_large"})
	f.app.Press("publish-open")
	f.app.WaitFor("pack-error", 5*time.Second)
	if got := f.app.Find("pack-error").Text; got != "单个图片不超过 1 MB、合计不超过 2 MB，预览图不超过 256 KB。" {
		t.Errorf("pack error %q", got)
	}
	if f.app.Exists("publish-submit") || f.app.Exists("write-license") || f.app.Exists("draw-preview") {
		t.Error("a package the host refused offers a way on")
	}
	f.app.Press("visibility-private")
	f.app.WaitUntil(5*time.Second, func() bool { return len(f.ops("candidate_skin_pack_preview")) == 2 })
	if got := f.ops("candidate_skin_pack_preview")[1].Action["visibility"]; got != "private" {
		t.Errorf("the private check sent %v", got)
	}
}

func TestBlockingAnAuthorConfirmsAndReloads(t *testing.T) {
	f := start(t)
	f.on("block", answer{value: map[string]string{"id": "b", "name": "作者", "created_at": "2026-11-01T00:00:00Z"}})
	f.app.WaitFor("skin-11111111-1111-4111-8111-111111111111", 5*time.Second)
	f.openDetail("skin-11111111-1111-4111-8111-111111111111")
	f.app.Press("block")
	f.app.WaitFor("block-confirm", 5*time.Second)
	f.app.Find("text:屏蔽后，社区里不再显示这位作者发布的皮肤、插件、词库和模板。可以在「关于 › 许可与隐私 › 已屏蔽的作者」里取消屏蔽。")
	f.app.Press("block-ok")
	f.app.WaitFor("text:已屏蔽「作者」", 5*time.Second)
	f.app.WaitFor("candidate-gallery", 5*time.Second)
	block := f.ops("block")
	if len(block) != 1 || block[0].Action["kind"] != "candidate-skins" || block[0].Action["id"] != "11111111-1111-4111-8111-111111111111" {
		t.Errorf("block %+v", block)
	}
}
