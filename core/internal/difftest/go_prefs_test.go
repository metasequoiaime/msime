//go:build bridge

package difftest

import (
	"runtime"
	"testing"
)

// TestRustVsGoPrefs 比较偏好读写、恢复、设置文档和快捷键方法的响应及落盘结果；Linux 的设置保存及运行时选项发布由 P2-44 验证。
func TestRustVsGoPrefs(t *testing.T) {
	methods := []string{
		"load_preferences", "try_load_preferences", "save_preferences", "default_preferences",
		"restore_default_preferences", "recover_preferences", "repair_preferences",
		"text_trackpad_options", "touch_quick_symbols", "check_toggle_hotkey", "toggle_hotkey_chords",
		"export_settings", "import_settings",
	}
	if runtime.GOOS != "linux" {
		methods = append(methods, "settings.save_preferences")
	}
	GoRouteRustVsGo(t, methods...)
}
