//go:build unix

package difftest

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestReplayEnvSyntheticShimCannotShadowDirectTool(t *testing.T) {
	root := t.TempDir()
	home := filepath.Join(root, "original-home")
	shims := filepath.Join(home, ".local", "share", "mise", "shims")
	direct := filepath.Join(root, "installs", "python", "synthetic", "bin")
	fixture := filepath.Join(root, "fixture")
	for directory, marker := range map[string]string{shims: "host-shim", direct: "direct-tool", fixture: "fixture-tool"} {
		if err := os.MkdirAll(directory, 0o700); err != nil {
			t.Fatal(err)
		}
		// 合成 shim 只输出标记并退出，绝不调用 Mise 或重新启动自身。
		if err := os.WriteFile(filepath.Join(directory, "python3"), []byte("#!/bin/sh\nprintf '%s\\n' '"+marker+"'\n"), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	base := []string{"HOME=" + home, "PATH=" + shims + string(os.PathListSeparator) + direct}
	for _, c := range []struct {
		name string
		set  []string
		want string
	}{
		{"inherited", nil, "direct-tool\n"},
		{"fixture_override", []string{"PATH=" + fixture}, "fixture-tool\n"},
	} {
		t.Run(c.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			cmd := exec.CommandContext(ctx, "/bin/sh", "-c", "exec python3")
			cmd.Env = IsolatedEnv(base, append([]string{"HOME=" + filepath.Join(root, "sandbox")}, c.set...)...)
			got, err := cmd.CombinedOutput()
			if err != nil {
				t.Fatalf("合成工具执行失败: %v, %q", err, got)
			}
			if string(got) != c.want {
				t.Errorf("实际执行 %q，期望 %q", got, c.want)
			}
		})
	}
}

func TestReplayEnvRecognizesShimDirectoryAliases(t *testing.T) {
	root := t.TempDir()
	shims := filepath.Join(root, "real-shims")
	alias := filepath.Join(root, "alias")
	if err := os.Mkdir(shims, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(shims, alias); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ configured, inherited string }{{shims, alias}, {alias, shims}, {shims, shims + string(os.PathSeparator) + "."}} {
		base := []string{"MISE_SHIMS_DIR=" + c.configured, "PATH=" + strings.Join([]string{c.inherited, root}, string(os.PathListSeparator))}
		if got := replayEnvValue(IsolatedEnv(base), "PATH"); got != root {
			t.Errorf("别名路径未移除: %q，期望 %q", got, root)
		}
	}
}
