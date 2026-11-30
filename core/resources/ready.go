package resources

import (
	"runtime"

	"msime/core/base/pathtrust"
)

// This file is host-api's runtime_resources_ready (crates/host-api/src/lib.rs:2087-2131), which settings.oobe_status reports as resources_ready: a read-only check of the resources a prepared HostOptions document points at, with the host's resource lock, on-demand groups and verification marker, creating no input session. Nothing here writes: <state_root>/verified-resources.json (inventory entry verified-resources-marker) is only read, where verify_resources_once would rewrite it.

// readyMarkerFile is the verification marker under the state root (lib.rs:2072, :2120).
const readyMarkerFile = "verified-resources.json"

// RuntimeResourcesReady is runtime_resources_ready (lib.rs:2087-2108): whether the resources the HostOptions document names verify against the resource set they are meant to hold. document is the document as svc.ParseValue reads it; its resources and preferences_directory must be strings and absolute paths. baseline is the resource set of the document's edition (Edition::of_host_options(document)?.resource_set().ok()?); false from it, an unknown edition or an unreadable lock, makes the answer false. The set checked is the dictionary update selected under preferences_directory when its generation directory is exactly resources (SelectedResources), else baseline.
func RuntimeResourcesReady(document any, baseline func() (ResourceSet, bool)) bool {
	resources, ok := languagedictsMember(document, "resources")
	if !ok {
		return false
	}
	state, ok := languagedictsMember(document, "preferences_directory")
	if !ok {
		return false
	}
	if !pathtrust.IsAbs(resources) || !pathtrust.IsAbs(state) {
		return false
	}
	set, ok := baseline()
	if !ok {
		return false
	}
	specification := set
	if directory, selected, ok := SelectedResources(state, set); ok && pathtrust.Same(directory, resources) {
		specification = selected
	}
	return readyWith(resources, state, specification, OnDemandArtifacts(RustTargetOS(runtime.GOOS)))
}

// readyWith is runtime_resources_ready_with (lib.rs:2110-2131): false when the state root has a symbolic link at any level; true when the marker the state root records describes resources as they are now (both compared as shipped, the on-demand groups that are wholly absent left out); otherwise whether ResourceStore.Verify passes, hashing every file. The marker is not rewritten.
func readyWith(resources, state string, specification ResourceSet, onDemand [][]string) bool {
	if pathtrust.RejectSymlinkedComponents(state) != nil {
		return false
	}
	shipped := specification.AsShippedInGroups(resources, onDemand)
	if current, err := DescribeVerifiedMarker(resources, shipped); err == nil && current != nil {
		if recorded := ReadVerifiedMarker(pathtrust.Join(state, readyMarkerFile)); recorded != nil && current.Equal(recorded) {
			return true
		}
	}
	return NewResourceStore(resources).Verify(resources, shipped) == nil
}
