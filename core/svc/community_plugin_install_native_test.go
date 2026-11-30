//go:build bridge

package svc

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"msime/core/plugins"
)

type pluginArchiveNativeCaller struct {
	t      *testing.T
	calls  int
	states []string
	last   []byte
}

func (c *pluginArchiveNativeCaller) Call(_ context.Context, method string, request []byte) ([]byte, error) {
	c.t.Helper()
	if method != "plugins" {
		c.t.Fatalf("post-download native call replayed %s", method)
	}
	var value map[string]any
	if err := json.Unmarshal(request, &value); err != nil {
		c.t.Fatal(err)
	}
	if value["action"].(map[string]any)["operation"] != "import" {
		c.t.Fatal("native boundary was not local import")
	}
	c.states = append(c.states, value["state_root"].(string))
	c.calls++
	result, err := json.Marshal(nativePluginResponses(c.t, []map[string]any{value})[0])
	c.last = result
	return result, err
}

func TestCommunityPluginNativeArchiveValidatesEightKindsWithoutNetwork(t *testing.T) {
	for _, kind := range []plugins.Kind{plugins.Sound, plugins.Music, plugins.CommandTable, plugins.Effect, plugins.PhraseTable, plugins.Helpcode, plugins.Wordbook, plugins.SymbolSet} {
		download := pluginDownloadFixture(t, kind)
		archive, err := base64.StdEncoding.DecodeString(download.Archive)
		if err != nil {
			t.Fatal(err)
		}
		caller := &pluginArchiveNativeCaller{t: t}
		pack, err := communityValidateNativePluginArchive(context.Background(), caller, archive, &download, plugins.Reader{})
		if err != nil || caller.calls != 1 {
			t.Fatalf("%s native validation: %v", kind, err)
		}
		goPack, err := plugins.ReadArchiveBytes(archive)
		if err != nil || !reflect.DeepEqual(goPack.Summary, pack.Summary) || !reflect.DeepEqual(goPack.Files, pack.Files) {
			t.Fatalf("%s changed native archive snapshot: %v", kind, err)
		}
		for _, state := range caller.states {
			if _, err := os.Stat(state); !os.IsNotExist(err) {
				t.Fatal("native validation directory retained")
			}
		}
	}
}

func TestCommunityPluginInstallNativeBoundaryDoesNotDownloadAgain(t *testing.T) {
	download := pluginDownloadFixture(t, plugins.Effect)
	state := communityPluginFixture(t, plugins.Effect)
	manifest, err := os.ReadFile(filepath.Join(state, "plugins", "effect", "synthetic", "plugin.toml"))
	if err != nil {
		t.Fatal(err)
	}
	var archive bytes.Buffer
	writer := zip.NewWriter(&archive)
	member, err := writer.Create(`wrapper\plugin.toml`)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := member.Write(manifest); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	data := archive.Bytes()
	digest := sha256.Sum256(data)
	download.Archive = base64.StdEncoding.EncodeToString(data)
	download.Size = uint64(len(data))
	download.SHA256 = hex.EncodeToString(digest[:])
	caller := &pluginArchiveNativeCaller{t: t}
	response, downloads, _ := pluginInstallHTTPCall(t, download, caller)
	if downloads != 1 || caller.calls != 1 || strings.Contains(string(response), "community_unavailable") || strings.Contains(string(response), "host_unavailable") {
		t.Fatalf("native archive replay: %s downloads=%d native=%d", response, downloads, caller.calls)
	}
	var actual, expected any
	if json.Unmarshal(response, &actual) != nil || json.Unmarshal(caller.last, &expected) != nil || !reflect.DeepEqual(actual, expected) {
		t.Fatalf("native archive response changed: Go=%s Rust=%s", response, caller.last)
	}
	for _, state := range caller.states {
		if _, err := os.Stat(state); !os.IsNotExist(err) {
			t.Fatal("native fallback retained temporary state")
		}
	}
}
