package svc

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/color"
	"image/gif"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"msime/core/base/sjson"
	"msime/core/skin/editor"
	"msime/core/wire"
)

const candidateSkinEditorTestManifest = "schema_version = 1\nid = 'synthetic'\nname = 'Synthetic'\nversion = '1.0'\nbase = 'night'\npreview = 'assets/preview.png'\n[supports]\nlayouts = ['vertical']\nthemes = ['light']\n[candidate_window]\nmin_width_dip = 10\n"

// 1×1 的合成 PNG，沿用 Rust 编辑器测试的夹具。
const candidateEditorPNG = "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR4nGNgYGBgAAAABQABpfZFQAAAAABJRU5ErkJggg=="

func TestCandidateSkinEditorNeedsNativeDoesNotUseRust(t *testing.T) {
	response := candidateSkinEditorError(editor.ErrNeedsNative)
	if string(response) != `{"error":"engine_unavailable","ok":false}` {
		t.Fatalf("response=%s", response)
	}
}

func callCandidateEditor(t *testing.T, core *wire.Core, request candidateSkinEditorRequest) []byte {
	t.Helper()
	body, err := sjson.Marshal(request)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := core.Call(context.Background(), "candidate_skin_editor", body)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func candidateEditorRequest(t *testing.T) candidateSkinEditorRequest {
	t.Helper()
	directory := t.TempDir()
	return candidateSkinEditorRequest{
		Operation: "check", Directory: &directory, PackageID: "synthetic",
		Manifest: candidateSkinEditorTestManifest,
		Files:    map[string]string{"assets/preview.png": candidateEditorPNG},
	}
}

func TestCandidateSkinEditorStaticDraftUsesGo(t *testing.T) {
	c := wire.New(wire.Options{})
	defer c.Close()
	candidateSkinEditorRegister(c, &Deps{})
	req := candidateEditorRequest(t)
	raw := callCandidateEditor(t, c, req)
	var response struct {
		OK    bool `json:"ok"`
		Value struct {
			Preview string `json:"preview"`
		} `json:"value"`
	}
	if err := json.Unmarshal(raw, &response); err != nil || !response.OK || response.Value.Preview != "assets/preview.png" {
		t.Fatalf("check response = %s, err=%v", raw, err)
	}
	if _, err := os.Stat(filepath.Join(*req.Directory, req.PackageID)); !os.IsNotExist(err) {
		t.Fatalf("check wrote the package: %v", err)
	}
	req.Operation = "create"
	if raw := callCandidateEditor(t, c, req); string(raw) != `{"ok":true,"value":{"id":"synthetic","replaced":false}}` {
		t.Fatalf("create response = %s", raw)
	}
	if _, err := os.Stat(filepath.Join(*req.Directory, req.PackageID, "assets", "preview.png")); err != nil {
		t.Fatalf("create did not install the preview: %v", err)
	}
	req.Manifest = strings.Replace(req.Manifest, "'Synthetic'", "'Replacement'", 1)
	if raw := callCandidateEditor(t, c, req); string(raw) != `{"error":"candidate_skin_exists","ok":false}` {
		t.Fatalf("create without replace = %s", raw)
	}
	req.Replace = true
	if raw := callCandidateEditor(t, c, req); string(raw) != `{"ok":true,"value":{"id":"synthetic","replaced":true}}` {
		t.Fatalf("replace response = %s", raw)
	}
	manifest, err := os.ReadFile(filepath.Join(*req.Directory, req.PackageID, "skin.toml"))
	if string(manifest) != req.Manifest || err != nil {
		t.Fatalf("replace did not install the new manifest: %v", err)
	}
}

func TestCandidateSkinEditorValidatesManifestAndPackage(t *testing.T) {
	c := wire.New(wire.Options{})
	defer c.Close()
	candidateSkinEditorRegister(c, &Deps{})
	req := candidateEditorRequest(t)
	req.Manifest = strings.Replace(req.Manifest, "min_width_dip = 10", "min_width_dip = 5000", 1)
	for _, operation := range []string{"check", "create"} {
		req.Operation = operation
		if raw := callCandidateEditor(t, c, req); string(raw) != `{"detail":"invalid min_width_dip","error":"candidate_skin_package","ok":false}` {
			t.Fatalf("%s with invalid layout = %s", operation, raw)
		}
	}
	req.Manifest = candidateSkinEditorTestManifest
	delete(req.Files, "assets/preview.png")
	if raw := callCandidateEditor(t, c, req); string(raw) != `{"error":"candidate_skin_file_path","ok":false}` {
		t.Fatalf("create without images = %s", raw)
	}
	req.Operation = "check"
	req.Manifest = strings.Replace(req.Manifest, "preview = 'assets/preview.png'\n", "", 1)
	if raw := callCandidateEditor(t, c, req); !strings.HasPrefix(string(raw), `{"ok":true,`) {
		t.Fatalf("check without preview = %s", raw)
	}
	req.Manifest = candidateSkinEditorTestManifest
	req.Files["assets/preview.png"] = candidateEditorPNG[:len(candidateEditorPNG)-8]
	if raw := callCandidateEditor(t, c, req); string(raw) != `{"error":"candidate_skin_image_invalid","ok":false}` {
		t.Fatalf("check with truncated image = %s", raw)
	}
	req.Files["assets/preview.png"] = candidateEditorPNG
	req.Files["extra.png"] = candidateEditorPNG
	req.Operation = "create"
	if raw := callCandidateEditor(t, c, req); string(raw) != `{"error":"candidate_skin_package","ok":false}` {
		t.Fatalf("create with unreferenced image = %s", raw)
	}
	req.Files["../outside.png"] = candidateEditorPNG
	if raw := callCandidateEditor(t, c, req); string(raw) != `{"error":"candidate_skin_file_path","ok":false}` {
		t.Fatalf("create with unsafe resource path = %s", raw)
	}
	if _, err := os.Stat(filepath.Join(*req.Directory, req.PackageID)); !os.IsNotExist(err) {
		t.Fatalf("failed create wrote the package: %v", err)
	}
}

func TestCandidateSkinEditorConcurrentCreateDoesNotReplace(t *testing.T) {
	c := wire.New(wire.Options{})
	defer c.Close()
	candidateSkinEditorRegister(c, &Deps{})
	req := candidateEditorRequest(t)
	req.Operation = "create"
	body, err := sjson.Marshal(req)
	if err != nil {
		t.Fatal(err)
	}
	var workers sync.WaitGroup
	results := make(chan string, 2)
	for range cap(results) {
		workers.Go(func() {
			raw, err := c.Call(context.Background(), "candidate_skin_editor", body)
			if err != nil {
				t.Error(err)
			}
			results <- string(raw)
		})
	}
	workers.Wait()
	close(results)
	counts := map[string]int{}
	for raw := range results {
		counts[raw]++
	}
	if counts[`{"ok":true,"value":{"id":"synthetic","replaced":false}}`] != 1 ||
		counts[`{"error":"candidate_skin_exists","ok":false}`] != 1 {
		t.Fatalf("concurrent create responses = %v", counts)
	}
}

func TestCandidateSkinEditorAnimatedDraftUsesGo(t *testing.T) {
	c := wire.New(wire.Options{})
	defer c.Close()
	candidateSkinEditorRegister(c, &Deps{})
	req := candidateEditorRequest(t)
	req.Operation = "create"
	req.Manifest += "[candidate_window.background]\nimage = 'assets/background.gif'\n"
	frame := image.NewPaletted(image.Rect(0, 0, 1, 1), color.Palette{color.Black, color.White})
	motion := gif.GIF{Image: []*image.Paletted{frame, frame}, Delay: []int{5, 5}}
	var encoded bytes.Buffer
	if err := gif.EncodeAll(&encoded, &motion); err != nil {
		t.Fatal(err)
	}
	data := encoded.Bytes()
	req.Files["assets/background.gif"] = base64.StdEncoding.EncodeToString(data[:len(data)-1])
	if raw := callCandidateEditor(t, c, req); string(raw) != `{"error":"candidate_skin_image_invalid","ok":false}` {
		t.Fatalf("create with truncated animation = %s", raw)
	}
	req.Files["assets/background.gif"] = base64.StdEncoding.EncodeToString(data)
	if raw := callCandidateEditor(t, c, req); string(raw) != `{"ok":true,"value":{"id":"synthetic","replaced":false}}` {
		t.Fatalf("create with valid animation = %s", raw)
	}
}
