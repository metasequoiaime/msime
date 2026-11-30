package svc

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"msime/core/account"
	"msime/core/plugins"
)

func communityScriptFixture(t *testing.T, validator plugins.ScriptModuleValidator) (string, plugins.PackedPlugin) {
	t.Helper()
	if !plugins.Script.Supported() {
		t.Skip("此平台没有脚本插件")
	}
	module, err := os.ReadFile(filepath.Join("..", "..", "crates", "engine-capi", "tests", "fixtures", "script-validation-trap-init.wasm"))
	if err != nil {
		t.Fatal(err)
	}
	state := t.TempDir()
	grantSetFixture(t, state, "synthetic", "[]", module)
	packed, err := (plugins.Reader{ScriptValidator: validator}).PackCommunity(filepath.Join(state, "plugins"), plugins.Script, "synthetic")
	if err != nil {
		t.Fatal(err)
	}
	return state, packed
}

func exerciseCommunityScriptRoundTrip(t *testing.T, validator plugins.ScriptModuleValidator) {
	t.Helper()
	state, packed := communityScriptFixture(t, validator)
	id := "d0000000-0000-4000-8000-000000000001"
	var publishes, downloads atomic.Int32
	network := pluginInstallTestNetwork(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+strings.Repeat("a", 64) {
			t.Error("script request lost synthetic account")
		}
		switch r.URL.Path {
		case "/v1/community/plugins":
			publishes.Add(1)
			var request account.CommunityPluginPublishRequest
			if r.Method != "POST" || json.NewDecoder(r.Body).Decode(&request) != nil || request.ID != id || request.Kind != plugins.Script || request.PluginID != "synthetic" || request.Version != "1" {
				t.Error("script publication metadata changed")
			}
			archive, err := base64.StdEncoding.Strict().DecodeString(request.Archive)
			if err != nil || !bytes.Equal(archive, packed.Archive) {
				t.Error("script publication archive changed")
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"id": id, "kind": "script", "plugin_id": "synthetic", "name": "合成发布", "description": "", "author": "Synthetic", "version": "1", "license": "MIT", "size": len(packed.Archive), "sha256": packed.SHA256, "downloads": 0, "rating_count": 0, "rating_average": 0, "owned": true, "my_rating": 0, "created_at": "2026-11-22T00:00:00Z", "moderation": "pending", "permissions": []string{}})
		case "/v1/community/plugins/" + id + "/download":
			downloads.Add(1)
			if r.Method != "POST" {
				t.Error("script download method changed")
			}
			_ = json.NewEncoder(w).Encode(plugins.CommunityDownload{ID: id, Kind: plugins.Script, PluginID: "synthetic", Version: "1", Size: uint64(len(packed.Archive)), SHA256: packed.SHA256, Archive: base64.StdEncoding.EncodeToString(packed.Archive)})
		default:
			t.Errorf("unexpected script target: %s", r.URL.Path)
			w.WriteHeader(404)
		}
	})
	directory := t.TempDir()
	root := filepath.Join(state, "plugins")
	before := writeGrantDocument(t, root, 7, []any{scriptGrantRow("synthetic", true, "persist_data")})
	publish := map[string]any{"operation": "plugin_publish", "kind": "script", "plugin_id": "synthetic", "id": id, "name": "合成发布", "description": ""}
	guest := communityPluginCall(t, &Deps{Network: network, ScriptModuleValidator: validator, Rust: skinResourcesRustMustNotRun{}}, directory, state, publish)
	if string(guest) != string(Err("community_unauthorized", nil)) || publishes.Load() != 0 || downloads.Load() != 0 {
		t.Fatalf("guest script publication: %s", guest)
	}
	seedPluginInstallAccount(t, directory)
	response := communityPluginCall(t, &Deps{Network: network, ScriptModuleValidator: validator, Rust: skinResourcesRustMustNotRun{}}, directory, state, publish)
	if !bytes.Contains(response, []byte(`"ok":true`)) || publishes.Load() != 1 || downloads.Load() != 0 {
		t.Fatalf("script publication: %s publishes=%d", response, publishes.Load())
	}
	after, err := os.ReadFile(filepath.Join(root, plugins.ScriptGrantsFile))
	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("publication changed local authority")
	}
	target := t.TempDir()
	targetRoot := filepath.Join(target, "plugins")
	writeScriptTestFile(t, filepath.Join(targetRoot, "script", "synthetic", "old.txt"), []byte("synthetic-old"))
	writeGrantDocument(t, targetRoot, 7, []any{scriptGrantRow("synthetic", true, "persist_data")})
	writeScriptTestFile(t, filepath.Join(targetRoot, plugins.ScriptDataDirectory, "synthetic.bin"), []byte("synthetic-storage"))
	install := map[string]any{"operation": "plugin_install", "kind": "script", "plugin_id": "synthetic", "id": id}
	response = communityPluginCall(t, &Deps{Network: network, ScriptModuleValidator: validator, Rust: skinResourcesRustMustNotRun{}}, directory, target, install)
	if !bytes.Contains(response, []byte(`"ok":true`)) || publishes.Load() != 1 || downloads.Load() != 1 {
		t.Fatalf("script download: %s downloads=%d", response, downloads.Load())
	}
	installed, err := (plugins.Reader{ScriptValidator: validator}).ReadDirectory(filepath.Join(targetRoot, "script", "synthetic"))
	if err != nil || installed.ID != "synthetic" {
		t.Fatalf("installed script: %#v %v", installed, err)
	}
	document := plugins.ReadScriptGrants(targetRoot)
	if len(document.Plugins) != 1 || document.Plugins[0].Enabled || len(document.Plugins[0].Granted) != 0 {
		t.Fatalf("script install revived old permissions: %#v", document)
	}
	if data, err := os.ReadFile(filepath.Join(targetRoot, plugins.ScriptDataDirectory, "synthetic.bin")); err != nil || string(data) != "synthetic-storage" {
		t.Fatal("community replacement changed old storage")
	}
	if _, err := os.Lstat(filepath.Join(targetRoot, "script", "synthetic", "old.txt")); !os.IsNotExist(err) {
		t.Fatal("community replacement retained old file")
	}
}

func TestCommunityScriptPublishAndInstallUseGoWithoutReplayingRust(t *testing.T) {
	validate := scriptGrantValidatorFunc(func([]byte, []string, []string, uint32) (string, error) { return "", nil })
	exerciseCommunityScriptRoundTrip(t, validate)
}

func TestCommunityScriptRejectionUsesOriginalUnsupportedCode(t *testing.T) {
	validate := scriptGrantValidatorFunc(func([]byte, []string, []string, uint32) (string, error) { return "", nil })
	state, _ := communityScriptFixture(t, validate)
	var calls atomic.Int32
	network := pluginInstallTestNetwork(t, func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error":"invalid_kind"}`))
	})
	directory := t.TempDir()
	seedPluginInstallAccount(t, directory)
	action := map[string]any{"operation": "plugin_publish", "kind": "script", "plugin_id": "synthetic", "id": "d0000000-0000-4000-8000-000000000001", "name": "合成发布", "description": ""}
	response := communityPluginCall(t, &Deps{Network: network, ScriptModuleValidator: validate, Rust: skinResourcesRustMustNotRun{}}, directory, state, action)
	if string(response) != string(Err("plugin_community_script_unsupported", nil)) || calls.Load() != 1 {
		t.Fatalf("script server rejection: %s calls=%d", response, calls.Load())
	}
	action["name"] = " invalid"
	response = communityPluginCall(t, &Deps{Network: network, ScriptModuleValidator: validate, Rust: skinResourcesRustMustNotRun{}}, directory, state, action)
	if string(response) != string(Err("plugin_community_script_unsupported", nil)) || calls.Load() != 1 {
		t.Fatalf("local script publication rejection: %s calls=%d", response, calls.Load())
	}
}
