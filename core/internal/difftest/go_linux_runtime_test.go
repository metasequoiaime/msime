//go:build bridge && linux && !android

package difftest

import "testing"

// Linux 发布钩子必须同时保持响应、回滚和 runtime-options.json 的字节兼容。
func TestRustVsGoLinuxRuntime(t *testing.T) {
	GoRouteRustVsGo(t, "save_preferences", "restore_default_preferences", "import_settings", "recover_preferences", "repair_preferences", "settings.save_preferences")
}
