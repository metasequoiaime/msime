//go:build bridge

package difftest

import "testing"

// TestRustVsGoSettingsMisc 强制四个设置方法走 Go，重放本平台所有涉及它们的会话并比较响应、事件和持久化状态。
func TestRustVsGoSettingsMisc(t *testing.T) {
	GoRouteRustVsGo(t,
		"settings.restored_draft",
		"settings.read_skin_stylesheet",
		"settings.export_personal_vocabulary",
		"settings.oobe_status",
	)
}
