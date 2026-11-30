//go:build !darwin && !(linux && !android)

package svc

import "msime/core/hostsurface"

// settingsCapabilitiesFillRuntime fills nothing: outside macOS and Linux settings-host reports no OS release (os_version, settings.rs:142-148), no candidate panel limit (:176-179) and no Linux environment (:228-229).
func settingsCapabilitiesFillRuntime(*hostsurface.HostCapabilities, func(string) string) {}
