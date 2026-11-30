//go:build bridge && darwin

package difftest

import (
	"strings"
	"testing"
)

// macosHooksDiffMethods are the methods core/svc's macos_hooks and macos_audio areas serve. The darwin corpus calls dictionary.settings and dictionary.sync with HostOptions documents that are missing or empty (macos.methods.json), and desktop.voice_capture_devices with refused params only (desktop.methods.json), since any accepted call lists this machine's microphones. typing_statistics keeps its Rust handler; its Go post hook applies only where the Go core answers, so it is not forced here.
var macosHooksDiffMethods = []string{
	"desktop.voice_capture_devices",
	"dictionary.settings",
	"dictionary.sync",
}

// macosHooksDiffDescribeSession is the session that calls only dispatch.describe, which shows the Go descriptions of the methods forced to go.
const macosHooksDiffDescribeSession = "fuzz.describe."

// TestRustVsGoMacosHooks replays every darwin session that calls one of macosHooksDiffMethods, and the describe session, with crates/host-bridge on one side and cmd/msime-core-bridge on the other with those methods forced to go, and expects no difference.
func TestRustVsGoMacosHooks(t *testing.T) {
	sessions := RequireSessions(t, macosHooksDiffMethods...)
	described := 0
	for _, s := range RequireSessions(t, "dispatch.describe") {
		if strings.HasPrefix(s.Name, macosHooksDiffDescribeSession) {
			sessions = append(sessions, s)
			described++
		}
	}
	if described == 0 {
		t.Fatalf("no %s* session is recorded on darwin", macosHooksDiffDescribeSession)
	}
	rust := rustBridge(t)
	GoRouteReplay(t, rust, GoRouted(buildCoreBridge(t, rust), macosHooksDiffMethods...), sessions)
}
