//go:build linux && !android

package svc

import (
	"msime/core/desktopmonitor"
	"time"
)

func desktopMonitorNativeSources(_ bool, _ *Deps) desktopMonitorSources {
	return desktopMonitorSources{interval: desktopmonitor.PollInterval, wait: func(stop <-chan struct{}, path string, interval time.Duration) {
		desktopmonitor.WaitForFilesystemChange(stop, path, interval)
	}}
}
