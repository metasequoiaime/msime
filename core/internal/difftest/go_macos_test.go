//go:build bridge && darwin

package difftest

import (
	"strings"
	"testing"
)

// macosDiffRecorded are the macos.* methods core/svc's macos_settings area serves that the darwin corpus calls (testdata/difftest/p2/darwin/macos.methods.json).
var macosDiffRecorded = []string{
	"macos.application_info",
	"macos.application_names",
	"macos.enabled_input_modes",
	"macos.open_directory",
	"macos.open_input_source_settings",
	"macos.shuangpin_keymap_legacy",
}

// macosDiffUnrecorded are the area's methods no session calls: they take no params they could refuse, so any call reads the user's defaults or opens System Settings, and p2corpus does not record them (core/internal/difftest/p2corpus/family_macos.go:5). They are forced to go as well, so the describe session shows their Go descriptions are the Rust ones.
var macosDiffUnrecorded = []string{
	"macos.on_device_translation_languages",
	"macos.open_translation_language_settings",
}

// macosDiffDescribeSession is the session that calls only dispatch.describe, whose answer lists every method with the description the router takes from the Go core for a method routed go.
const macosDiffDescribeSession = "fuzz.describe."

// TestRustVsGoMacos replays every darwin session that calls a macos.* method, and the describe session, with crates/host-bridge on one side and cmd/msime-core-bridge on the other with the eight macos.* methods forced to go, and expects no difference.
func TestRustVsGoMacos(t *testing.T) {
	sessions := RequireSessions(t, macosDiffRecorded...)
	described := 0
	for _, s := range RequireSessions(t, "dispatch.describe") {
		if strings.HasPrefix(s.Name, macosDiffDescribeSession) {
			sessions = append(sessions, s)
			described++
		}
	}
	if described == 0 {
		t.Fatalf("no %s* session is recorded on darwin", macosDiffDescribeSession)
	}
	rust := rustBridge(t)
	methods := append(append([]string{}, macosDiffRecorded...), macosDiffUnrecorded...)
	GoRouteReplay(t, rust, GoRouted(buildCoreBridge(t, rust), methods...), sessions)
}
