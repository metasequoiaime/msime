package svc

import "sync"

// The readiness check linux.run_dictionary_update runs once the script reported success: host-api's runtime_resources_ready over the runtime options document read back (crates/settings-host/src/linux_setup.rs:139-144, crates/host-api/src/lib.rs:2359-2404). Its Go port, core/resources' ready and selected-resources reading, is P2-53's; until a caller installs it with SetLinuxSetupResourcesReady the check fails, so the update answers resources_not_ready, which is what Rust answers for a document whose resources do not check out. This file builds on every platform so the installing package need not know the area is Linux-only.

var (
	linuxSetupReadyMu sync.Mutex
	linuxSetupReady   func(document map[string]any) bool
)

// SetLinuxSetupResourcesReady installs runtime_resources_ready for linux.run_dictionary_update: ready reports whether the runtime options document (an object, without candidate_skin_catalog) names resources that check out. A later installation replaces an earlier one.
func SetLinuxSetupResourcesReady(ready func(document map[string]any) bool) {
	linuxSetupReadyMu.Lock()
	defer linuxSetupReadyMu.Unlock()
	linuxSetupReady = ready
}

// linuxSetupResourcesReadyNow runs the installed check, false when none is installed.
func linuxSetupResourcesReadyNow(document map[string]any) bool {
	linuxSetupReadyMu.Lock()
	ready := linuxSetupReady
	linuxSetupReadyMu.Unlock()
	return ready != nil && ready(document)
}
