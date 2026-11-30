//go:build bridge

package difftest

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"msime/core/base/sjson"
	"msime/core/wire"
)

// 两个方法只在 B 进程走 Go；A 仍是独立的真实 Rust bridge。
func TestRustVsGoShuangpin(t *testing.T) {
	methods := []string{"settings.validate_shuangpin_custom_profile", "settings.builtin_shuangpin_table"}
	sessions := RequireSessions(t, methods...)
	rust := rustBridge(t)
	goBridge := buildCoreBridge(t, rust)
	routed := GoRouted(goBridge, methods...)
	GoRouteReplay(t, rust, routed, sessions)
	t.Run("large-typed-profile", func(t *testing.T) { shuangpinDiffLargeProfile(t, rust, routed) })
}

// 原设置方法不把类型合法的表当保存后的偏好预校验，也不继承旧 G8 传输层的 1MiB 限制；测试输出只报告大小，避免大数据淹没诊断。
func shuangpinDiffLargeProfile(t *testing.T, a, b Backend) {
	t.Helper()
	root := t.TempDir()
	for _, name := range []string{"home", "tmp"} {
		if err := os.Mkdir(filepath.Join(root, name), 0700); err != nil {
			t.Fatal(err)
		}
	}
	start := func(backend Backend) *proc {
		env := append([]string{}, backend.Env...)
		env = append(env, "HOME="+filepath.Join(root, "home"), "TMPDIR="+filepath.Join(root, "tmp"))
		process, err := startProc(backend, IsolatedEnv(os.Environ(), env...), root)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if err := process.Close(); err != nil {
				t.Errorf("large-profile backend exit: %v; stderr %s", err, process.stderr.String())
			}
		})
		return process
	}
	left, right := start(a), start(b)
	t.Run("enum-null", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		params := []byte(`{"name":null}`)
		first, err := left.Call(ctx, "settings.builtin_shuangpin_table", params)
		if err != nil {
			t.Fatal(err)
		}
		second, err := right.Call(ctx, "settings.builtin_shuangpin_table", params)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(first, second) || !bytes.Contains(first, []byte("expected value at line 1 column 9")) {
			t.Fatalf("enum null: A %s B %s", first, second)
		}
	})
	for _, test := range []struct{ name, key string }{{"ascii", strings.Repeat("a", (1<<20)+1)}, {"escaped-html", strings.Repeat("<", 192<<10)}} {
		t.Run(test.name, func(t *testing.T) {
			params, err := sjson.Marshal(map[string]any{"profile": map[string]any{"initials": map[string]string{"zh": test.key}}})
			if err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()
			first, err := left.Call(ctx, "settings.validate_shuangpin_custom_profile", params)
			if err != nil {
				t.Fatal(err)
			}
			second, err := right.Call(ctx, "settings.validate_shuangpin_custom_profile", params)
			if err != nil {
				t.Fatal(err)
			}
			envelope, err := wire.ParseEnvelope(first)
			if err != nil || !envelope.OK {
				t.Fatalf("Rust rejected typed profile: bytes=%d, parse=%v", len(first), err)
			}
			var problem struct {
				Kind string `json:"kind"`
				Part string `json:"part"`
				Unit string `json:"unit"`
				Key  string `json:"key"`
			}
			if err := sjson.Unmarshal(envelope.Value, &problem); err != nil || problem.Kind != "invalid_key" || problem.Part != "initials" || problem.Unit != "zh" || problem.Key != test.key {
				t.Fatalf("Rust problem: kind=%q part=%q unit=%q key-bytes=%d, parse=%v", problem.Kind, problem.Part, problem.Unit, len(problem.Key), err)
			}
			if !bytes.Equal(first, second) {
				other, parseErr := wire.ParseEnvelope(second)
				t.Fatalf("large-profile difference: request-bytes=%d A-response-bytes=%d B-response-bytes=%d B-ok=%t B-error=%v parse=%v", len(params), len(first), len(second), other.OK, other.Err, parseErr)
			}
		})
	}
}
