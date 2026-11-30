//go:build windows

package svc

import (
	"msime/core/desktopmonitor"
	win "msime/core/platform/windows"
	"time"
)

func desktopMonitorNativeSources(_ bool, d *Deps) desktopMonitorSources {
	return desktopMonitorSources{interval: desktopmonitor.PollInterval, wait: func(stop <-chan struct{}, _ string, interval time.Duration) {
		win.WaitForClipboardHistoryChange(interval)
	}}
}
