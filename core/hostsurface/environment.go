package hostsurface

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// The system information the host fills into HostCapabilities at runtime for the About page (host_surface/environment.rs): distribution, kernel, desktop session, input method framework and device model. This file only parses and cleans; reading files and environment variables is the host's job. The text is copied verbatim into public issue reports by users, so only short text without control characters is accepted; anything else is not reported rather than reported as a guess. None of it holds an account, typed text or a path.
//
// Rust takes &str, which is always valid UTF-8, and its hosts read these files with read_to_string, which fails on invalid UTF-8 so nothing is reported. A Go string may hold invalid UTF-8; every parser here reports nothing for it, which is what the Rust host ends up doing.

// MaxLabelChars is the length limit of one label in characters (environment.rs:5-6). Distribution names and device models are far shorter; longer text is not one of them.
const MaxLabelChars = 80

// hostsurfaceCleanLabel is clean_label (environment.rs:8-14): trimmed, non-empty, at most MaxLabelChars characters and no control character. strings.TrimSpace trims the same set as Rust's str::trim, the Unicode White_Space property.
func hostsurfaceCleanLabel(raw string) (string, bool) {
	if !utf8.ValidString(raw) {
		return "", false
	}
	value := strings.TrimSpace(raw)
	if value == "" || utf8.RuneCountInString(value) > MaxLabelChars || strings.IndexFunc(value, unicode.IsControl) >= 0 {
		return "", false
	}
	return value, true
}

// hostsurfaceCleanToken is clean_token (environment.rs:16-21): a short identifier of visible ASCII only (the kernel release, XDG_SESSION_TYPE, XDG_CURRENT_DESKTOP), at most 64 bytes after trimming.
func hostsurfaceCleanToken(raw string) (string, bool) {
	if !utf8.ValidString(raw) {
		return "", false
	}
	value := strings.TrimSpace(raw)
	if value == "" || len(value) > 64 {
		return "", false
	}
	for i := 0; i < len(value); i++ {
		if value[i] < 0x21 || value[i] > 0x7e {
			return "", false
		}
	}
	return value, true
}

// hostsurfaceOSReleaseValue is os_release_value (environment.rs:23-44): a value may be enclosed in double or single quotes, and inside double quotes a backslash escapes the next character (os-release(5)); a trailing lone backslash is dropped.
func hostsurfaceOSReleaseValue(raw string) string {
	raw = strings.TrimSpace(raw)
	quoted := func(quote byte) bool { return len(raw) >= 2 && raw[0] == quote && raw[len(raw)-1] == quote }
	if quoted('\'') {
		return raw[1 : len(raw)-1]
	}
	if !quoted('"') {
		return raw
	}
	var value strings.Builder
	escaped := false
	for _, character := range raw[1 : len(raw)-1] {
		if escaped {
			value.WriteRune(character)
			escaped = false
		} else if character == '\\' {
			escaped = true
		} else {
			value.WriteRune(character)
		}
	}
	return value.String()
}

// OSReleaseName is os_release_name (environment.rs:46-68): the distribution /etc/os-release (or /usr/lib/os-release) describes, PRETTY_NAME when present, otherwise NAME followed by VERSION. A later line for the same key replaces the earlier one even when its value does not clean, as in Rust.
func OSReleaseName(document string) (string, bool) {
	if !utf8.ValidString(document) {
		return "", false
	}
	type slot struct {
		value string
		ok    bool
	}
	var prettyName, name, version slot
	// Rust iterates str::lines, which also drops a \r before each \n; the line is trimmed before use, so splitting on \n alone gives the same keys and values.
	for _, line := range strings.Split(document, "\n") {
		key, value, found := strings.Cut(strings.TrimSpace(line), "=")
		if !found {
			continue
		}
		var target *slot
		switch key {
		case "PRETTY_NAME":
			target = &prettyName
		case "NAME":
			target = &name
		case "VERSION":
			target = &version
		default:
			continue
		}
		target.value, target.ok = hostsurfaceCleanLabel(hostsurfaceOSReleaseValue(value))
	}
	if prettyName.ok {
		return prettyName.value, true
	}
	if name.ok && version.ok {
		return hostsurfaceCleanLabel(name.value + " " + version.value)
	}
	return name.value, name.ok
}

// KernelRelease is kernel_release (environment.rs:70-73): the content of /proc/sys/kernel/osrelease (7.0.0-38-generic) as one printable token.
func KernelRelease(raw string) (string, bool) {
	return hostsurfaceCleanToken(raw)
}

// DesktopSession is desktop_session (environment.rs:75-90): XDG_CURRENT_DESKTOP and XDG_SESSION_TYPE written as "ubuntu:GNOME (wayland)". Only the one that is a clean token is reported when the other is not; neither gives ok false. An unset variable is passed as the empty string, which never cleans, exactly like Rust's None.
func DesktopSession(currentDesktop, sessionType string) (string, bool) {
	desktop, hasDesktop := hostsurfaceCleanToken(currentDesktop)
	session, hasSession := hostsurfaceCleanToken(sessionType)
	switch {
	case hasDesktop && hasSession:
		return desktop + " (" + session + ")", true
	case hasDesktop:
		return desktop, true
	case hasSession:
		return session, true
	}
	return "", false
}

// InputMethodFrameworkFromHostStatus is input_method_framework_from_host_status (environment.rs:92-100): the input method framework the running Linux host wrote into its candidate panel status file ({"host": "ibus" | "fcitx5", ...}, see CandidatePanelStatusFile), IBus or Fcitx5. It says which framework MSIME actually runs on, more reliably than guessing from GTK_IM_MODULE; an unknown name is not reported.
func InputMethodFrameworkFromHostStatus(document string) (string, bool) {
	value, ok := hostsurfaceStatusMember(document, "host")
	if !ok {
		return "", false
	}
	switch value {
	case "ibus":
		return "IBus", true
	case "fcitx5":
		return "Fcitx5", true
	}
	return "", false
}

// DeviceModel is device_model (environment.rs:102-111): the DMI vendor (/sys/class/dmi/id/sys_vendor) and product name (product_name); a product name that already starts with the vendor does not repeat it. An unread file is passed as the empty string, which never cleans, exactly like Rust's None.
func DeviceModel(vendor, product string) (string, bool) {
	cleanVendor, hasVendor := hostsurfaceCleanLabel(vendor)
	cleanProduct, hasProduct := hostsurfaceCleanLabel(product)
	switch {
	case hasVendor && hasProduct && strings.HasPrefix(cleanProduct, cleanVendor):
		return cleanProduct, true
	case hasVendor && hasProduct:
		return hostsurfaceCleanLabel(cleanVendor + " " + cleanProduct)
	case hasProduct:
		return cleanProduct, true
	case hasVendor:
		return cleanVendor, true
	}
	return "", false
}
