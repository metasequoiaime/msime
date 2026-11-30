//go:build darwin

package svc

import (
	"os"
	"unicode/utf8"

	"msime/core/hostsurface"
)

// settingsCapabilitiesSystemVersion is the file macOS keeps its release in (settings.rs:125-130).
const settingsCapabilitiesSystemVersion = "/System/Library/CoreServices/SystemVersion.plist"

// settingsCapabilitiesFillRuntime fills what the running macOS process finds out: the OS release from SystemVersion.plist (os_version, settings.rs:125-130). macOS reports no candidate panel limit and has no Linux environment (settings.rs:176-179, :228-229).
func settingsCapabilitiesFillRuntime(c *hostsurface.HostCapabilities, _ func(string) string) {
	data, err := os.ReadFile(settingsCapabilitiesSystemVersion)
	// read_to_string fails on bytes that are not UTF-8.
	if err != nil || !utf8.Valid(data) {
		return
	}
	if version, ok := settingsCapabilitiesProductVersion(string(data)); ok {
		c.OSVersion = &version
	}
}
