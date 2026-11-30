//go:build bridge

package plugins_test

// The 插件 page against the real Rust core through crates/host-bridge (see internal/rust/bridge_test.go for how to build it): the methods and parameters the page sends must be the ones dispatch.describe lists, a pack the editor builds by bulk add must pass client-services' manifest checks and be listed, its table enabled and the list's order must pass client-core's preference validation, and the @ list and script grants must round-trip.

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"msime/settings-nsgo/internal/caps"
	"msime/settings-nsgo/internal/hostenv"
	"msime/settings-nsgo/internal/pages/plugins"
	"msime/settings-nsgo/internal/pages/plugins/pluginkit"
	"msime/settings-nsgo/internal/prefs"
	"msime/settings-nsgo/internal/rust"
	"msime/settings-nsgo/internal/shell"
)

type bridged struct {
	t      *testing.T
	app    *nsgotest.App
	tr     rust.Transport
	dir    string
	client *rust.Client
}

func startBridge(t *testing.T) *bridged {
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
	b := &bridged{t: t, tr: tr, dir: t.TempDir()}
	platformName := runtime.GOOS
	if platformName == "darwin" {
		platformName = hostenv.PlatformMacOS
	}
	raw := map[string]json.RawMessage{}
	for k, v := range desktopHost() {
		j, _ := json.Marshal(v)
		raw[k] = j
	}
	var store *prefs.Store
	b.app = nsgotest.Start(t, func(cx *core.Scope) core.Node {
		client, err := rust.NewClient(context.Background(), tr, rust.Options{Graph: cx, PollWait: 200 * time.Millisecond})
		if err != nil {
			t.Fatal(err)
		}
		cx.Cleanup(func() { _ = client.Close() })
		b.client = client
		store = prefs.Open(cx, client, b.dir)
		shell.Provide(cx, shell.Deps{Env: hostenv.Env{Platform: platformName}, Paths: hostenv.Paths{PreferencesDirectory: b.dir},
			Client: client, Prefs: store, Shell: noShell{}, Caps: caps.Caps{Platform: platformName, Host: raw, Shell: noShell{}}})
		return core.View{Style: core.Style{Padding: core.All(16)}, Children: []core.Node{prefs.StatusBanner(cx, store), core.Dynamic(func(cx *core.Scope) core.Node {
			if store.State() != prefs.Ready {
				return core.View{}
			}
			return plugins.New(cx)
		})}}
	}, nsgotest.Environment(core.Environment{Locale: "zh-Hans", Idiom: core.IdiomDesktop}), nsgotest.Size(900, 4000))
	b.app.WaitFor("plugin-list", 10*time.Second)
	return b
}

// off runs fn off the graph goroutine, which nsgotest's test goroutine is.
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

func (b *bridged) plugins(action map[string]any, out any) error {
	_, err := off(func() (struct{}, error) {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		return struct{}{}, b.client.Call(ctx, pluginkit.Method, pluginkit.Roots{StateRoot: b.dir, ScriptPage: true}.Request(action), out)
	})
	return err
}

func (b *bridged) file(path string) string {
	b.t.Helper()
	params, _ := json.Marshal(b.dir)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	reply, err := b.tr.Call(ctx, "load_preferences", params)
	if err != nil {
		b.t.Fatal(err)
	}
	var env struct {
		Value struct {
			Preferences map[string]json.RawMessage `json:"preferences"`
		} `json:"value"`
	}
	if err := json.Unmarshal(reply, &env); err != nil {
		b.t.Fatal(err)
	}
	var plugins map[string]json.RawMessage
	_ = json.Unmarshal(env.Value.Preferences["plugins"], &plugins)
	return string(plugins[path])
}

func TestBridgeDescribesThePluginMethods(t *testing.T) {
	b := startBridge(t)
	if err := rust.CheckMethods(b.client.Describe(), plugins.MethodSpecs()...); err != nil {
		t.Fatal(err)
	}
}

func TestBridgeBulkAddedTablesInstallEnableAndReorder(t *testing.T) {
	b := startBridge(t)
	for _, name := range []string{"常用地址", "邮箱"} {
		b.app.Press("create-button")
		b.app.WaitFor("create-phrase_table-button", 5*time.Second)
		b.app.Press("create-phrase_table-button")
		b.app.WaitFor("field-name", 5*time.Second)
		b.app.Type("field-name", name)
		b.app.Type("bulk-text", "dz 北京市海淀区\nyx me@example.com")
		b.app.Press("bulk-add")
		b.app.WaitFor("phrase-row-2", 5*time.Second)
		b.app.Press("save-button")
		b.app.WaitFor("pack-detail", 10*time.Second)
		b.app.Press("enable-switch")
		b.app.Press("plugin-back")
		b.app.WaitFor("plugin-list", 5*time.Second)
	}
	var catalog pluginkit.Catalog
	if err := b.plugins(map[string]any{"operation": "catalog"}, &catalog); err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, p := range catalog.Packages {
		if p.Kind == pluginkit.KindPhraseTable {
			ids = append(ids, p.ID)
			if len(p.Phrases) != 2 {
				t.Errorf("%s has %d phrases", p.ID, len(p.Phrases))
			}
		}
	}
	if len(ids) != 2 {
		t.Fatalf("installed phrase tables %v", ids)
	}
	b.app.WaitUntil(10*time.Second, func() bool {
		var tables []string
		return json.Unmarshal([]byte(b.file("phrase_tables")), &tables) == nil && len(tables) == 2
	})
	b.app.WaitFor("order-phrase_table-down-phrase_table/"+ids[0], 5*time.Second)
	b.app.Press("order-phrase_table-down-phrase_table/" + ids[0])
	b.app.WaitUntil(10*time.Second, func() bool {
		var order []string
		return json.Unmarshal([]byte(b.file("plugin_order")), &order) == nil && len(order) == 2 && order[1] == pluginkit.Key(pluginkit.KindPhraseTable, ids[0])
	})
}

func TestBridgeMentionsAndGrantsRoundTrip(t *testing.T) {
	b := startBridge(t)
	entries := []plugins.Mention{{Text: "张三", Key: "zhang'san", Phone: "13800000000"}}
	if err := b.plugins(map[string]any{"operation": "save_mentions", "entries": entries}, nil); err != nil {
		t.Fatal(err)
	}
	var back []plugins.Mention
	if err := b.plugins(map[string]any{"operation": "load_mentions"}, &back); err != nil || len(back) != 1 || back[0] != entries[0] {
		t.Fatalf("mentions %v %v", back, err)
	}
	if runtime.GOOS == "darwin" || runtime.GOOS == "windows" || runtime.GOOS == "linux" {
		var g pluginkit.Grants
		if err := b.plugins(map[string]any{"operation": "script_grants"}, &g); err != nil {
			t.Fatalf("grants: %v", err)
		}
		err := b.plugins(map[string]any{"operation": "set_script_grant", "id": "nothing", "hash": "0", "enabled": true, "granted": []string{}}, nil)
		if pluginkit.Code(err) != "plugin_script_missing" {
			t.Errorf("granting a missing plugin: %v", err)
		}
	}
}
