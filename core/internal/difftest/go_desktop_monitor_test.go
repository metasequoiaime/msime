//go:build bridge

package difftest

import "testing"

// TestRustVsGoDesktopMonitor 比较监视器的启停响应、历史文件和只含目录的变化事件。
func TestRustVsGoDesktopMonitor(t *testing.T) {
	GoRouteRustVsGo(t, "desktop.monitor_start", "desktop.monitor_stop")
}
