//go:build linux && !android

package svc

import (
	"io"
	"os"
	"unicode/utf8"

	"msime/core/hostsurface"
	"msime/core/platform/linux"
)

// settingsCapabilitiesStatusReadLimit is READ_LIMIT of candidate_panel_status_document (settings.rs:153).
const settingsCapabilitiesStatusReadLimit = 4096

// settingsCapabilitiesReadText is std::fs::read_to_string(path).ok(): the file as text, false when it cannot be read or is not UTF-8.
func settingsCapabilitiesReadText(path string) (string, bool) {
	data, err := os.ReadFile(path)
	if err != nil || !utf8.Valid(data) {
		return "", false
	}
	return string(data), true
}

// settingsCapabilitiesStatusDocument is candidate_panel_status_document (settings.rs:150-169): the candidate panel report the running Linux host wrote under XDG_RUNTIME_DIR, when that is a regular file (not followed when it is a symbolic link), its first 4096 bytes as text; false while no host has written one.
func settingsCapabilitiesStatusDocument(getenv func(string) string) (string, bool) {
	path, ok := hostsurface.CandidatePanelStatusFile(getenv("XDG_RUNTIME_DIR"))
	if !ok {
		return "", false
	}
	if info, err := os.Lstat(path); err != nil || !info.Mode().IsRegular() {
		return "", false
	}
	file, err := os.Open(path)
	if err != nil {
		return "", false
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, settingsCapabilitiesStatusReadLimit))
	if err != nil || !utf8.Valid(data) {
		return "", false
	}
	return string(data), true
}

// settingsCapabilitiesEnvText is std::env::var(key).ok(): unset or not UTF-8 is none, which the hostsurface parsers take as the empty string.
func settingsCapabilitiesEnvText(getenv func(string) string, key string) string {
	value := getenv(key)
	if !utf8.ValidString(value) {
		return ""
	}
	return value
}

// settingsCapabilitiesFillRuntime fills what the running Linux desktop can tell, as the Tauri command fills it in: the distribution from os-release (os_version, settings.rs:132-140), the candidate panel limit from the host's report (candidate_panel_limit, :171-174), and apply_linux_environment (:197-226): the native canvas, the kernel release, the desktop session, the input method framework, the device model and whether spd-say can read aloud. The report is read once where settings-host reads it twice.
func settingsCapabilitiesFillRuntime(c *hostsurface.HostCapabilities, getenv func(string) string) {
	release, ok := settingsCapabilitiesReadText("/etc/os-release")
	if !ok {
		release, ok = settingsCapabilitiesReadText("/usr/lib/os-release")
	}
	if ok {
		if name, named := hostsurface.OSReleaseName(release); named {
			c.OSVersion = &name
		}
	}
	status, hasStatus := settingsCapabilitiesStatusDocument(getenv)
	if hasStatus {
		if limit, limited := hostsurface.CandidatePanelLimitFromHostStatus(status); limited {
			c.CandidatePanelLimit = &limit
		}
		if hostsurface.LinuxNativeCanvasRenderer(status) {
			c.ApplyLinuxNativeCanvas()
		}
	}
	optional := func(value string, ok bool) *string {
		if !ok {
			return nil
		}
		return &value
	}
	kernel, _ := settingsCapabilitiesReadText("/proc/sys/kernel/osrelease")
	c.KernelVersion = optional(hostsurface.KernelRelease(kernel))
	c.DesktopSession = optional(hostsurface.DesktopSession(settingsCapabilitiesEnvText(getenv, "XDG_CURRENT_DESKTOP"), settingsCapabilitiesEnvText(getenv, "XDG_SESSION_TYPE")))
	c.InputMethodFramework = nil
	if hasStatus {
		c.InputMethodFramework = optional(hostsurface.InputMethodFrameworkFromHostStatus(status))
	}
	vendor, _ := settingsCapabilitiesReadText("/sys/class/dmi/id/sys_vendor")
	product, _ := settingsCapabilitiesReadText("/sys/class/dmi/id/product_name")
	c.DeviceModel = optional(hostsurface.DeviceModel(vendor, product))
	_, c.ReadAloud = linux.ReadAloudProgramOnPath(getenv("PATH"))
}
