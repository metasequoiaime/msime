package svc

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"msime/core/plugins"
	"msime/core/wire"
)

type scriptImportValidator struct {
	scriptGrantValidatorFunc
	allow, known bool
	policyError  error
	policyCalls  int
}

func (validator *scriptImportValidator) ScriptImportWithoutPage() (bool, bool, error) {
	validator.policyCalls++
	return validator.allow, validator.known, validator.policyError
}

func scriptImportSource(t *testing.T) (string, string) {
	t.Helper()
	root, hash := grantSetFixture(t, t.TempDir(), "synthetic", "[]", []byte("synthetic-module"))
	return filepath.Join(root, "script", "synthetic"), hash
}

func callScriptImport(t *testing.T, state, source string, page bool, validator plugins.ScriptModuleValidator, rust *pluginsRemoveRustRecorder) []byte {
	t.Helper()
	core := wire.New(wire.Options{})
	defer core.Close()
	pluginsRegister(core, &Deps{ScriptModuleValidator: validator, Rust: rust})
	request, err := json.Marshal(map[string]any{"state_root": state, "script_page": page, "action": map[string]string{"operation": "import", "source": source}})
	if err != nil {
		t.Fatal(err)
	}
	raw, err := core.Call(context.Background(), "plugins", request)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestScriptImportUsesActualBuildPolicyBeforeInstalling(t *testing.T) {
	source, _ := scriptImportSource(t)
	for _, tc := range []struct {
		name               string
		page, allow, known bool
		policyError        error
		code               string
		native             bool
	}{
		{"authorization page", true, false, false, nil, "", false},
		{"development no page", false, true, true, nil, "", false},
		{"release no page", false, false, true, nil, "plugin_invalid", false},
		{"unknown old library", false, false, false, nil, "engine_unavailable", false},
		{"build query failed", false, false, false, errors.New("synthetic-policy-failure"), "engine_error", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			state := t.TempDir()
			validator := &scriptImportValidator{scriptGrantValidatorFunc: func([]byte, []string, []string, uint32) (string, error) { return "", nil }, allow: tc.allow, known: tc.known, policyError: tc.policyError}
			rust := &pluginsRemoveRustRecorder{}
			raw := callScriptImport(t, state, source, tc.page, validator, rust)
			if rust.called != tc.native {
				t.Fatalf("native=%v response=%s", rust.called, raw)
			}
			if tc.code != "" && !bytes.Contains(raw, []byte(`"error":"`+tc.code+`"`)) {
				t.Fatal(string(raw))
			}
			if tc.page && validator.policyCalls != 0 {
				t.Fatal("authorization page depended on build exception")
			}
			if tc.native || tc.code != "" {
				if _, err := os.Stat(filepath.Join(state, "plugins")); !os.IsNotExist(err) {
					t.Fatal("policy rejection or fallback created root")
				}
			} else {
				if _, err := os.Stat(filepath.Join(state, "plugins", "script", "synthetic", "main.wasm")); err != nil {
					t.Fatal(err)
				}
				if _, err := os.Stat(filepath.Join(state, "plugins", plugins.ScriptGrantsFile)); !os.IsNotExist(err) {
					t.Fatal("import granted permissions")
				}
			}
		})
	}
}

func TestScriptImportRejectsModuleBeforePagePolicyAndDoesNotReplay(t *testing.T) {
	source, _ := scriptImportSource(t)
	state := t.TempDir()
	validator := &scriptImportValidator{scriptGrantValidatorFunc: func([]byte, []string, []string, uint32) (string, error) { return "synthetic-module-problem", nil }, known: true}
	rust := &pluginsRemoveRustRecorder{}
	raw := callScriptImport(t, state, source, false, validator, rust)
	if rust.called || validator.policyCalls != 0 || !bytes.Contains(raw, []byte("main.wasm 不是有效的脚本模块：synthetic-module-problem")) {
		t.Fatal(string(raw))
	}
	if _, err := os.Lstat(filepath.Join(state, "plugins")); !os.IsNotExist(err) {
		t.Fatal("invalid module created root")
	}
}

func TestScriptImportTightensOnlyChangedOrMissingInstalledAuthority(t *testing.T) {
	source, hash := scriptImportSource(t)
	validator := &scriptImportValidator{scriptGrantValidatorFunc: func([]byte, []string, []string, uint32) (string, error) { return "", nil }}
	for _, kind := range []string{"directory", "missing", "file"} {
		for _, sameHash := range []bool{false, true} {
			t.Run(kind+"-same="+map[bool]string{false: "no", true: "yes"}[sameHash], func(t *testing.T) {
				state := t.TempDir()
				root := filepath.Join(state, "plugins")
				old := filepath.Join(root, "script", "synthetic")
				switch kind {
				case "directory":
					writeScriptTestFile(t, filepath.Join(old, "old.txt"), []byte("synthetic-old"))
				case "file":
					writeScriptTestFile(t, old, []byte("synthetic-stray"))
				}
				oldHash := strings.Repeat("a", 64)
				if sameHash {
					oldHash = hash
				}
				row := scriptGrantRow("synthetic", true, "persist_data")
				row["hash"] = oldHash
				writeGrantDocument(t, root, 7, []any{row, scriptGrantRow("other", false)})
				settings := []byte(`{"format_version":1,"revision":7,"plugins":{"synthetic":{"values":{"number":5},"storage_epoch":2}}}`)
				writeScriptTestFile(t, filepath.Join(root, plugins.ScriptSettingsFile), settings)
				writeScriptTestFile(t, filepath.Join(root, plugins.ScriptDataDirectory, "synthetic.bin"), []byte("synthetic-storage"))
				rust := &pluginsRemoveRustRecorder{}
				raw := callScriptImport(t, state, source, true, validator, rust)
				if rust.called || !bytes.Contains(raw, []byte(`"ok":true`)) {
					t.Fatal(string(raw))
				}
				document := plugins.ReadScriptGrants(root)
				if len(document.Plugins) != 2 || document.Plugins[0].Hash != oldHash || document.Revision <= 7 {
					t.Fatalf("authority identity or revision changed: %#v", document)
				}
				preserve := kind == "directory" && sameHash
				if document.Plugins[0].Enabled != preserve || (len(document.Plugins[0].Granted) > 0) != preserve {
					t.Fatalf("authority tightening: %#v", document)
				}
				after, err := os.ReadFile(filepath.Join(root, plugins.ScriptSettingsFile))
				if err != nil || !bytes.Equal(after, settings) {
					t.Fatal("import changed settings or epoch")
				}
				after, err = os.ReadFile(filepath.Join(root, plugins.ScriptDataDirectory, "synthetic.bin"))
				if err != nil || string(after) != "synthetic-storage" {
					t.Fatal("import changed storage")
				}
				if _, err := os.Stat(filepath.Join(old, "old.txt")); !os.IsNotExist(err) {
					t.Fatal("whole-pack replacement retained old file")
				}
			})
		}
	}
}

func TestScriptImportReplacementFailureDoesNotRestoreAuthority(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("目录写权限在 Unix 上验收")
	}
	source, _ := scriptImportSource(t)
	state := t.TempDir()
	root := filepath.Join(state, "plugins")
	old := filepath.Join(root, "script", "synthetic", "old.txt")
	writeScriptTestFile(t, old, []byte("synthetic-old"))
	writeGrantDocument(t, root, 7, []any{scriptGrantRow("synthetic", true, "persist_data")})
	parent := filepath.Dir(filepath.Dir(old))
	if err := os.Chmod(parent, 0500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(parent, 0700) })
	probe := filepath.Join(parent, "synthetic-probe")
	if file, err := os.Create(probe); err == nil {
		file.Close()
		_ = os.Remove(probe)
		t.Skip("当前用户仍可写只读目录")
	}
	validator := &scriptImportValidator{scriptGrantValidatorFunc: func([]byte, []string, []string, uint32) (string, error) { return "", nil }}
	raw := callScriptImport(t, state, source, true, validator, &pluginsRemoveRustRecorder{})
	if !bytes.Contains(raw, []byte(`"error":"plugin_storage"`)) {
		t.Fatalf("replacement failure: %s", raw)
	}
	document := plugins.ReadScriptGrants(root)
	if len(document.Plugins) != 1 || document.Plugins[0].Enabled || len(document.Plugins[0].Granted) != 0 {
		t.Fatalf("failed replacement restored authority: %#v", document)
	}
	if data, err := os.ReadFile(old); err != nil || string(data) != "synthetic-old" {
		t.Fatal("failed replacement lost old pack")
	}
}
