package hostsurface

import (
	"strings"
	"testing"
)

// hostsurfaceExpect fails unless got, ok is want (ok false when want is empty).
func hostsurfaceExpect(t *testing.T, what, got string, ok bool, want string) {
	t.Helper()
	if want == "" {
		if ok {
			t.Fatalf("%s: got %q, want nothing", what, got)
		}
		return
	}
	if !ok || got != want {
		t.Fatalf("%s: got %q, %v; want %q", what, got, ok, want)
	}
}

// environment.rs:116-124
func TestHostsurfaceOSReleasePrefersThePrettyName(t *testing.T) {
	got, ok := OSReleaseName("NAME=\"Ubuntu\"\nVERSION=\"26.04.1 LTS (Synthetic)\"\nID=ubuntu\nPRETTY_NAME=\"Ubuntu 26.04.1 LTS\"\n")
	hostsurfaceExpect(t, "pretty name", got, ok, "Ubuntu 26.04.1 LTS")
}

// environment.rs:126-136
func TestHostsurfaceOSReleaseFallsBackToNameAndVersion(t *testing.T) {
	got, ok := OSReleaseName("NAME=Fedora\nVERSION='45 (Workstation)'\n")
	hostsurfaceExpect(t, "name and version", got, ok, "Fedora 45 (Workstation)")
	got, ok = OSReleaseName("NAME=\"Arch Linux\"\n")
	hostsurfaceExpect(t, "name only", got, ok, "Arch Linux")
	// CRLF lines and indentation read the same, as the line is trimmed.
	got, ok = OSReleaseName("  NAME=Fedora\r\nVERSION=45\r\n")
	hostsurfaceExpect(t, "crlf", got, ok, "Fedora 45")
}

// environment.rs:138-144
func TestHostsurfaceOSReleaseUnescapesDoubleQuotedValues(t *testing.T) {
	got, ok := OSReleaseName("PRETTY_NAME=\"Synthetic \\\"Edge\\\" 1.0\"\n")
	hostsurfaceExpect(t, "escaped quotes", got, ok, "Synthetic \"Edge\" 1.0")
	// Any escaped character stands for itself and a trailing lone backslash is dropped.
	got, ok = OSReleaseName("PRETTY_NAME=\"a\\$b\\\\c\\\"\n")
	hostsurfaceExpect(t, "escapes", got, ok, "a$b\\c")
	// Single quotes take the content verbatim.
	got, ok = OSReleaseName("PRETTY_NAME='a\\b'\n")
	hostsurfaceExpect(t, "single quotes", got, ok, "a\\b")
}

// environment.rs:146-154
func TestHostsurfaceOSReleaseReportsNothingItCannotVouchFor(t *testing.T) {
	for _, document := range []string{
		"",
		"ID=ubuntu\n",
		"PRETTY_NAME=\"\"\n",
		"PRETTY_NAME=\"" + strings.Repeat("x", MaxLabelChars+1) + "\"\n",
		"PRETTY_NAME=\"a\u0007b\"\n",
		"PRETTY_NAME=\"\xff\"\n",
	} {
		got, ok := OSReleaseName(document)
		hostsurfaceExpect(t, document, got, ok, "")
	}
	// The limit counts characters, not bytes.
	got, ok := OSReleaseName("PRETTY_NAME=\"" + strings.Repeat("水", MaxLabelChars) + "\"\n")
	hostsurfaceExpect(t, "80 characters", got, ok, strings.Repeat("水", MaxLabelChars))
	// A later empty PRETTY_NAME replaces an earlier one, and NAME with VERSION is used instead.
	got, ok = OSReleaseName("PRETTY_NAME=First\nNAME=Name\nVERSION=1\nPRETTY_NAME=\n")
	hostsurfaceExpect(t, "replaced pretty name", got, ok, "Name 1")
}

// environment.rs:156-164
func TestHostsurfaceKernelReleaseIsOnePrintableToken(t *testing.T) {
	got, ok := KernelRelease("7.0.0-38-generic\n")
	hostsurfaceExpect(t, "kernel", got, ok, "7.0.0-38-generic")
	for _, raw := range []string{"", "7.0 generic", strings.Repeat("7", 65), "7.0é"} {
		got, ok := KernelRelease(raw)
		hostsurfaceExpect(t, raw, got, ok, "")
	}
}

// environment.rs:166-175
func TestHostsurfaceDesktopSessionJoinsTheDesktopAndTheSessionType(t *testing.T) {
	for _, tc := range []struct{ desktop, session, want string }{
		{"ubuntu:GNOME", "wayland", "ubuntu:GNOME (wayland)"},
		{"KDE", "", "KDE"},
		{"", "x11", "x11"},
		{"", "tty session", ""},
		{"", "", ""},
	} {
		got, ok := DesktopSession(tc.desktop, tc.session)
		hostsurfaceExpect(t, tc.desktop+"|"+tc.session, got, ok, tc.want)
	}
}

// environment.rs:177-197
func TestHostsurfaceFrameworkComesFromTheRunningHostStatus(t *testing.T) {
	for _, tc := range []struct{ document, want string }{
		{`{"host":"ibus","limit":"gnome_shell"}`, "IBus"},
		{`{"host":"fcitx5","limit":null}`, "Fcitx5"},
		{`{"host":"other"}`, ""},
		{`{"host":7}`, ""},
		{`{"limit":null}`, ""},
		{"not json", ""},
	} {
		got, ok := InputMethodFrameworkFromHostStatus(tc.document)
		hostsurfaceExpect(t, tc.document, got, ok, tc.want)
	}
}

// environment.rs:199-218
func TestHostsurfaceDeviceModelNamesTheVendorOnce(t *testing.T) {
	for _, tc := range []struct{ vendor, product, want string }{
		{"SyntheticVendor", "Model 14", "SyntheticVendor Model 14"},
		{"SyntheticVendor", "SyntheticVendor Model 14\n", "SyntheticVendor Model 14"},
		{"", "Model 14", "Model 14"},
		{"SyntheticVendor", "", "SyntheticVendor"},
		{"", "", ""},
		// Vendor and product each fit, but together they exceed the limit, so nothing is reported.
		{strings.Repeat("v", 40), strings.Repeat("p", 40), ""},
	} {
		got, ok := DeviceModel(tc.vendor, tc.product)
		hostsurfaceExpect(t, tc.vendor+"|"+tc.product, got, ok, tc.want)
	}
}
