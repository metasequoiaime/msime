package svc

import (
	"errors"
	"runtime"
	"slices"

	"msime/core/base/pathtrust"
	"msime/core/base/serde"
	"msime/core/dictionary/snapshot"
	"msime/core/edition"
	"msime/core/resources"
)

// SnapshotStageConfiguration 取已运行会话的路径、完整资源清单摘要和可输入方案位集合。
func SnapshotStageConfiguration(raw []byte) (paths snapshot.VersionPaths, contentID string, schemes uint32, err error) {
	var options dictionaryHostOptions
	if len(raw) > snapshotVersionRequestLimit || serde.Parse(raw, &options) != nil ||
		options.APIVersion != 1 || options.edition() == nil || options.Preferences.Validate() != nil {
		err = errors.New("invalid snapshot options")
		return
	}
	paths = snapshot.VersionPaths{
		Resources: options.Resources, UserData: options.UserData, Cache: options.Cache, Dictionaries: options.Dictionaries,
	}
	for _, path := range []string{paths.Resources, paths.UserData, paths.Cache, paths.Dictionaries} {
		if !pathtrust.IsAbs(path) {
			return paths, "", 0, errors.New("invalid snapshot path")
		}
	}
	selected := options.edition()
	specification, err := selected.ResourceSet()
	if err != nil {
		return paths, "", 0, err
	}
	if options.PreferencesDirectory != nil {
		if downloaded, ok := resources.DictionarySetForDirectory(*options.PreferencesDirectory, specification, paths.Resources); ok {
			specification = downloaded
		}
	}
	contentID, err = snapshotStageContentID(paths.Resources, specification)
	for index, scheme := range edition.InputSchemeIDs {
		if slices.Contains(selected.InputSchemes, scheme) || (scheme == "japanese" && selected.Features.TemporaryJapanese) {
			schemes |= 1 << index
		}
	}
	return
}

func snapshotStageContentID(directory string, specification resources.ResourceSet) (string, error) {
	shipped := specification.AsShippedInGroups(directory, resources.OnDemandArtifacts(resources.RustTargetOS(runtime.GOOS)))
	if err := resources.NewResourceStore(directory).Verify(directory, shipped); err != nil {
		return "", errors.New("snapshot resources rejected")
	}
	return specification.Generation()
}
