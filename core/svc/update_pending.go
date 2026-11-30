package svc

import (
	"errors"

	"msime/core/base/boundedio"
	"msime/core/base/pathtrust"
	"msime/core/base/sjson"
	"msime/core/base/storage"
	"msime/core/prefs"
	"msime/core/update"
	"msime/core/wire"
)

const updatePendingRecordLimit = 16 * 1024

type updatePendingRequest struct {
	_              sjson.DenyUnknownFields
	Directory      string `json:"directory"`
	Platform       string `json:"platform"`
	CurrentVersion string `json:"current_version"`
	Edition        string `json:"edition,omitzero"`
	Arch           string `json:"arch,omitzero"`
	Channel        string `json:"channel,omitzero"`
}

type updatePendingVersion = update.Version

type updatePendingRelease struct {
	Version         *updatePendingVersion `json:"version"`
	ReleaseURL      *string               `json:"release_url"`
	InstallerName   *string               `json:"installer_name"`
	InstallerSHA256 *string               `json:"installer_sha256"`
	Signed          *bool                 `json:"signed"`
	Channel         prefs.UpdateChannel   `json:"channel"`
	BuildRun        *uint64               `json:"build_run"`
}

type updatePendingRecord struct {
	Channel   prefs.UpdateChannel   `json:"channel"`
	Available *updatePendingRelease `json:"available"`
}

type updatePendingResponse struct {
	Status string               `json:"status"`
	Update updatePendingRelease `json:"update"`
}

func init() { addArea("update_pending", updatePendingRegister) }

func updatePendingRegister(c *wire.Core, _ *Deps) {
	Handle(c, Spec{Name: "update_pending", Shape: wire.ShapeBuf, Args: []wire.Arg{{Name: "request", Enc: wire.EncJSON}}}, updatePending)
}

func updatePending(r *Request) []byte {
	var request updatePendingRequest
	if err := sjson.Unmarshal(r.Params, &request); err != nil || !updatePendingRequestValid(request) {
		return Err("invalid update check request", nil)
	}
	channel, ok := updatePendingChannel(request)
	if !ok {
		return Err("invalid update check request", nil)
	}
	record := readUpdatePendingRecord(request.Directory)
	if record.Channel != channel || record.Available == nil || !updatePendingReleaseValid(record.Available) {
		return OK(nil)
	}
	current, ok := update.ParseVersion(request.CurrentVersion)
	if !ok || !updatePendingIsNewer(record.Available.Version, &current, nil, nil) {
		return OK(nil)
	}
	return OK(updatePendingResponse{Status: "available", Update: *record.Available})
}

func updatePendingRequestValid(request updatePendingRequest) bool {
	return pathtrust.IsAbs(request.Directory) && request.Platform != "" && len(request.Platform) <= 32 && parseUpdatePendingVersion(request.CurrentVersion) != nil
}

func parseUpdatePendingVersion(value string) *updatePendingVersion {
	parsed, ok := update.ParseVersion(value)
	if !ok {
		return nil
	}
	return &parsed
}

func compareUpdatePendingVersions(left, right updatePendingVersion) int {
	return update.CompareVersions(left, right)
}

func updatePendingChannel(request updatePendingRequest) (prefs.UpdateChannel, bool) {
	if request.Channel == "" {
		return prefs.UpdateChannelStable, true
	}
	channel, ok := prefs.ParseUpdateChannel(request.Channel)
	if !ok {
		return 0, false
	}
	if request.Platform == "windows7" {
		return prefs.UpdateChannelStable, true
	}
	return channel, true
}

func readUpdatePendingRecord(directory string) updatePendingRecord {
	file, err := storage.OpenPrivateFileIn(pathtrust.Join(directory, "update-check.json"))
	if err != nil {
		return updatePendingRecord{}
	}
	data, readErr := boundedio.ReadBoundedFile(file, updatePendingRecordLimit, func() error { return errors.New("update check record too large") })
	file.Close()
	if readErr != nil {
		return updatePendingRecord{}
	}
	var record updatePendingRecord
	if sjson.Unmarshal(data, &record) != nil || record.Available != nil && !updatePendingReleaseValid(record.Available) {
		return updatePendingRecord{}
	}
	return record
}

func updatePendingReleaseValid(release *updatePendingRelease) bool {
	return release != nil && release.Version != nil && release.ReleaseURL != nil && updatePendingVersionValid(*release.Version)
}

func updatePendingVersionValid(version updatePendingVersion) bool {
	return version.Display != "" && version.Parts != nil
}

func updatePendingIsNewer(release *updatePendingVersion, current *updatePendingVersion, releaseRun, currentRun *uint64) bool {
	if release == nil || current == nil {
		return false
	}
	return update.IsNewerBuild(*release, releaseRun, *current, currentRun)
}
