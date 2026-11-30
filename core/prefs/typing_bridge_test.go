//go:build bridge

package prefs_test

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/go-json-experiment/json/jsontext"

	"msime/core/base/sjson"
	"msime/core/internal/difftest"
	"msime/core/prefs"
)

// 六份历史 JSON 只作为当前平台上的读入语料；文件名不表示对应旧平台宿主经过验证。
func TestTypingFieldsMatchRust(t *testing.T) {
	difftest.RequireSessions(t, "load_preferences")
	bridge := os.Getenv("MSIME_HOST_BRIDGE")
	if bridge == "" || !filepath.IsAbs(bridge) {
		t.Fatal("MSIME_HOST_BRIDGE 必须是同源 dispatch-test bridge 的绝对路径")
	}
	root := t.TempDir()
	for _, name := range []string{"home", "tmp", "config", "cache", "data", "state"} {
		if err := os.Mkdir(filepath.Join(root, name), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	env := difftest.IsolatedEnv(os.Environ(), "HOME="+filepath.Join(root, "home"), "TMPDIR="+filepath.Join(root, "tmp"), "XDG_CONFIG_HOME="+filepath.Join(root, "config"), "XDG_CACHE_HOME="+filepath.Join(root, "cache"), "XDG_DATA_HOME="+filepath.Join(root, "data"), "XDG_STATE_HOME="+filepath.Join(root, "state"))
	client, err := difftest.StartClient(difftest.Backend{Path: bridge}, env, root)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := client.Close(); err != nil {
			t.Errorf("Rust bridge 退出失败: %v; %s", err, client.Stderr())
		}
	})
	platform := runtime.GOOS
	if platform == "darwin" {
		platform = "macos"
	}
	doc := typingTestContract(t)
	checked := 0
	for _, release := range []string{"android-v0.6.0", "harmony-v0.3.0-beta", "ios-v0.52.0", "linux-v0.14.0", "macos-v0.55.0", "windows7-v0.3.0"} {
		t.Run(release, func(t *testing.T) {
			fixture, err := os.ReadFile(filepath.Join(typingTestRoot(t), "crates", "client-core", "tests", "fixtures", "released-preferences", release+".json"))
			if err != nil {
				t.Fatal(err)
			}
			goDir, rustDir := filepath.Join(t.TempDir(), "go"), filepath.Join(t.TempDir(), "rust")
			for _, dir := range []string{goDir, rustDir} {
				if err := os.Mkdir(dir, 0o700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(dir, "preferences.json"), fixture, 0o600); err != nil {
					t.Fatal(err)
				}
			}
			loaded, err := prefs.NewPreferencesStore(goDir).Load()
			if err != nil {
				t.Fatal(err)
			}
			projected, err := loaded.Preferences.TypingProjection()
			if err != nil {
				t.Fatal(err)
			}
			// dispatch/table.rs:164 的 Buf/Text 参数是目录字符串本身。
			params, err := sjson.Marshal(rustDir)
			if err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			raw, err := client.Call(ctx, "load_preferences", params)
			if err != nil {
				t.Fatal(err)
			}
			var answer struct {
				OK    bool `json:"ok"`
				Value struct {
					Preferences map[string]jsontext.Value `json:"preferences"`
				} `json:"value"`
			}
			if err := sjson.Unmarshal(raw, &answer); err != nil || !answer.OK || answer.Value.Preferences == nil {
				t.Fatalf("Rust load 未返回偏好: %v; %s", err, raw)
			}
			encoded, err := sjson.Marshal(loaded.Preferences)
			if err != nil {
				t.Fatal(err)
			}
			var goWire map[string]jsontext.Value
			if err := sjson.Unmarshal(encoded, &goWire); err != nil {
				t.Fatal(err)
			}
			for _, field := range doc.Fields {
				want, present := answer.Value.Preferences[field.Key]
				_, goPresent := goWire[field.Key]
				if present != goPresent {
					t.Errorf("%s 的响应省略规则不同: Rust=%v Go=%v", field.Key, present, goPresent)
				}
				if !present {
					// Rust 的 Serialize 只省略已知零值/默认值；用独立契约补齐语义，不能从 Go 投影复制期望。
					want = typingTestDefault(field, "full", platform)
				}
				// opaque 和 typed 都先按原始 JSON 值比较，不把 Rust opaque 解码成 Go 业务类型后再往返。
				if !bytes.Equal(typingTestJSON(t, projected[field.Key]), typingTestJSON(t, want)) {
					t.Errorf("%s 投影不同: Go=%s Rust=%s", field.Key, projected[field.Key], want)
				}
				checked++
			}
			for _, dir := range []string{goDir, rustDir} {
				after, err := os.ReadFile(filepath.Join(dir, "preferences.json"))
				if err != nil || !bytes.Equal(after, fixture) {
					t.Error("只读 load 改变了历史文档")
				}
			}
		})
	}
	t.Logf("released_documents=6 typing_fields=%d projected_values_compared=%d", len(doc.Fields), checked)
}
