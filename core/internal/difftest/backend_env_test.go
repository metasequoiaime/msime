package difftest

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestReplayEnvRemovesInheritedMiseShims(t *testing.T) {
	root := t.TempDir()
	home := filepath.Join(root, "original-home")
	for _, c := range []struct {
		name string
		env  string
		dir  string
	}{
		{"home", "", filepath.Join(home, ".local", "share", "mise", "shims")},
		{"xdg", "XDG_DATA_HOME=" + filepath.Join(root, "xdg-data"), filepath.Join(root, "xdg-data", "mise", "shims")},
		{"local_app_data", "LOCALAPPDATA=" + filepath.Join(root, "app-data"), filepath.Join(root, "app-data", "mise", "shims")},
		{"mise_data", "MISE_DATA_DIR=" + filepath.Join(root, "mise-data"), filepath.Join(root, "mise-data", "shims")},
		{"mise_shims", "MISE_SHIMS_DIR=" + filepath.Join(root, "custom-shims"), filepath.Join(root, "custom-shims")},
		{"tilde_shims", "MISE_SHIMS_DIR=~/custom-shims", filepath.Join(home, "custom-shims")},
		{"system_data", "MISE_SYSTEM_DATA_DIR=" + filepath.Join(root, "system-data"), filepath.Join(root, "system-data", "shims")},
		{"system_shims", "MISE_SYSTEM_SHIMS_DIR=" + filepath.Join(root, "system-shims"), filepath.Join(root, "system-shims")},
	} {
		t.Run(c.name, func(t *testing.T) {
			direct := filepath.Join(root, "mise-data", "installs", "python", "synthetic", "bin")
			ordinary := filepath.Join(root, "ordinary", "shims")
			neighbor := c.dir + "-other"
			path := strings.Join([]string{direct, c.dir, ordinary, neighbor, "", direct}, string(os.PathListSeparator))
			want := strings.Join([]string{direct, ordinary, neighbor, "", direct}, string(os.PathListSeparator))
			base := []string{"HOME=" + home, "PATH=" + path}
			if c.env != "" {
				base = append(base, c.env)
			}
			before := append([]string(nil), base...)
			got := IsolatedEnv(base, "HOME="+filepath.Join(root, "sandbox"))
			if path := replayEnvValue(got, "PATH"); path != want {
				t.Errorf("继承 PATH=%q，期望 %q", path, want)
			}
			if !reflect.DeepEqual(base, before) {
				t.Error("修改了调用方的环境切片")
			}
		})
	}
	t.Run("profile_fallback", func(t *testing.T) {
		path := filepath.Join(home, ".local", "share", "mise", "shims")
		if got := replayEnvValue(IsolatedEnv([]string{"USERPROFILE=" + home, "PATH=" + path}), "PATH"); got != "" {
			t.Errorf("USERPROFILE 的 shim 未移除: %q", got)
		}
	})
}

func TestReplayEnvKeepsExplicitPathAndUnrelatedMiseDirectories(t *testing.T) {
	root := t.TempDir()
	path := strings.Join([]string{filepath.Join(root, "cache", "shims"), filepath.Join(root, "config", "shims"), filepath.Join(root, "state", "shims")}, string(os.PathListSeparator))
	base := []string{"HOME=" + root, "PATH=" + path, "MISE_CACHE_DIR=" + filepath.Join(root, "cache"), "MISE_CONFIG_DIR=" + filepath.Join(root, "config"), "MISE_STATE_DIR=" + filepath.Join(root, "state")}
	if got := replayEnvValue(IsolatedEnv(base), "PATH"); got != path {
		t.Errorf("非 shim 目录被移除: %q，期望 %q", got, path)
	}
	// set 是调用方主动提供的 fixture 环境，只处理继承值，不能重写显式 PATH。
	fixture := filepath.Join(root, ".local", "share", "mise", "shims")
	if got := replayEnvValue(IsolatedEnv(base, "PATH="+fixture), "PATH"); got != fixture {
		t.Errorf("显式 PATH 被重写: %q，期望 %q", got, fixture)
	}
}

func replayEnvValue(env []string, key string) string {
	var value string
	for _, kv := range env {
		if k, v, ok := strings.Cut(kv, "="); ok && k == key {
			value = v
		}
	}
	return value
}
