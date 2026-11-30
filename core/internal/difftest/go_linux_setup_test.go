//go:build bridge && linux && !android

package difftest

import "testing"

// TestRustVsGoLinuxSetup replays every Linux session that calls a linux.* setup method (the linux_setup family of the P2 corpus) with those methods forced to the Go core's linux_setup area, and expects the envelopes, the job events and the state trees to equal crates/host-bridge's.
func TestRustVsGoLinuxSetup(t *testing.T) {
	GoRouteRustVsGo(t,
		"linux.setup_status",
		"linux.run_setup",
		"linux.run_dictionary_update",
		"linux.dictionary_downloads",
		"linux.open_fcitx5_configtool",
		"linux.open_input_method_settings",
		"linux.restart_input_method",
	)
}
