package svc

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"msime/core/netx"
	"msime/core/plugins"
)

func pluginDownloadFixture(t *testing.T, kind plugins.Kind) plugins.CommunityDownload {
	t.Helper()
	state := communityPluginFixture(t, kind)
	pack, err := plugins.PackCommunity(filepath.Join(state, "plugins"), kind, "synthetic")
	if err != nil {
		t.Fatal(err)
	}
	return plugins.CommunityDownload{ID: "d0000000-0000-4000-8000-000000000001", Kind: kind, PluginID: "synthetic", Version: "1", Size: uint64(len(pack.Archive)), SHA256: pack.SHA256, Archive: base64.StdEncoding.EncodeToString(pack.Archive)}
}

func TestCommunityPluginInstallEightKindsUsesGoAndReplacesWholePack(t *testing.T) {
	for _, kind := range []plugins.Kind{plugins.Sound, plugins.Music, plugins.CommandTable, plugins.Effect, plugins.PhraseTable, plugins.Helpcode, plugins.Wordbook, plugins.SymbolSet} {
		root := filepath.Join(t.TempDir(), "plugins")
		old := filepath.Join(root, string(kind), "synthetic")
		if err := os.MkdirAll(old, 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(old, "old.txt"), []byte("synthetic old"), 0600); err != nil {
			t.Fatal(err)
		}
		download := pluginDownloadFixture(t, kind)
		value, err := communityInstallPluginDownload(context.Background(), root, &download, kind, "synthetic", plugins.Reader{})
		if err != nil || value == nil {
			t.Fatalf("%s: %v", kind, err)
		}
		if _, err := os.Stat(filepath.Join(old, "old.txt")); !errors.Is(err, os.ErrNotExist) {
			t.Fatal("old files retained")
		}
		pack, err := plugins.ReadDirectory(old)
		if err != nil || pack.ID != "synthetic" || pack.Kind != kind {
			t.Fatalf("installed: %#v %v", pack, err)
		}
	}
}

func TestCommunityPluginInstallRejectsBeforeChangingOldPackage(t *testing.T) {
	for _, tc := range []struct {
		name, code string
		edit       func(*plugins.CommunityDownload)
	}{
		{"kind", "plugin_community_mismatch", func(d *plugins.CommunityDownload) { d.Kind = plugins.Sound }},
		{"id", "plugin_community_mismatch", func(d *plugins.CommunityDownload) { d.PluginID = "other" }},
		{"version", "plugin_community_mismatch", func(d *plugins.CommunityDownload) { d.Version = "2" }},
		{"size", "plugin_community_checksum", func(d *plugins.CommunityDownload) { d.Size++ }},
		{"digest", "plugin_community_checksum", func(d *plugins.CommunityDownload) { d.SHA256 = strings.Repeat("a", 64) }},
		{"base64", "plugin_community_checksum", func(d *plugins.CommunityDownload) { d.Archive = "?" }},
		{"linebreak", "plugin_community_checksum", func(d *plugins.CommunityDownload) { d.Archive += "\n" }},
		{"too large", "plugin_community_too_large", func(d *plugins.CommunityDownload) { d.Size = plugins.MaxCommunityArchiveBytes + 1 }},
		{"not zip", "plugin_archive", func(d *plugins.CommunityDownload) {
			data := []byte("synthetic not ZIP")
			digest := sha256.Sum256(data)
			d.Size = uint64(len(data))
			d.SHA256 = hex.EncodeToString(digest[:])
			d.Archive = base64.StdEncoding.EncodeToString(data)
		}},
	} {
		state := communityPluginFixture(t, plugins.Effect)
		root := filepath.Join(state, "plugins")
		manifest := filepath.Join(root, "effect", "synthetic", "plugin.toml")
		before, err := os.ReadFile(manifest)
		if err != nil {
			t.Fatal(err)
		}
		download := pluginDownloadFixture(t, plugins.Effect)
		tc.edit(&download)
		_, err = communityInstallPluginDownload(context.Background(), root, &download, plugins.Effect, "synthetic", plugins.Reader{})
		var failure *plugins.Error
		if !errors.As(err, &failure) || failure.Code != tc.code {
			t.Fatalf("%s: %v", tc.name, err)
		}
		after, err := os.ReadFile(manifest)
		if err != nil || !bytes.Equal(before, after) {
			t.Fatalf("%s changed old package", tc.name)
		}
	}
}

func TestCommunityPluginInstallRequiresStateAndLoginAndKeepsScriptsBeforeEffects(t *testing.T) {
	network := netx.NewService(netx.Options{})
	defer network.Close()
	action := map[string]any{"operation": "plugin_install", "kind": "effect", "id": "d0000000-0000-4000-8000-000000000001", "plugin_id": "synthetic"}
	if response := communityPluginCall(t, &Deps{Network: network, Rust: skinResourcesRustMustNotRun{}}, t.TempDir(), "", action); string(response) != string(Err("community_invalid", nil)) {
		t.Fatalf("missing state: %s", response)
	}
	if response := communityPluginCall(t, &Deps{Network: network, Rust: skinResourcesRustMustNotRun{}}, t.TempDir(), t.TempDir(), action); string(response) != string(Err("community_unauthorized", nil)) {
		t.Fatalf("guest: %s", response)
	}
	if plugins.Script.Supported() {
		action["kind"] = "script"
		recorder := &pluginsRemoveRustRecorder{}
		directory := filepath.Join(t.TempDir(), "account")
		response := communityPluginCall(t, &Deps{Rust: recorder}, directory, t.TempDir(), action)
		if recorder.called || string(response) != string(Err("engine_unavailable", nil)) {
			t.Fatalf("script boundary: %s", response)
		}
		if _, err := os.Stat(directory); !os.IsNotExist(err) {
			t.Fatal("script fallback adopted account")
		}
	}
}

func TestCommunityPluginScriptArchiveWithoutValidatorDoesNotUseRust(t *testing.T) {
	if !plugins.Script.Supported() {
		t.Skip("此平台没有脚本插件")
	}
	validator := scriptGrantValidatorFunc(func([]byte, []string, []string, uint32) (string, error) { return "", nil })
	state, packed := communityScriptFixture(t, validator)
	archive := packed.Archive
	digest := sha256.Sum256(archive)
	download := plugins.CommunityDownload{
		ID: "d0000000-0000-4000-8000-000000000001", Kind: plugins.Script, PluginID: "synthetic", Version: "1",
		Size: uint64(len(archive)), SHA256: hex.EncodeToString(digest[:]), Archive: base64.StdEncoding.EncodeToString(archive),
	}
	_, err := communityInstallPluginDownload(context.Background(), filepath.Join(state, "plugins"), &download, plugins.Script, "synthetic", plugins.Reader{})
	var failure *plugins.Error
	if !errors.As(err, &failure) || failure.Code != "engine_unavailable" {
		t.Fatalf("missing script validator: %v", err)
	}
}
