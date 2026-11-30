package rust

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"msime/core/plugins"
	"msime/core/wire"
)

type settingsScriptValidator struct{ called bool }

func (validate *settingsScriptValidator) ValidateScriptModule(module []byte, permissions, hooks []string, pages uint32) (string, error) {
	validate.called = true
	return "synthetic-settings-engine-rejection", nil
}

func TestSettingsRouterInjectsScriptValidatorBeforeAuthorityWrite(t *testing.T) {
	if !plugins.Script.Supported() {
		t.Skip("此平台没有脚本插件")
	}
	state := t.TempDir()
	manifest := []byte("schema_version=2\nkind='script'\nid='synthetic'\nname='合成'\nversion='1'\nlicense='MIT'\n[script]\nabi=1\nmodule='main.wasm'\nhooks=['commit']\n")
	module := []byte("synthetic-settings-module")
	directory := filepath.Join(state, "plugins", "script", "synthetic")
	if err := os.MkdirAll(directory, 0700); err != nil {
		t.Fatal(err)
	}
	for name, data := range map[string][]byte{"plugin.toml": manifest, "main.wasm": module} {
		if err := os.WriteFile(filepath.Join(directory, name), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	validator := &settingsScriptValidator{}
	transport, err := routed(wire.New(wire.Options{}), gocoreSetup{scriptModuleValidator: validator})
	if err != nil {
		t.Fatal(err)
	}
	defer transport.Close()
	request, err := json.Marshal(map[string]any{"state_root": state, "action": map[string]any{"operation": "set_script_grant", "id": "synthetic", "hash": plugins.ScriptContentHash(manifest, module, nil), "enabled": true, "granted": []string{}}})
	if err != nil {
		t.Fatal(err)
	}
	raw, err := transport.Call(context.Background(), "plugins", request)
	if err != nil || !validator.called || !bytes.Contains(raw, []byte(`"error":"plugin_script_grant_invalid"`)) || !bytes.Contains(raw, []byte("synthetic-settings-engine-rejection")) {
		t.Fatalf("settings grant: %s err=%v called=%v", raw, err, validator.called)
	}
	if _, err := os.Lstat(filepath.Join(state, "plugins", plugins.ScriptGrantsFile)); !os.IsNotExist(err) {
		t.Fatal("rejected settings grant wrote authority")
	}
}
