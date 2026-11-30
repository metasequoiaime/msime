//go:build !darwin && !windows && (!linux || android)

package svc

import "msime/core/desktopmonitor"

func desktopMonitorNativeSources(_ bool, _ *Deps) desktopMonitorSources {
	return desktopMonitorSources{interval: desktopmonitor.PollInterval, wait: desktopMonitorTimerWait}
}
