//go:build bridge

package difftest

import (
	"slices"
	"strings"
	"testing"
)

// settingsDiffMethods are the methods core/svc's settings_capabilities, settings_paths, support and desktop_voice areas serve (core/svc/settings_capabilities.go, settings_paths.go, support.go, desktop_voice.go). The hostopts family of the P2 corpus (p2corpus/family_hostopts.go) calls the three settings host ones over each kind of HostOptions document, the pure family (p2corpus/family_pure.go) calls support.app_info. settings.host_paths answers with the resolver the platform area installs (macos_settings on darwin, linux_shell on Linux), which the router serves from the same Go core.
var settingsDiffMethods = []string{
	"settings.host_capabilities",
	"settings.host_paths",
	"support.app_info",
	"desktop.voice_model_root",
}

// settingsDiffDescribeSession is the session that calls only dispatch.describe, whose answer lists every method with the description the router takes from the Go core for a method routed go.
const settingsDiffDescribeSession = "fuzz.describe."

// TestRustVsGoSettings replays every session recorded on this platform that calls one of settingsDiffMethods, and the describe session, with crates/host-bridge on one side and cmd/msime-core-bridge on the other with those methods forced to go, and expects no difference.
func TestRustVsGoSettings(t *testing.T) {
	sessions := RequireSessions(t, settingsDiffMethods...)
	described := 0
	for _, s := range RequireSessions(t, "dispatch.describe") {
		if strings.HasPrefix(s.Name, settingsDiffDescribeSession) && !slices.ContainsFunc(sessions, func(have *Session) bool { return have.Name == s.Name }) {
			sessions = append(sessions, s)
		}
	}
	for _, s := range sessions {
		if slices.Contains(SessionMethods(s), "dispatch.describe") {
			described++
		}
	}
	if described == 0 {
		t.Fatal("no replayed session calls dispatch.describe, so the Go descriptions are not compared")
	}
	rust := rustBridge(t)
	GoRouteReplay(t, rust, GoRouted(buildCoreBridge(t, rust), settingsDiffMethods...), sessions)
}
