package pluginkit_test

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"msime/settings-nsgo/internal/hostenv"
	"msime/settings-nsgo/internal/pages/plugins/pluginkit"
)

func TestToggleCapabilityKeepsDependenciesAndExclusions(t *testing.T) {
	all := pluginkit.Capabilities
	for _, tc := range []struct {
		name      string
		current   []string
		cap       string
		checked   bool
		requested []string
		want      []string
	}{
		{"checking brings what it needs", nil, pluginkit.CapRewriteCommit, true, all, []string{pluginkit.CapReadCommit, pluginkit.CapRewriteCommit}},
		{"checking drops the excluded and what depends on it", []string{pluginkit.CapReadComposition, pluginkit.CapPersistData}, pluginkit.CapRewriteCommit, true, all,
			[]string{pluginkit.CapReadCommit, pluginkit.CapRewriteCommit}},
		{"unchecking drops dependents", []string{pluginkit.CapReadCandidates, pluginkit.CapFilter, pluginkit.CapAnnotate}, pluginkit.CapReadCandidates, false, all, nil},
		{"a capability not requested is never added", nil, pluginkit.CapFilter, true, []string{pluginkit.CapReadCandidates}, nil},
		{"a needed capability not requested is not added", nil, pluginkit.CapFilter, true, []string{pluginkit.CapFilter}, []string{pluginkit.CapFilter}},
		{"persist data excludes rewriting", []string{pluginkit.CapReadCommit, pluginkit.CapRewriteCommit}, pluginkit.CapPersistData, true, all,
			[]string{pluginkit.CapReadCommit, pluginkit.CapPersistData}},
	} {
		if got := pluginkit.ToggleCapability(tc.current, tc.cap, tc.checked, tc.requested); !slices.Equal(got, tc.want) {
			t.Errorf("%s: %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestGrantStatesAndTheRunningOrder(t *testing.T) {
	a := pluginkit.Package{ID: "a", Kind: pluginkit.KindScript, ContentHash: "1"}
	b := pluginkit.Package{ID: "b", Kind: pluginkit.KindScript, ContentHash: "2"}
	g := &pluginkit.Grants{Plugins: []pluginkit.Grant{{ID: "b", Hash: "2", Enabled: true}, {ID: "a", Hash: "old", Enabled: true}}}
	if s := pluginkit.GrantState(a, g.Grant("a")); s != pluginkit.GrantStale {
		t.Errorf("a changed pack is %s", s)
	}
	if s := pluginkit.GrantState(a, nil); s != pluginkit.GrantUngranted {
		t.Errorf("an ungranted pack is %s", s)
	}
	if got := pluginkit.RunningScripts(g, []pluginkit.Package{a, b}); !slices.Equal(got, []string{"b"}) {
		t.Errorf("running %v", got)
	}
	var many pluginkit.Grants
	var packs []pluginkit.Package
	for i := range 10 {
		id := string(rune('a' + i))
		many.Plugins = append(many.Plugins, pluginkit.Grant{ID: id, Hash: id, Enabled: true})
		packs = append(packs, pluginkit.Package{ID: id, Kind: pluginkit.KindScript, ContentHash: id})
	}
	if got := pluginkit.RunningScripts(&many, packs); len(got) != pluginkit.MaxRunningScripts {
		t.Errorf("%d scripts run", len(got))
	}
}

func TestGrantDeletesDataOnlyWithoutPersistData(t *testing.T) {
	saved := &pluginkit.Grant{Granted: []string{pluginkit.CapPersistData}}
	if !pluginkit.GrantDeletesData(saved, []string{pluginkit.CapReadCommit}, 0) {
		t.Error("revoking persist_data keeps the data")
	}
	if pluginkit.GrantDeletesData(saved, []string{pluginkit.CapPersistData}, 10) {
		t.Error("keeping persist_data deletes the data")
	}
	if !pluginkit.GrantDeletesData(nil, nil, 1) {
		t.Error("stored data left from an earlier grant is kept")
	}
	if got := pluginkit.Kilobytes(1); got != "1 KB" {
		t.Errorf("1 byte is %s", got)
	}
	if got := pluginkit.Kilobytes(2049); got != "3 KB" {
		t.Errorf("2049 bytes are %s", got)
	}
}

func TestSettingValuesFallBackToTheirDefaults(t *testing.T) {
	n := pluginkit.Setting{Key: "n", Type: "number", Default: float64(4)}
	if v := pluginkit.SettingValue(n, map[string]any{"n": "x"}); v != int64(4) {
		t.Errorf("a wrong type reads %v", v)
	}
	if v := pluginkit.SettingValue(n, map[string]any{"n": float64(7)}); v != int64(7) {
		t.Errorf("a stored number reads %v", v)
	}
	b := pluginkit.Setting{Key: "b", Type: "bool", Default: true}
	if v := pluginkit.SettingValue(b, nil); v != true {
		t.Errorf("a missing bool reads %v", v)
	}
	if k := pluginkit.SettingErrorKey("设置项 level 的值不合规"); k != "level" {
		t.Errorf("the refused setting is %q", k)
	}
}

func TestRootsComeFromTheHostOptions(t *testing.T) {
	dir := t.TempDir()
	options := filepath.Join(dir, "runtime-options.json")
	if err := os.WriteFile(options, []byte(`{"sound_packs":"/opt/msime/sound-packs","plugin_packs":"relative","user_data":"/home/me/.local/share/msime"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	r := pluginkit.ResolveRoots(hostenv.Env{Platform: hostenv.PlatformLinux, HostOptions: options}, hostenv.Paths{PreferencesDirectory: "/prefs"}, true)
	if r.StateRoot != "/prefs" || r.SoundPacks != "/opt/msime/sound-packs" || r.PluginPacks != "" || r.UserData != "/home/me/.local/share/msime" || !r.ScriptPage {
		t.Errorf("roots %+v", r)
	}
	req := r.Request(map[string]any{"operation": "catalog"})
	if _, ok := req["plugin_packs"]; ok || req["script_page"] != true {
		t.Errorf("request %v", req)
	}
	// Phones have no grant page and never run scripts.
	r = pluginkit.ResolveRoots(hostenv.Env{Platform: hostenv.PlatformAndroid, Mobile: true}, hostenv.Paths{PreferencesDirectory: "/data"}, true)
	if r.ScriptPage {
		t.Error("a phone asks for the grant page")
	}
	// Linux finds the bundled sound packs beside the resources when the document names none.
	res := filepath.Join(dir, "resources")
	packs := filepath.Join(dir, "sound-packs")
	if err := os.MkdirAll(packs, 0o700); err != nil {
		t.Fatal(err)
	}
	r = pluginkit.ResolveRoots(hostenv.Env{Platform: hostenv.PlatformLinux}, hostenv.Paths{PreferencesDirectory: "/prefs", Resources: res}, false)
	if r.SoundPacks != packs {
		t.Errorf("sound packs %q", r.SoundPacks)
	}
}

func TestTouchKindsFollowWhatTheKeyboardReads(t *testing.T) {
	if got := pluginkit.TouchKinds(pluginkit.TouchFlags{}); !slices.Equal(got, []string{pluginkit.KindSound}) {
		t.Errorf("bare touch kinds %v", got)
	}
	got := pluginkit.TouchKinds(pluginkit.TouchFlags{Triggers: true, Wordbooks: true})
	if !slices.Equal(got, []string{pluginkit.KindSound, pluginkit.KindCommandTable, pluginkit.KindPhraseTable, pluginkit.KindWordbook}) {
		t.Errorf("touch kinds %v", got)
	}
	if got := pluginkit.CommunityKinds(true); got[len(got)-1] != pluginkit.KindScript {
		t.Errorf("a script host shares %v", got)
	}
}
