//go:build bridge

package editor_test

// The skin pages against the real Rust core through crates/host-bridge (see internal/rust/bridge_test.go for how to build it): the methods and parameters the pages send must be the ones dispatch.describe lists, a package the editor builds must install and be listed by skin.catalog, and the publish dialog's repairs must meet the codes candidate_skin_pack_preview really answers.

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"msime/settings-nsgo/internal/hostenv"
	"msime/settings-nsgo/internal/pages/community/skins/kit"
	"msime/settings-nsgo/internal/pages/skin/editor"
	"msime/settings-nsgo/internal/pages/skin/editor/keyboard"
	"msime/settings-nsgo/internal/rust"
	"msime/settings-nsgo/internal/widgets/candidatepreview"
)

func bridgeClient(t *testing.T) *rust.Client {
	t.Helper()
	p := os.Getenv(hostenv.EnvBridge)
	if p == "" || !filepath.IsAbs(p) {
		t.Fatalf("%s must be the absolute path of msime-host-bridge", hostenv.EnvBridge)
	}
	// The first TempDir of a test registers the removal of all of them. Made before the bridge, that removal runs after the bridge is closed, which keeps writing into them until it exits.
	t.TempDir()
	tr, err := rust.OpenBridge(p)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = tr.Close() })
	var client *rust.Client
	nsgotest.Start(t, func(cx *core.Scope) core.Node {
		c, err := rust.NewClient(context.Background(), tr, rust.Options{Graph: cx, PollWait: 200 * time.Millisecond})
		if err != nil {
			t.Fatal(err)
		}
		cx.Cleanup(func() { _ = c.Close() })
		client = c
		return core.View{}
	})
	return client
}

// off runs fn off the graph goroutine, which nsgotest's test goroutine is, and waits for it: the client refuses to block the graph.
func off[T any](fn func() (T, error)) (T, error) {
	type result struct {
		v   T
		err error
	}
	ch := make(chan result, 1)
	go func() { v, err := fn(); ch <- result{v, err} }()
	r := <-ch
	return r.v, r.err
}

func offCall(c *rust.Client, cx context.Context, method string, params, out any) error {
	return offErr(func() error { return c.Call(cx, method, params, out) })
}

func offKit(c *rust.Client, cx context.Context, w kit.Where, action map[string]any, out any) error {
	return offErr(func() error { return kit.Call(cx, c, w, action, out) })
}

func offErr(fn func() error) error {
	_, err := off(func() (struct{}, error) { return struct{}{}, fn() })
	return err
}

func ctx(t *testing.T) context.Context {
	c, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	t.Cleanup(cancel)
	return c
}

func TestTheSkinPagesSpeakTheDescribedMethods(t *testing.T) {
	c := bridgeClient(t)
	req := []rust.Arg{{Name: "request", Enc: rust.EncJSON}}
	if err := rust.CheckMethods(c.Describe(),
		rust.Spec{Name: "candidate_skin_editor", Args: req, Job: rust.JobNever},
		rust.Spec{Name: "skin_package", Args: req, Job: rust.JobNever},
		rust.Spec{Name: "skin_resource", Args: req, Job: rust.JobNever},
		rust.Spec{Name: "custom_skin_library", Args: req, Job: rust.JobNever},
		rust.Spec{Name: "keyboard_skin_design", Args: req, Job: rust.JobNever},
		rust.Spec{Name: "keyboard_skin_trial", Args: req, Job: rust.JobNever},
		rust.Spec{Name: "community", Args: req, Job: rust.JobAllowed},
		rust.Spec{Name: "community_skin_install", Args: req, Job: rust.JobAllowed},
		rust.Spec{Name: "ai_skin_generate", Args: req, Job: rust.JobRequired},
		rust.Spec{Name: "ai_skin_cancel", Args: req, Job: rust.JobNever},
		rust.Spec{Name: "ai_skin_job", Args: req, Job: rust.JobNever},
		rust.Spec{Name: "ai_skin_plan", Args: req, Job: rust.JobNever},
		rust.Spec{Name: "typing_statistics", Args: req, Job: rust.JobNever},
		rust.Spec{Name: "account", Args: req},
		rust.Spec{Name: "skin.catalog"},
	); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"ai_skin_generate", "community", "account"} {
		if m, _ := c.Describe().Lookup(name); !m.Store {
			t.Errorf("%s is not described store:true, so a phone's session store would not be injected", name)
		}
	}
}

func TestTheKeyboardCatalogDecodes(t *testing.T) {
	c := bridgeClient(t)
	cat, err := off(func() (keyboard.Catalog, error) { return keyboard.LoadCatalog(ctx(t), c) })
	if err != nil {
		t.Fatal(err)
	}
	if !keyboard.Equal(cat.Default, keyboard.Default()) || len(cat.Templates) == 0 || len(cat.Backgrounds) == 0 {
		t.Errorf("catalog %d templates, %d backgrounds, default %+v", len(cat.Templates), len(cat.Backgrounds), cat.Default)
	}
	root := t.TempDir()
	d := cat.Templates[0].Design
	items, err := off(func() ([]keyboard.Saved, error) {
		return keyboard.Mutate(ctx(t), c, root, keyboard.Action{Operation: keyboard.OpCreate, Name: "我的设计 1", Design: &d})
	})
	if err != nil || len(items) != 1 || !keyboard.Equal(items[0].Design, d) {
		t.Fatalf("library create %v %v", items, err)
	}
	if _, err := off(func() ([]keyboard.Saved, error) {
		return keyboard.Mutate(ctx(t), c, root, keyboard.Action{Operation: keyboard.OpCreate, Name: "我的设计 1", Design: &d})
	}); kit.Code(err) != "community_skin_duplicate_name" {
		t.Errorf("a duplicate name fails with %v", err)
	}
}

// installEditorSkin builds and installs an editor draft the way the 制作皮肤 tab does.
func installEditorSkin(t *testing.T, c *rust.Client, prefsDir, id string) candidatepreview.Catalog {
	t.Helper()
	cat, err := off(func() (candidatepreview.Catalog, error) { return candidatepreview.LoadCatalog(ctx(t), c, prefsDir) })
	if err != nil {
		t.Fatal(err)
	}
	d := editor.Blank()
	d.ID, d.Name = id, "桥接测试"
	pkg, err := editor.BuildPackage(d)
	if err != nil {
		t.Fatal(err)
	}
	var created struct {
		ID       string `json:"id"`
		Replaced bool   `json:"replaced"`
	}
	if err := offCall(c, ctx(t), "candidate_skin_editor", map[string]any{"operation": "create", "directory": cat.Directory, "package_id": pkg.PackageID,
		"manifest": pkg.Manifest, "files": pkg.Files, "replace": false}, &created); err != nil {
		t.Fatalf("create: %v", err)
	}
	if created.ID != id || created.Replaced {
		t.Fatalf("created %+v", created)
	}
	after, err := off(func() (candidatepreview.Catalog, error) { return candidatepreview.LoadCatalog(ctx(t), c, prefsDir) })
	if err != nil {
		t.Fatal(err)
	}
	return after
}

func TestAnEditorSkinInstallsAndIsListed(t *testing.T) {
	c := bridgeClient(t)
	prefsDir := t.TempDir()
	cat := installEditorSkin(t, c, prefsDir, "bridge-skin")
	p, ok := cat.Find("bridge-skin")
	if !ok || p.Name != "桥接测试" || p.Preview == nil {
		t.Fatalf("the catalog lists %+v", cat.Packages)
	}
	var scanned editor.Scanned
	if err := offCall(c, ctx(t), "skin_package", map[string]string{"directory": cat.Directory, "id": "bridge-skin"}, &scanned); err != nil {
		t.Fatal(err)
	}
	if scanned.Name != "桥接测试" || len(scanned.Themes) != 2 {
		t.Errorf("skin_package %+v", scanned)
	}
	again := editor.Blank()
	again.ID, again.Name = "bridge-skin", "再来一次"
	pkg, err := editor.BuildPackage(again)
	if err != nil {
		t.Fatal(err)
	}
	err = offCall(c, ctx(t), "candidate_skin_editor", map[string]any{"operation": "create", "directory": cat.Directory, "package_id": pkg.PackageID,
		"manifest": pkg.Manifest, "files": pkg.Files, "replace": false}, nil)
	if kit.Code(err) != "candidate_skin_exists" {
		t.Errorf("creating over an installed id fails with %v, want candidate_skin_exists", err)
	}
	var replaced struct {
		Replaced bool `json:"replaced"`
	}
	if err := offCall(c, ctx(t), "candidate_skin_editor", map[string]any{"operation": "create", "directory": cat.Directory, "package_id": pkg.PackageID,
		"manifest": pkg.Manifest, "files": pkg.Files, "replace": true}, &replaced); err != nil || !replaced.Replaced {
		t.Errorf("replacing answers %+v %v", replaced, err)
	}
}

func TestThePackageCodesThePublishDialogRepairs(t *testing.T) {
	c := bridgeClient(t)
	prefsDir := t.TempDir()
	cat := installEditorSkin(t, c, prefsDir, "unlicensed")
	w := kit.Where{Account: t.TempDir(), Skins: cat.Directory}
	check := func(id, visibility string) error {
		return offKit(c, ctx(t), w, map[string]any{"operation": "candidate_skin_pack_preview", "skin_id": id, "visibility": visibility}, nil)
	}
	if err := check("unlicensed", "public"); kit.Code(err) != "candidate_skin_license_required" {
		t.Errorf("a public package without an asset licence answers %v", err)
	}
	if err := check("unlicensed", "private"); err != nil {
		t.Errorf("a private package without an asset licence answers %v", err)
	}
	if err := offKit(c, ctx(t), w, map[string]any{"operation": "candidate_skin_add_license", "skin_id": "unlicensed", "assets": "CC-BY-4.0"}, nil); err != nil {
		t.Fatalf("add_license: %v", err)
	}
	if err := check("unlicensed", "public"); err != nil {
		t.Errorf("after the licence the package answers %v", err)
	}

	// A hand-made package without a preview.
	dir := filepath.Join(cat.Directory, "bare")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	manifest := "schema_version = 1\nid = \"bare\"\nname = \"Bare\"\nversion = \"1.0\"\nbase = \"system\"\n\n[supports]\nlayouts = [\"horizontal\"]\nthemes = [\"light\"]\n\n[candidate_window]\nmin_width_dip = 0\n"
	if err := os.WriteFile(filepath.Join(dir, "skin.toml"), []byte(manifest), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := check("bare", "public"); kit.Code(err) != "candidate_skin_preview_required" {
		t.Fatalf("a package without a preview answers %v", err)
	}
	bare, err := off(func() (candidatepreview.Catalog, error) { return candidatepreview.LoadCatalog(ctx(t), c, prefsDir) })
	if err != nil {
		t.Fatal(err)
	}
	p, _ := bare.Find("bare")
	png, err := editor.RenderPreview(editor.PackagePreview(p, candidatepreview.Fill(nil, false), false, func(string) []byte { return nil }))
	if err != nil {
		t.Fatal(err)
	}
	var repaired candidatepreview.Catalog
	if err := offKit(c, ctx(t), w, map[string]any{"operation": "candidate_skin_add_preview", "skin_id": "bare", "image": encode(png)}, &repaired); err != nil {
		t.Fatalf("add_preview: %v", err)
	}
	if err := check("bare", "private"); err != nil {
		t.Errorf("after the drawn preview the package answers %v", err)
	}
	raw, _ := json.Marshal(repaired.Packages)
	if len(repaired.Packages) == 0 {
		t.Errorf("add_preview answered no catalog: %s", raw)
	}
}

func encode(b []byte) string { return base64.StdEncoding.EncodeToString(b) }

func TestAWindowsLookCompletesItsColoursThroughCheck(t *testing.T) {
	c := bridgeClient(t)
	for _, look := range []string{"wechat", "graphite"} {
		var scanned editor.Scanned
		manifest := "schema_version = 1\nid = \"template\"\nname = \"template\"\nversion = \"1\"\nbase = \"" + look + "\"\n\n[supports]\nlayouts = [\"horizontal\", \"vertical\"]\nthemes = [\"light\", \"dark\"]\n\n[candidate_window]\nmin_width_dip = 0\n"
		if err := offCall(c, ctx(t), "candidate_skin_editor", map[string]any{"operation": "check", "package_id": "template", "manifest": manifest, "files": map[string]string{}}, &scanned); err != nil {
			t.Fatalf("check %s: %v", look, err)
		}
		if len(scanned.Candidate["light"]) == 0 {
			t.Errorf("%s's template has no light colours: %+v", look, scanned.Candidate)
		}
	}
}
