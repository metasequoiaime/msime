package svc

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"msime/core/base/sjson"
	"msime/core/skin/editor"
	"msime/core/wire"
)

func TestCommunityPackPreviewUsesLocalGoValidation(t *testing.T) {
	c := wire.New(wire.Options{})
	defer c.Close()
	deps := &Deps{Rust: skinResourcesRustMustNotRun{}}
	rustRouteBoundariesRegister(c, deps)
	candidateSkinEditorRegister(c, deps)
	req := candidateEditorRequest(t)
	req.Operation = "create"
	if raw := callCandidateEditor(t, c, req); !strings.HasPrefix(string(raw), `{"ok":true,`) {
		t.Fatalf("create = %s", raw)
	}
	action := map[string]any{"operation": "candidate_skin_pack_preview", "skin_id": req.PackageID}
	params := map[string]any{"directory": filepath.Join(t.TempDir(), "uncreated-account"), "skins_directory": *req.Directory, "action": action}
	call := func() []byte {
		t.Helper()
		body, err := sjson.Marshal(params)
		if err != nil {
			t.Fatal(err)
		}
		raw, err := c.Call(context.Background(), "community", body)
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}

	if raw := call(); string(raw) != `{"error":"candidate_skin_license_required","ok":false}` {
		t.Fatalf("public package without an assets license = %s", raw)
	}
	action["visibility"] = "private"
	var response struct {
		OK    bool               `json:"ok"`
		Value editor.PackPreview `json:"value"`
	}
	if raw := call(); json.Unmarshal(raw, &response) != nil || !response.OK || response.Value.SuggestedName != "Synthetic" ||
		response.Value.FileCount != 1 || response.Value.Size != 70 || response.Value.License.Assets != nil {
		t.Fatalf("private package = %s", raw)
	}
	if _, err := os.Stat(params["directory"].(string)); !os.IsNotExist(err) {
		t.Fatalf("preview wrote account storage: %v", err)
	}

	manifestPath := filepath.Join(*req.Directory, req.PackageID, "skin.toml")
	withoutPreview := strings.ReplaceAll(req.Manifest, "preview = 'assets/preview.png'\n", "")
	if err := os.WriteFile(manifestPath, []byte(withoutPreview), 0o600); err != nil {
		t.Fatal(err)
	}
	if raw := call(); string(raw) != `{"error":"candidate_skin_preview_required","ok":false}` {
		t.Fatalf("missing preview = %s", raw)
	}
	action["visibility"] = "future"
	if raw := call(); string(raw) != `{"error":"community_invalid","ok":false}` {
		t.Fatalf("invalid visibility = %s", raw)
	}
}

func TestCommunitySessionStorePackPreviewUsesLocalGoValidation(t *testing.T) {
	c := wire.New(wire.Options{})
	defer c.Close()
	deps := &Deps{Rust: skinResourcesRustMustNotRun{}}
	rustRouteBoundariesRegister(c, deps)
	candidateSkinEditorRegister(c, deps)
	req := candidateEditorRequest(t)
	req.Operation = "create"
	if raw := callCandidateEditor(t, c, req); !strings.HasPrefix(string(raw), `{"ok":true,`) {
		t.Fatalf("create = %s", raw)
	}
	body, err := sjson.Marshal(map[string]any{
		"session_store":   uint64(7),
		"skins_directory": *req.Directory,
		"action":          map[string]any{"operation": "candidate_skin_pack_preview", "skin_id": req.PackageID, "visibility": "private"},
	})
	if err != nil {
		t.Fatal(err)
	}
	raw, err := c.Call(context.Background(), "community", body)
	if err != nil {
		t.Fatal(err)
	}
	var response struct {
		OK    bool               `json:"ok"`
		Value editor.PackPreview `json:"value"`
	}
	if json.Unmarshal(raw, &response) != nil || !response.OK || response.Value.SuggestedName != "Synthetic" {
		t.Fatalf("session-store preview = %s", raw)
	}
}

func TestCommunitySkinRepairsKeepExistingFilesAndManifest(t *testing.T) {
	c := wire.New(wire.Options{})
	defer c.Close()
	rustRouteBoundariesRegister(c, &Deps{Rust: skinResourcesRustMustNotRun{}})
	req := candidateEditorRequest(t)
	root := *req.Directory
	installed := filepath.Join(root, req.PackageID)
	if err := os.Mkdir(installed, 0o700); err != nil {
		t.Fatal(err)
	}
	original := strings.ReplaceAll(req.Manifest, "preview = 'assets/preview.png'\n", "")
	original += "\n[license] # 保留注释\ncode = 'MIT'\n"
	manifest := filepath.Join(installed, "skin.toml")
	if err := os.WriteFile(manifest, []byte(original), 0o600); err != nil {
		t.Fatal(err)
	}
	existing := filepath.Join(installed, "preview.png")
	if err := os.WriteFile(existing, []byte("synthetic collision"), 0o600); err != nil {
		t.Fatal(err)
	}
	call := func(operation, key, value string) []byte {
		t.Helper()
		action := map[string]string{"operation": operation, "skin_id": req.PackageID, key: value}
		body, err := sjson.Marshal(map[string]any{"directory": root, "skins_directory": root, "action": action})
		if err != nil {
			t.Fatal(err)
		}
		raw, err := c.Call(context.Background(), "community", body)
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}

	if raw := call("candidate_skin_add_preview", "image", "invalid base64"); string(raw) != `{"error":"community_invalid","ok":false}` {
		t.Fatalf("invalid preview = %s", raw)
	}
	if raw := call("candidate_skin_add_preview", "image", candidateEditorPNG); !strings.Contains(string(raw), `"preview":"preview-2.png"`) {
		t.Fatalf("add preview = %s", raw)
	}
	if data, err := os.ReadFile(existing); err != nil || string(data) != "synthetic collision" {
		t.Fatalf("existing image replaced: %v", err)
	}
	if raw := call("candidate_skin_add_license", "assets", "  CC-BY-4.0  "); !strings.Contains(string(raw), `"assets":"CC-BY-4.0"`) {
		t.Fatalf("add license = %s", raw)
	}
	want := "preview = \"preview-2.png\"\n" + strings.Replace(original, "[license] # 保留注释\n", "[license] # 保留注释\nassets = \"CC-BY-4.0\"\n", 1)
	if data, err := os.ReadFile(manifest); err != nil || string(data) != want {
		t.Fatalf("manifest content changed beyond adding the requested keys: %v", err)
	}
	for _, operation := range []struct{ name, key, value string }{
		{"candidate_skin_add_preview", "image", candidateEditorPNG}, {"candidate_skin_add_license", "assets", "MIT"},
	} {
		if raw := call(operation.name, operation.key, operation.value); string(raw) != `{"error":"candidate_skin_package","ok":false}` {
			t.Fatalf("%s replaced an existing field: %s", operation.name, raw)
		}
	}
}
