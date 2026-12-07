package svc

import (
	"bytes"
	"context"
	"encoding/base64"
	"image"
	"image/jpeg"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"msime/core/base/sjson"
	"msime/core/netx"
)

func TestCommunityCandidateSkinNativeImageFailureDoesNotUseRust(t *testing.T) {
	root := t.TempDir()
	manifest := strings.Replace(candidateSkinEditorTestManifest, "preview = 'assets/preview.png'\n", "", 1)
	if err := os.Mkdir(filepath.Join(root, "synthetic"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "synthetic", "skin.toml"), []byte(manifest), 0o600); err != nil {
		t.Fatal(err)
	}

	data := unsupportedCandidateJPEG(t)
	params, err := sjson.Marshal(map[string]any{
		"directory":       root,
		"skins_directory": root,
		"action": map[string]any{
			"operation": "candidate_skin_add_preview",
			"skin_id":   "synthetic",
			"image":     base64.StdEncoding.EncodeToString(data),
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	fake := &communityEngineFake{answer: []byte(`{"ok":true,"value":{"from":"rust"}}`)}
	raw := communityCall(&Request{Ctx: context.Background(), Method: "community", Params: params}, &Deps{CommunityEngine: fake})
	if string(raw) != `{"error":"engine_unavailable","ok":false}` || fake.calls != 0 {
		t.Fatalf("native candidate skin failure = %s, Rust calls=%d", raw, fake.calls)
	}
}

func TestCommunityRemoteCandidateSkinNativeFailureDoesNotUseRust(t *testing.T) {
	root := t.TempDir()
	packageRoot := filepath.Join(root, "synthetic")
	if err := os.Mkdir(packageRoot, 0o700); err != nil {
		t.Fatal(err)
	}
	manifest := strings.Replace(candidateSkinEditorTestManifest, "assets/preview.png", "preview.jpg", 1)
	if err := os.WriteFile(filepath.Join(packageRoot, "skin.toml"), []byte(manifest), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(packageRoot, "preview.jpg"), unsupportedCandidateJPEG(t), 0o600); err != nil {
		t.Fatal(err)
	}

	network := netx.NewService(netx.Options{})
	defer network.Close()
	rust := &pluginsRemoveRustRecorder{}
	params, err := sjson.Marshal(map[string]any{
		"directory":       t.TempDir(),
		"skins_directory": root,
		"action": map[string]any{
			"operation":   "candidate_skin_publish",
			"skin_id":     "synthetic",
			"id":          "123e4567-e89b-12d3-a456-426614174000",
			"name":        "Synthetic",
			"description": "",
			"visibility":  "private",
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	raw := communityCall(&Request{Ctx: context.Background(), Method: "community", Params: params}, &Deps{Network: network, Rust: rust})
	if string(raw) != `{"error":"engine_unavailable","ok":false}` || rust.called {
		t.Fatalf("remote native candidate skin failure = %s, Rust called=%t", raw, rust.called)
	}
}

func unsupportedCandidateJPEG(t *testing.T) []byte {
	t.Helper()
	var encoded bytes.Buffer
	if err := jpeg.Encode(&encoded, image.NewGray(image.Rect(0, 0, 1, 1)), nil); err != nil {
		t.Fatal(err)
	}
	data := encoded.Bytes()
	for index := 2; index+9 < len(data); index++ {
		if data[index] == 0xff && (data[index+1] == 0xc0 || data[index+1] == 0xc1 || data[index+1] == 0xc2) {
			// Go 的 JPEG 解码器不支持 12 位精度，模拟仍需原生解码器的素材。
			data[index+4] = 12
			return data
		}
	}
	t.Fatal("JPEG fixture has no SOF marker")
	return nil
}
