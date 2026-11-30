package plugins

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func runtimePackFixture(t *testing.T, root, id string, data bool) (string, []byte) {
	t.Helper()
	if !Script.Supported() {
		t.Skip("此平台没有脚本插件")
	}
	manifest := strings.Replace(scriptManifest("permissions=['provide_commands','persist_data']"), "id='synthetic'", "id='"+id+"'", 1)
	manifest = strings.Replace(manifest, "hooks=['commit']", "hooks=['input','command']", 1) + "commands=[{trigger='zz',title='合成',arguments='extended'}]\n"
	if data {
		manifest += "data=['b.bin','a.bin']\n"
	}
	manifest += `[[script.settings]]
key='flag'
title='开关'
type='bool'
default=true
[[script.settings]]
key='number'
title='数值'
type='number'
min=-8
max=8
default=3
[[script.settings]]
key='text'
title='文本'
type='text'
max_length=16
default='合成默认值'
`
	module := []byte("synthetic-unvalidated-module")
	pack := filepath.Join(root, "script", id)
	if err := os.MkdirAll(pack, 0700); err != nil {
		t.Fatal(err)
	}
	files := map[string][]byte{ManifestName: []byte(manifest), "main.wasm": module}
	var ordered [][]byte
	if data {
		files["a.bin"] = []byte("synthetic-a")
		files["b.bin"] = []byte("synthetic-b")
		ordered = [][]byte{files["b.bin"], files["a.bin"]}
	}
	for name, contents := range files {
		if err := os.WriteFile(filepath.Join(pack, name), contents, 0600); err != nil {
			t.Fatal(err)
		}
	}
	return ScriptContentHash(files[ManifestName], module, ordered), module
}

func runtimeGrantFixture(t *testing.T, root string, grants []ScriptGrant, values map[string]ScriptPluginSettings) {
	t.Helper()
	write, err := LockRootWrite(root)
	if err != nil {
		t.Fatal(err)
	}
	defer write.Close()
	document := emptyScriptGrants()
	document.RevisionEpoch = 3
	document.Revision = 7
	document.Plugins = grants
	if err := writeScriptGrants(write.Directory, document); err != nil {
		t.Fatal(err)
	}
	settings := emptyScriptSettings()
	settings.Revision = 9
	for id, value := range values {
		settings.Plugins[id] = value
	}
	if err := writeScriptSettings(write.Directory, settings); err != nil {
		t.Fatal(err)
	}
}

func TestScriptRuntimeUsesApprovedBytesOrderedDataAndSettingABIWithoutCompiling(t *testing.T) {
	root := t.TempDir()
	hash, module := runtimePackFixture(t, root, "synthetic", true)
	runtimeGrantFixture(t, root, []ScriptGrant{{ID: "synthetic", Hash: hash, Enabled: true, Granted: []string{"provide_commands", "persist_data"}}}, map[string]ScriptPluginSettings{"synthetic": {Values: map[string]any{"flag": false, "number": int64(-5), "text": "合成值"}, StorageEpoch: 8}})
	snapshot, err := LoadScriptRuntime(root, "")
	if err != nil {
		t.Fatal(err)
	}
	if snapshot.RevisionEpoch != 3 || snapshot.Revision != 7 || snapshot.SettingsRevision != 9 || len(snapshot.Issues) != 0 || len(snapshot.Document.Packs) != 1 {
		t.Fatalf("snapshot: %#v %v", snapshot, err)
	}
	pack := snapshot.Document.Packs[0]
	if pack.Pending || !bytes.Equal(pack.Module, module) || pack.Hash != hash || !reflect.DeepEqual(pack.Settings, []string{"0", "-5", "合成值"}) || !reflect.DeepEqual(pack.Data, []ScriptBytes{[]byte("synthetic-b"), []byte("synthetic-a")}) || len(pack.Commands) != 1 || !pack.Commands[0].Extended {
		t.Fatalf("runtime payload: %#v", pack)
	}
	raw, err := json.Marshal(snapshot.Document)
	if err != nil {
		t.Fatal(err)
	}
	var decoded struct {
		Packs []struct {
			Module []uint32
			Data   [][]uint32
		}
	}
	if err := json.Unmarshal(raw, &decoded); err != nil || len(decoded.Packs[0].Module) != len(module) {
		t.Fatalf("module/data were not integer arrays: %v", err)
	}
	for _, data := range []ScriptBytes{nil, {}, []byte{0, 1, 255}} {
		raw, err := json.Marshal(data)
		if err != nil || len(raw) == 0 || raw[0] != '[' {
			t.Fatal(string(raw), err)
		}
	}
}

func TestScriptRuntimeWaitingEntriesKeepTheirSlotsAndDeclaration(t *testing.T) {
	root := t.TempDir()
	var grants []ScriptGrant
	for i := range 10 {
		id := fmt.Sprintf("synthetic-%02d", i)
		hash, _ := runtimePackFixture(t, root, id, false)
		grants = append(grants, ScriptGrant{ID: id, Hash: hash, Enabled: true, Granted: []string{"provide_commands"}})
	}
	runtimeGrantFixture(t, root, grants, nil)
	if err := os.WriteFile(filepath.Join(root, "script", "synthetic-00", "main.wasm"), []byte("synthetic-changed"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(filepath.Join(root, "script", "synthetic-01")); err != nil {
		t.Fatal(err)
	}
	snapshot, err := LoadScriptRuntime(root, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(snapshot.Document.Packs) != 8 || len(snapshot.Issues) != 2 || !snapshot.Document.Packs[0].Pending || !snapshot.Document.Packs[1].Pending || snapshot.Document.Packs[7].ID != "synthetic-07" {
		t.Fatalf("waiting plan: %#v", snapshot)
	}
	if pack := snapshot.Document.Packs[0]; len(pack.Module) != 0 || len(pack.Data) != 0 || len(pack.Commands) != 1 || pack.Hash != grants[0].Hash {
		t.Fatalf("changed module was submitted or commands vanished: %#v", pack)
	}
	if pack := snapshot.Document.Packs[1]; len(pack.Commands) != 0 || len(pack.Declaration.Permissions) != 0 {
		t.Fatalf("missing declaration was invented: %#v", pack)
	}
}

func TestScriptRuntimeReadsDoNotCreateDirectoriesOrLocks(t *testing.T) {
	root := filepath.Join(t.TempDir(), "missing")
	snapshot, err := LoadScriptRuntime(root, "")
	if err != nil || len(snapshot.Document.Packs) != 0 {
		t.Fatal(snapshot, err)
	}
	if _, err := os.Stat(root); !os.IsNotExist(err) {
		t.Fatal("runtime read created root")
	}
	for _, pair := range [][2]string{{"relative", ""}, {root, "relative"}} {
		if _, err := LoadScriptRuntime(pair[0], pair[1]); err == nil {
			t.Fatal("relative root accepted")
		}
	}
}
