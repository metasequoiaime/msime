package svc

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"sync"
	"testing"

	"msime/core/plugins"
	"msime/core/wire"
)

type scriptGrantValidatorFunc func([]byte, []string, []string, uint32) (string, error)

func (validate scriptGrantValidatorFunc) ValidateScriptModule(module []byte, permissions, hooks []string, pages uint32) (string, error) {
	return validate(module, permissions, hooks, pages)
}

func grantSetFixture(t *testing.T, state, id, permissions string, module []byte) (string, string) {
	t.Helper()
	if !plugins.Script.Supported() {
		t.Skip("此平台没有脚本插件")
	}
	manifest := strings.Replace(syntheticScriptManifest, "id='synthetic'", fmt.Sprintf("id='%s'", id), 1)
	manifest = strings.Replace(manifest, "[script]", "permissions="+permissions+"\n[script]", 1)
	root := filepath.Join(state, "plugins")
	writeScriptTestFile(t, filepath.Join(root, "script", id, "plugin.toml"), []byte(manifest))
	writeScriptTestFile(t, filepath.Join(root, "script", id, "main.wasm"), module)
	return root, plugins.ScriptContentHash([]byte(manifest), module, nil)
}

func grantSetRequest(state, id, hash string, enabled bool, granted []string) map[string]any {
	if granted == nil {
		granted = []string{}
	}
	return map[string]any{"state_root": state, "action": map[string]any{
		"operation": "set_script_grant", "id": id, "hash": hash, "enabled": enabled, "granted": granted,
	}}
}

func TestPluginsSetScriptGrantWithoutValidatorDoesNotUseRust(t *testing.T) {
	if !plugins.Script.Supported() {
		t.Skip("此平台没有脚本插件")
	}
	state := t.TempDir()
	_, hash := grantSetFixture(t, state, "synthetic", "[]", []byte("synthetic-module"))
	core := wire.New(wire.Options{})
	defer core.Close()
	rusT := &pluginsRemoveRustRecorder{}
	pluginsRegister(core, &Deps{Rust: rusT})
	request, err := json.Marshal(grantSetRequest(state, "synthetic", hash, true, nil))
	if err != nil {
		t.Fatal(err)
	}
	raw, err := core.Call(context.Background(), "plugins", request)
	if err != nil || string(raw) != `{"error":"engine_unavailable","ok":false}` || rusT.called {
		t.Fatalf("response=%s err=%v rust=%v", raw, err, rusT.called)
	}
}

func callGrantSet(t *testing.T, request map[string]any, validator plugins.ScriptModuleValidator) []byte {
	t.Helper()
	core := wire.New(wire.Options{})
	defer core.Close()
	rust := &pluginsRemoveRustRecorder{}
	pluginsRegister(core, &Deps{Rust: rust, ScriptModuleValidator: validator})
	input, err := json.Marshal(request)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := core.Call(context.Background(), "plugins", input)
	if err != nil || rust.called {
		t.Fatalf("Go grant call: %s err=%v native=%v", raw, err, rust.called)
	}
	return raw
}

func TestPluginsSetScriptGrantWritesOrderedAuthorityFromSameSnapshot(t *testing.T) {
	state := t.TempDir()
	root, hash := grantSetFixture(t, state, "synthetic", "['read_commit','persist_data']", []byte("synthetic-module"))
	_, otherHash := grantSetFixture(t, state, "other", "[]", []byte("synthetic-other"))
	writeGrantDocument(t, root, 7, []any{
		map[string]any{"id": "other", "hash": otherHash, "enabled": false, "granted": []string{}},
	})
	validate := scriptGrantValidatorFunc(func(module []byte, permissions, hooks []string, pages uint32) (string, error) {
		if string(module) != "synthetic-module" || !reflect.DeepEqual(permissions, []string{"read_commit", "persist_data"}) || !reflect.DeepEqual(hooks, []string{"commit"}) || pages != 16 {
			t.Fatalf("wrong validation snapshot: %s %#v %#v %d", module, permissions, hooks, pages)
		}
		return "", nil
	})
	for _, enabled := range []bool{false, true, false} {
		raw := callGrantSet(t, grantSetRequest(state, "synthetic", hash, enabled, []string{"persist_data", "read_commit", "read_commit"}), validate)
		if !bytes.Contains(raw, []byte(`"ok":true`)) {
			t.Fatalf("grant failed: %s", raw)
		}
		doc := plugins.ReadScriptGrants(root)
		if len(doc.Plugins) != 2 || doc.Plugins[0].ID != "other" || doc.Plugins[1].Hash != hash || doc.Plugins[1].Enabled != enabled || !reflect.DeepEqual(doc.Plugins[1].Granted, []string{"read_commit", "persist_data"}) {
			t.Fatalf("unexpected authority: %#v", doc)
		}
	}
}

func TestPluginsSetScriptGrantHashAndModuleFailuresDoNotChangeAuthority(t *testing.T) {
	state := t.TempDir()
	root, hash := grantSetFixture(t, state, "synthetic", "[]", []byte("synthetic-module"))
	before := writeGrantDocument(t, root, 7, []any{scriptGrantRow("synthetic", true)})
	for _, tc := range []struct {
		hash, issue, code string
		err               error
	}{
		{"stale", "", "plugin_script_changed", nil},
		{hash, "synthetic-invalid-module", "plugin_script_grant_invalid", nil},
		{hash, "", "engine_error", errors.New("synthetic-engine-failure")},
	} {
		called := false
		validate := scriptGrantValidatorFunc(func([]byte, []string, []string, uint32) (string, error) {
			called = true
			return tc.issue, tc.err
		})
		raw := callGrantSet(t, grantSetRequest(state, "synthetic", tc.hash, true, nil), validate)
		if !bytes.Contains(raw, []byte(`"error":"`+tc.code+`"`)) || called != (tc.hash == hash) {
			t.Fatalf("failure priority: %s called=%v", raw, called)
		}
		after, err := os.ReadFile(filepath.Join(root, plugins.ScriptGrantsFile))
		if err != nil || !bytes.Equal(before, after) {
			t.Fatal("validation failure modified authority")
		}
	}
}

func TestPluginsSetScriptGrantRejectsUnknownCapabilitiesAndIDBeforeCreatingRoot(t *testing.T) {
	if !plugins.Script.Supported() {
		t.Skip("此平台没有脚本插件")
	}
	validate := scriptGrantValidatorFunc(func([]byte, []string, []string, uint32) (string, error) {
		t.Fatal("invalid request validated a module")
		return "", nil
	})
	for _, tc := range []struct {
		id      string
		granted []string
		detail  string
	}{
		{"../outside", []string{"future"}, "未知的能力 future"},
		{"../outside", nil, "插件 id 无效"},
		{"synthetic", []string{"future"}, "未知的能力 future"},
	} {
		state := t.TempDir()
		raw := callGrantSet(t, grantSetRequest(state, tc.id, "synthetic-hash", true, tc.granted), validate)
		if !bytes.Contains(raw, []byte(tc.detail)) {
			t.Fatalf("invalid grant: %s", raw)
		}
		if _, err := os.Lstat(filepath.Join(state, "plugins")); !os.IsNotExist(err) {
			t.Fatal("invalid grant created root")
		}
	}
}

func TestPluginsSetScriptGrantRevokingStoragePreservesSettingsAndAdvancesEpoch(t *testing.T) {
	state := t.TempDir()
	root, hash := grantSetFixture(t, state, "synthetic", "['persist_data']", []byte("synthetic-module"))
	writeGrantDocument(t, root, 7, []any{map[string]any{"id": "synthetic", "hash": hash, "enabled": true, "granted": []string{"persist_data"}}})
	writeScriptTestFile(t, filepath.Join(root, plugins.ScriptSettingsFile), []byte(`{"format_version":1,"revision":7,"plugins":{"synthetic":{"values":{"number":5},"storage_epoch":2}}}`))
	writeScriptTestFile(t, filepath.Join(root, plugins.ScriptDataDirectory, "synthetic.bin"), []byte("synthetic-storage"))
	validate := scriptGrantValidatorFunc(func([]byte, []string, []string, uint32) (string, error) { return "", nil })
	if raw := callGrantSet(t, grantSetRequest(state, "synthetic", hash, false, nil), validate); !bytes.Contains(raw, []byte(`"ok":true`)) {
		t.Fatal(string(raw))
	}
	document := readScriptTestDocument(t, root)
	entry := document["plugins"].(map[string]any)["synthetic"].(map[string]any)
	if entry["storage_epoch"] != uint64(3) || entry["values"].(map[string]any)["number"] != uint64(5) {
		t.Fatalf("storage revocation changed values or lost generation: %#v", document)
	}
	if _, err := os.Lstat(filepath.Join(root, plugins.ScriptDataDirectory, "synthetic.bin")); !os.IsNotExist(err) {
		t.Fatal("revocation retained storage")
	}
}

func TestPluginsSetScriptGrantChecksUnrequestedPermissionsAfterModule(t *testing.T) {
	state := t.TempDir()
	root, hash := grantSetFixture(t, state, "synthetic", "[]", []byte("synthetic-module"))
	called := false
	validate := scriptGrantValidatorFunc(func([]byte, []string, []string, uint32) (string, error) { called = true; return "", nil })
	raw := callGrantSet(t, grantSetRequest(state, "synthetic", hash, true, []string{"read_commit"}), validate)
	if !called || !bytes.Contains(raw, []byte("清单没有申请 read_commit")) {
		t.Fatalf("permission rejection: %s", raw)
	}
	if _, err := os.Lstat(filepath.Join(root, plugins.ScriptGrantsFile)); !os.IsNotExist(err) {
		t.Fatal("rejected permissions wrote authority")
	}
}

func TestPluginsSetScriptGrantConcurrentWritesPreserveOtherEntries(t *testing.T) {
	state := t.TempDir()
	var requests [][]byte
	root := filepath.Join(state, "plugins")
	for i := range 4 {
		id := fmt.Sprintf("synthetic%d", i)
		_, hash := grantSetFixture(t, state, id, "[]", []byte("synthetic-module"))
		request, err := json.Marshal(grantSetRequest(state, id, hash, true, nil))
		if err != nil {
			t.Fatal(err)
		}
		requests = append(requests, request)
	}
	core := wire.New(wire.Options{})
	defer core.Close()
	validate := scriptGrantValidatorFunc(func([]byte, []string, []string, uint32) (string, error) { return "", nil })
	pluginsRegister(core, &Deps{ScriptModuleValidator: validate})
	var writers sync.WaitGroup
	for _, request := range requests {
		writers.Go(func() {
			raw, err := core.Call(context.Background(), "plugins", request)
			if err != nil || !bytes.Contains(raw, []byte(`"ok":true`)) {
				t.Errorf("concurrent grant: %s err=%v", raw, err)
			}
		})
	}
	writers.Wait()
	document := plugins.ReadScriptGrants(root)
	if len(document.Plugins) != 4 {
		t.Fatalf("lost concurrent grants: %#v", document)
	}
}

func TestPluginsSetScriptGrantKeepsOpenedRootAfterPathReplacement(t *testing.T) {
	state := t.TempDir()
	root, hash := grantSetFixture(t, state, "synthetic", "[]", []byte("synthetic-module"))
	_, otherHash := grantSetFixture(t, state, "other", "[]", []byte("synthetic-other"))
	writeGrantDocument(t, root, 7, []any{map[string]any{"id": "other", "hash": otherHash, "enabled": false, "granted": []string{}}})
	moved := filepath.Join(state, "moved-plugins")
	marker := []byte("synthetic-unrelated-authority")
	validate := scriptGrantValidatorFunc(func([]byte, []string, []string, uint32) (string, error) {
		if err := os.Rename(root, moved); err != nil {
			return "", err
		}
		writeScriptTestFile(t, filepath.Join(root, plugins.ScriptGrantsFile), marker)
		return "", nil
	})
	if raw := callGrantSet(t, grantSetRequest(state, "synthetic", hash, true, nil), validate); !bytes.Contains(raw, []byte(`"ok":true`)) {
		t.Fatal(string(raw))
	}
	document := plugins.ReadScriptGrants(moved)
	if len(document.Plugins) != 2 || document.Plugins[0].ID != "other" || document.Plugins[1].Hash != hash {
		t.Fatalf("opened-root entries changed: %#v", document)
	}
	data, err := os.ReadFile(filepath.Join(root, plugins.ScriptGrantsFile))
	if err != nil || !bytes.Equal(data, marker) {
		t.Fatal("grant followed replacement root")
	}
}

func TestPluginsSetScriptGrantAcceptsSearchOnlyKindDirectory(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("目录搜索权限在 Unix 上验收")
	}
	state := t.TempDir()
	root, hash := grantSetFixture(t, state, "synthetic", "[]", []byte("synthetic-module"))
	parent := filepath.Join(root, "script")
	if err := os.Chmod(parent, 0100); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(parent, 0700) })
	if directory, err := os.Open(parent); err == nil {
		directory.Close()
		t.Skip("当前用户可读无读取权限的目录")
	}
	validate := scriptGrantValidatorFunc(func([]byte, []string, []string, uint32) (string, error) { return "", nil })
	if raw := callGrantSet(t, grantSetRequest(state, "synthetic", hash, true, nil), validate); !bytes.Contains(raw, []byte(`"ok":true`)) {
		t.Fatalf("known-id load required parent read permission: %s", raw)
	}
	if document := plugins.ReadScriptGrants(root); len(document.Plugins) != 1 || document.Plugins[0].Hash != hash {
		t.Fatalf("search-only authority: %#v", document)
	}
}
