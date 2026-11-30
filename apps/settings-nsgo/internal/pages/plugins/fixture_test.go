package plugins_test

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"msime/settings-nsgo/internal/caps"
	"msime/settings-nsgo/internal/hostenv"
	"msime/settings-nsgo/internal/pages/plugins"
	"msime/settings-nsgo/internal/pages/plugins/pluginkit"
	"msime/settings-nsgo/internal/platform"
	"msime/settings-nsgo/internal/prefs"
	"msime/settings-nsgo/internal/rust"
	"msime/settings-nsgo/internal/rust/rusttest"
	"msime/settings-nsgo/internal/shell"
)

func TestMain(m *testing.M) { nsgotest.Main(m) }

const wait = 5 * time.Second

type noShell struct{}

func (noShell) Can(platform.Capability) bool                { return false }
func (noShell) OpenPanel(context.Context, string) error     { return platform.ErrUnavailable }
func (noShell) OpenLegacy(context.Context, string) error    { return platform.ErrUnavailable }
func (noShell) OpenURL(context.Context, string) error       { return platform.ErrUnavailable }
func (noShell) OpenDirectory(context.Context, string) error { return platform.ErrUnavailable }
func (noShell) CallNative(context.Context, string, any) (any, error) {
	return nil, platform.ErrUnavailable
}

func str(s string) *string { return &s }

// store is msime_client_plugins over packs in memory: the catalog, imports, removals, the @ list, the editor's packs and the script grants, as client-services keeps them.
type store struct {
	mu       sync.Mutex
	packs    []pluginkit.Package
	issues   []pluginkit.Issue
	mentions []plugins.Mention
	authored map[string]plugins.AuthoredPack
	grants   pluginkit.Grants
	state    map[string]*pluginkit.ScriptState
	imports  map[string]pluginkit.Package
	refuse   map[string]error
	requests []map[string]any
}

func newStore() *store {
	return &store{authored: map[string]plugins.AuthoredPack{}, state: map[string]*pluginkit.ScriptState{}, imports: map[string]pluginkit.Package{},
		refuse: map[string]error{}, mentions: []plugins.Mention{}}
}

// ops are the requests of operation so far.
func (s *store) ops(op string) []map[string]any {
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

func (s *store) last(t *testing.T, op string) map[string]any {
	t.Helper()
	all := s.ops(op)
	if len(all) == 0 {
		t.Fatalf("no %s request", op)
	}
	a, _ := all[len(all)-1]["action"].(map[string]any)
	return a
}

func (s *store) find(kind, id string) int {
	for i, p := range s.packs {
		if p.Kind == kind && p.ID == id {
			return i
		}
	}
	return -1
}

func (s *store) handle(params json.RawMessage) (any, error) {
	var req map[string]any
	if err := json.Unmarshal(params, &req); err != nil {
		return nil, rusttest.Failf("invalid", nil)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.requests = append(s.requests, req)
	a, _ := req["action"].(map[string]any)
	op, _ := a["operation"].(string)
	if err := s.refuse[op]; err != nil {
		delete(s.refuse, op)
		return nil, err
	}
	switch op {
	case "catalog":
		return pluginkit.Catalog{Packages: slices.Clone(s.packs), Issues: slices.Clone(s.issues)}, nil
	case "import":
		src, _ := a["source"].(string)
		p, ok := s.imports[src]
		if !ok {
			return nil, rusttest.Failf("plugin_invalid", map[string]any{"detail": "缺少 plugin.toml"})
		}
		if i := s.find(p.Kind, p.ID); i >= 0 {
			s.packs[i] = p
		} else {
			s.packs = append(s.packs, p)
		}
		return p, nil
	case "remove":
		kind, _ := a["kind"].(string)
		id, _ := a["id"].(string)
		if i := s.find(kind, id); i >= 0 {
			s.packs = slices.Delete(s.packs, i, i+1)
		}
		return nil, nil
	case "load_mentions":
		return slices.Clone(s.mentions), nil
	case "save_mentions":
		raw, _ := json.Marshal(a["entries"])
		var list []plugins.Mention
		_ = json.Unmarshal(raw, &list)
		s.mentions = list
		return nil, nil
	case "authoring_load":
		kind, _ := a["kind"].(string)
		id, _ := a["id"].(string)
		p, ok := s.authored[kind+"/"+id]
		if !ok {
			return nil, rusttest.Failf("plugin_not_editable", map[string]any{"detail": "没有装在插件目录里"})
		}
		return p, nil
	case "authoring_save":
		raw, _ := json.Marshal(a["pack"])
		var p plugins.AuthoredPack
		_ = json.Unmarshal(raw, &p)
		id := "my-1a2b3c4d"
		if p.ID != nil {
			id = *p.ID
		} else if s.find(p.Kind, id) >= 0 {
			return nil, rusttest.Failf("plugin_exists", nil)
		}
		p.ID = &id
		s.authored[p.Kind+"/"+id] = p
		summary := pluginkit.Package{ID: id, Name: p.Name, Version: p.Version, License: p.License, Author: p.Author, Description: p.Description, Kind: p.Kind,
			Phrases: p.Phrases, Commands: p.Commands}
		if i := s.find(p.Kind, id); i >= 0 {
			s.packs[i] = summary
		} else {
			s.packs = append(s.packs, summary)
		}
		return summary, nil
	case "script_grants":
		return s.grants, nil
	case "set_script_grant":
		id, _ := a["id"].(string)
		hash, _ := a["hash"].(string)
		enabled, _ := a["enabled"].(bool)
		var granted []string
		for _, g := range a["granted"].([]any) {
			granted = append(granted, g.(string))
		}
		i := s.find(pluginkit.KindScript, id)
		if i < 0 {
			return nil, rusttest.Failf("plugin_script_missing", nil)
		}
		if s.packs[i].ContentHash != hash {
			return nil, rusttest.Failf("plugin_script_changed", nil)
		}
		s.grants.Revision++
		entry := pluginkit.Grant{ID: id, Hash: hash, Enabled: enabled, Granted: granted}
		if granted == nil {
			entry.Granted = []string{}
		}
		if !slices.Contains(entry.Granted, pluginkit.CapPersistData) {
			if st := s.state[id]; st != nil {
				st.StorageBytes = 0
			}
		}
		if g := s.grants.Grant(id); g != nil {
			*g = entry
		} else {
			s.grants.Plugins = append(s.grants.Plugins, entry)
		}
		return s.grants, nil
	case "reorder_scripts":
		var ids []string
		for _, x := range a["ids"].([]any) {
			ids = append(ids, x.(string))
		}
		var front, rest []pluginkit.Grant
		for _, id := range ids {
			if g := s.grants.Grant(id); g != nil {
				front = append(front, *g)
			}
		}
		for _, g := range s.grants.Plugins {
			if !slices.Contains(ids, g.ID) {
				rest = append(rest, g)
			}
		}
		s.grants.Plugins = append(front, rest...)
		s.grants.Revision++
		return s.grants, nil
	case "script_plugin_state":
		id, _ := a["id"].(string)
		if st := s.state[id]; st != nil {
			return st, nil
		}
		return pluginkit.ScriptState{ID: id, Values: map[string]any{}}, nil
	case "set_script_settings":
		id, _ := a["id"].(string)
		values, _ := a["values"].(map[string]any)
		if v, ok := values["level"].(float64); ok && v > 5 {
			return nil, rusttest.Failf("plugin_script_setting_invalid", map[string]any{"detail": "设置项 level 的值不合规"})
		}
		st := s.state[id]
		if st == nil {
			st = &pluginkit.ScriptState{ID: id}
			s.state[id] = st
		}
		st.Values = values
		return st, nil
	case "clear_script_data":
		id, _ := a["id"].(string)
		if st := s.state[id]; st != nil {
			st.StorageBytes = 0
			return st, nil
		}
		return pluginkit.ScriptState{ID: id, Values: map[string]any{}}, nil
	}
	return nil, rusttest.Failf("invalid", nil)
}

// fixture is the 插件 page over the in-memory core.
type fixture struct {
	app   *nsgotest.App
	core  *rusttest.Core
	prefs *rusttest.Preferences
	store *store
	dir   string
}

type options struct {
	platform string
	host     map[string]any
	doc      map[string]any
	setup    func(*store)
	// handle adds methods before the client is made.
	handle func(*rusttest.Core)
	// hostOptions is the launcher's HostOptions document path.
	hostOptions string
}

func (o options) wantsGrants() bool {
	on, _ := o.host["script_plugins"].(bool)
	return on && !hostenv.IsMobile(o.platform)
}

func (o options) wantsMentions() bool {
	on, _ := o.host["plugin_triggers"].(bool)
	return on
}

func desktopHost() map[string]any {
	return map[string]any{"key_sound": true, "music": true, "plugin_triggers": true, "typing_effects": true, "wordbook_packs": true,
		"symbol_set_packs": true, "script_plugins": true, "fixed_effect_intensity": 50}
}

func start(t *testing.T, o options) *fixture {
	t.Helper()
	if o.platform == "" {
		o.platform = hostenv.PlatformMacOS
	}
	if o.host == nil {
		o.host = desktopHost()
	}
	if o.doc == nil {
		o.doc = map[string]any{"scheme": "quanpin"}
	}
	dir := t.TempDir()
	f := &fixture{core: rusttest.New(rusttest.Options{Platform: o.platform}), store: newStore(), dir: dir}
	if o.setup != nil {
		o.setup(f.store)
	}
	mobile := hostenv.IsMobile(o.platform)
	if mobile {
		f.prefs = f.core.ServePhonePreferences(dir, o.doc)
	} else {
		f.prefs = f.core.ServePreferences(dir, o.doc)
	}
	f.core.Handle(rust.Method{Name: pluginkit.Method, Shape: "buf", Args: []rust.Arg{{Name: "request", Enc: rust.EncJSON}}, Ret: "envelope"}, f.store.handle)
	if o.handle != nil {
		o.handle(f.core)
	}
	raw := map[string]json.RawMessage{}
	for k, v := range o.host {
		b, _ := json.Marshal(v)
		raw[k] = b
	}
	env := hostenv.Env{Platform: o.platform, Mobile: mobile, HostOptions: o.hostOptions}
	f.app = nsgotest.Start(t, func(cx *core.Scope) core.Node {
		client, err := rust.NewClient(context.Background(), f.core, rust.Options{Graph: cx, PollWait: 200 * time.Millisecond})
		if err != nil {
			t.Fatalf("NewClient: %v", err)
		}
		cx.Cleanup(func() { _ = client.Close() })
		st := prefs.Open(cx, client, dir)
		shell.Provide(cx, shell.Deps{Env: env, Paths: hostenv.Paths{PreferencesDirectory: dir, AccountDirectory: dir + "/account"},
			Client: client, Prefs: st, Shell: noShell{}, Caps: caps.Caps{Platform: o.platform, Mobile: mobile, Host: raw, Shell: noShell{}}})
		return core.View{Style: core.Style{Padding: core.All(16)}, Children: []core.Node{core.Dynamic(func(cx *core.Scope) core.Node {
			if st.State() != prefs.Ready {
				return core.View{}
			}
			return plugins.New(cx)
		})}}
	}, nsgotest.Environment(core.Environment{Locale: "zh-Hans", Idiom: core.IdiomDesktop}), nsgotest.Size(900, 4000))
	f.app.WaitFor("plugin-list", wait)
	// The catalog, the grants and the @ list arrive on their own; a test acts once they did.
	f.app.WaitForGone("catalog-loading", wait)
	f.app.WaitUntil(wait, func() bool {
		f.store.mu.Lock()
		defer f.store.mu.Unlock()
		done := map[string]bool{}
		for _, r := range f.store.requests {
			a, _ := r["action"].(map[string]any)
			op, _ := a["operation"].(string)
			done[op] = true
		}
		return done["catalog"] && (!o.wantsGrants() || done["script_grants"]) && (!o.wantsMentions() || done["load_mentions"])
	})
	f.app.Settle()
	return f
}

// waitPref waits until the saved document has what want accepts at path.
func (f *fixture) waitPref(t *testing.T, path string, want func(any) bool) {
	t.Helper()
	f.app.WaitUntil(wait, func() bool { return want(f.prefs.Get(path)) })
	if !want(f.prefs.Get(path)) {
		t.Fatalf("%s is %v", path, f.prefs.Get(path))
	}
}

func strs(v any) []string {
	l, _ := v.([]any)
	out := []string{}
	for _, x := range l {
		s, _ := x.(string)
		out = append(out, s)
	}
	return out
}

func equals(want ...string) func(any) bool {
	return func(v any) bool { return slices.Equal(strs(v), want) }
}

func is(want any) func(any) bool { return func(v any) bool { return v == want } }

func joined(v any) string { return strings.Join(strs(v), ",") }
