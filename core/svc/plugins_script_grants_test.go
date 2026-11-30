package svc

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"msime/core/base/sjson"
	"msime/core/plugins"
	"msime/core/prefs"
)

const syntheticGrantHash = "0000000000000000000000000000000000000000000000000000000000000000"

func scriptGrantFixture(t *testing.T, state, id, trigger string) string {
	t.Helper()
	root := scriptSettingsFixture(t, state, id)
	manifest := strings.Replace(syntheticScriptManifest, "id='synthetic'", fmt.Sprintf("id='%s'", id), 1)
	manifest = strings.Replace(manifest, "[script]", "permissions=['provide_commands']\n[script]", 1)
	manifest = strings.Replace(manifest, "['commit']", "['command']", 1)
	manifest += fmt.Sprintf("commands=[{trigger=%q,title='合成'}]\n", trigger)
	writeScriptTestFile(t, filepath.Join(root, "script", id, "plugin.toml"), []byte(manifest))
	return root
}

func scriptGrantRow(id string, enabled bool, granted ...string) map[string]any {
	if granted == nil {
		granted = []string{}
	}
	return map[string]any{"id": id, "hash": syntheticGrantHash, "enabled": enabled, "granted": granted}
}

func writeGrantDocument(t *testing.T, root string, revision uint64, rows []any) []byte {
	t.Helper()
	data, err := sjson.MarshalPretty(map[string]any{"format_version": uint64(1), "revision": revision, "plugins": rows})
	if err != nil {
		t.Fatal(err)
	}
	writeScriptTestFile(t, filepath.Join(root, plugins.ScriptGrantsFile), data)
	return data
}

func scriptGrantsRequest(t *testing.T, state string, action map[string]any, userData string) []byte {
	t.Helper()
	rpc := map[string]any{"state_root": state, "action": action}
	if userData != "" {
		rpc["user_data"] = userData
	}
	rust := &pluginsRemoveRustRecorder{}
	raw := pluginCatalogCall(t, rpc, rust)
	if rust.called {
		t.Fatalf("grant request called Rust: %s", raw)
	}
	return raw
}

func grantView(t *testing.T, raw []byte) plugins.ScriptGrantsView {
	t.Helper()
	var envelope struct {
		OK    bool                     `json:"ok"`
		Value plugins.ScriptGrantsView `json:"value"`
	}
	if json.Unmarshal(raw, &envelope) != nil || !envelope.OK {
		t.Fatalf("invalid grants response: %s", raw)
	}
	return envelope.Value
}

func scriptUserCommandFixture(t *testing.T, state string, triggers ...string) {
	t.Helper()
	rows := make([]string, 0, len(triggers))
	for _, trigger := range triggers {
		rows = append(rows, fmt.Sprintf("{trigger=%q,title='合成',template='合成'}", trigger))
	}
	manifest := "schema_version=1\nkind='command_table'\nid='table'\nname='合成'\nversion='1'\nlicense='MIT'\ncommands=[" + strings.Join(rows, ",") + "]"
	writeScriptTestFile(t, filepath.Join(state, "plugins", "command_table", "table", "plugin.toml"), []byte(manifest))
	snapshot := prefs.DefaultPreferencesSnapshot()
	snapshot.Revision = 1
	snapshot.Preferences.Plugins.CommandTables = []string{"table"}
	data, err := sjson.MarshalPretty(snapshot)
	if err != nil {
		t.Fatal(err)
	}
	writeScriptTestFile(t, filepath.Join(state, "preferences.json"), data)
}

func TestPluginsScriptGrantsViewUsesDeclarationsAndCommandTables(t *testing.T) {
	state := t.TempDir()
	root := scriptGrantFixture(t, state, "first", "zz")
	scriptGrantFixture(t, state, "second", "zzx")
	scriptGrantFixture(t, state, "third", "zzxa")
	scriptUserCommandFixture(t, state, "zzq")
	before := writeGrantDocument(t, root, 7, []any{scriptGrantRow("first", true, "provide_commands"), scriptGrantRow("second", true, "provide_commands"), scriptGrantRow("third", true, "provide_commands")})
	userData := t.TempDir()
	writeScriptTestFile(t, filepath.Join(userData, plugins.ScriptHealthFile), []byte(`{"format_version":1,"plugins":[{"id":"../diagnostic","hash":"different","disabled":"slow"}]}`))
	view := grantView(t, scriptGrantsRequest(t, state, map[string]any{"operation": "script_grants", "extra": true}, userData))
	if view.Revision != 7 || len(view.Commands) != 3 || view.Commands[0].Status != "shadowed_by_user_table" || view.Commands[1].Status != "active" || view.Commands[2].Status != "shadowed_by_plugin" || len(view.Health) != 1 {
		t.Fatalf("grant command view: %#v", view)
	}
	after, err := os.ReadFile(filepath.Join(root, plugins.ScriptGrantsFile))
	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("grant view wrote authorization")
	}
}

func TestPluginsScriptGrantsReorderIsAtomicAndPreservesEntries(t *testing.T) {
	state := t.TempDir()
	root := scriptGrantFixture(t, state, "first", "zz")
	scriptGrantFixture(t, state, "second", "zzx")
	before := writeGrantDocument(t, root, plugins.MaxScriptRevision-2, []any{scriptGrantRow("first", true, "provide_commands"), scriptGrantRow("second", true, "provide_commands")})
	for _, ids := range [][]string{{"missing"}, {"second", "second"}} {
		raw := scriptGrantsRequest(t, state, map[string]any{"operation": "reorder_scripts", "ids": ids}, "")
		if !bytes.Contains(raw, []byte(`"error":"plugin_script_grant_invalid"`)) {
			t.Fatalf("invalid reorder accepted: %s", raw)
		}
		after, err := os.ReadFile(filepath.Join(root, plugins.ScriptGrantsFile))
		if err != nil || !bytes.Equal(before, after) {
			t.Fatal("invalid reorder changed authorization")
		}
	}
	view := grantView(t, scriptGrantsRequest(t, state, map[string]any{"operation": "reorder_scripts", "ids": []string{"second"}}, ""))
	if view.Revision != plugins.MaxScriptRevision-1 || len(view.Plugins) != 2 || view.Plugins[0].ID != "second" || view.Commands[0].ID != "second" || view.Commands[1].Status != "shadowed_by_plugin" {
		t.Fatalf("reorder lost execution order: %#v", view)
	}
	for _, grant := range view.Plugins {
		if !grant.Enabled || grant.Hash != syntheticGrantHash || len(grant.Granted) != 1 || grant.Granted[0] != "provide_commands" {
			t.Fatalf("reorder changed grant: %#v", grant)
		}
	}
}

func TestPluginsScriptGrantsCommandLimitCountsEnabledMissingEntries(t *testing.T) {
	state := t.TempDir()
	root := scriptGrantFixture(t, state, "last", "zz")
	rows := []any{}
	for i := 0; i < plugins.MaxEnabledScripts; i++ {
		rows = append(rows, scriptGrantRow(fmt.Sprintf("missing-%d", i), true))
	}
	rows = append(rows, scriptGrantRow("last", true, "provide_commands"))
	writeGrantDocument(t, root, 5, rows)
	view := grantView(t, scriptGrantsRequest(t, state, map[string]any{"operation": "script_grants"}, ""))
	if len(view.Plugins) != 9 || len(view.Commands) != 0 {
		t.Fatalf("missing enabled rows failed to consume slots: %#v", view)
	}
}

func TestPluginsScriptGrantsUnknownFormatAndMissingRootRemainUntouched(t *testing.T) {
	state := t.TempDir()
	root := scriptGrantFixture(t, state, "synthetic", "zz")
	before := []byte(`{"format_version":2,"plugins":true}`)
	writeScriptTestFile(t, filepath.Join(root, plugins.ScriptGrantsFile), before)
	raw := scriptGrantsRequest(t, state, map[string]any{"operation": "reorder_scripts", "ids": []string{}}, "")
	if !bytes.Contains(raw, []byte(`"error":"plugin_script_grants_format"`)) {
		t.Fatalf("unknown format was editable: %s", raw)
	}
	after, err := os.ReadFile(filepath.Join(root, plugins.ScriptGrantsFile))
	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("unknown authorization format changed")
	}
	view := grantView(t, scriptGrantsRequest(t, state, map[string]any{"operation": "script_grants"}, ""))
	if view.Revision != 0 || len(view.Plugins) != 0 {
		t.Fatal("unknown authorization format became active")
	}
	missing := t.TempDir()
	raw = scriptGrantsRequest(t, missing, map[string]any{"operation": "reorder_scripts", "ids": []string{}}, "")
	if !bytes.Contains(raw, []byte(`"error":"plugin_script_missing"`)) {
		t.Fatalf("missing root: %s", raw)
	}
	if entries, err := os.ReadDir(missing); err != nil || len(entries) != 0 {
		t.Fatal("reorder created the missing root")
	}
}

func TestPluginsScriptGrantsConcurrentReordersKeepGenerationAndPermissions(t *testing.T) {
	state := t.TempDir()
	root := scriptGrantFixture(t, state, "first", "zz")
	rows := []any{scriptGrantRow("first", true, "provide_commands"), scriptGrantRow("second", false, "read_commit")}
	writeGrantDocument(t, root, plugins.MaxScriptRevision-13, rows)
	settings := []byte(`{"format_version":1,"revision":6,"plugins":{}}`)
	writeScriptTestFile(t, filepath.Join(root, plugins.ScriptSettingsFile), settings)
	var workers sync.WaitGroup
	for i := 0; i < 12; i++ {
		workers.Go(func() {
			id := "first"
			if i%2 == 0 {
				id = "second"
			}
			raw := scriptGrantsRequest(t, state, map[string]any{"operation": "reorder_scripts", "ids": []string{id}}, "")
			if !bytes.Contains(raw, []byte(`"ok":true`)) {
				t.Errorf("concurrent reorder: %s", raw)
			}
		})
	}
	workers.Wait()
	document := plugins.ReadScriptGrants(root)
	if document.Revision != plugins.MaxScriptRevision-1 || len(document.Plugins) != 2 {
		t.Fatalf("concurrent authorization writes lost a generation: %#v", document)
	}
	for _, grant := range document.Plugins {
		if grant.Hash != syntheticGrantHash || (grant.ID == "first" && (!grant.Enabled || strings.Join(grant.Granted, ",") != "provide_commands")) || (grant.ID == "second" && (grant.Enabled || strings.Join(grant.Granted, ",") != "read_commit")) {
			t.Fatalf("reorder changed permissions: %#v", grant)
		}
	}
	after, err := os.ReadFile(filepath.Join(root, plugins.ScriptSettingsFile))
	if err != nil || !bytes.Equal(after, settings) {
		t.Fatal("reorder changed settings or storage epoch")
	}
}
