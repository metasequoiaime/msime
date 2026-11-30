//go:build bridge && linux && !android

package difftest

import "testing"

// TestRustVsGoLinuxShell replays every Linux session that calls one of the eleven methods of the linux_shell, linux_credentials and linux_audio areas (the linux_shell, linux_credentials and desktop families of the P2 corpus) with those methods forced to the Go core, and expects the envelopes and the state trees to equal crates/host-bridge's.
func TestRustVsGoLinuxShell(t *testing.T) {
	GoRouteRustVsGo(t,
		"linux.open_directory",
		"linux.open_url",
		"linux.read_aloud",
		"linux.provider_credentials_status",
		"linux.save_ai_credential",
		"linux.clear_ai_credential",
		"linux.save_tencent_credential",
		"linux.clear_tencent_credential",
		"linux.save_voice_credential",
		"linux.clear_voice_credential",
		"desktop.voice_capture_devices",
	)
}
