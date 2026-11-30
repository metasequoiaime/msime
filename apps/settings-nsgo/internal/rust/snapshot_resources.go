//go:build (darwin && !ios) || (linux && !android) || windows

package rust

import (
	"errors"
	"path/filepath"
	"runtime"

	"msime/core/base/boundedio"
	"msime/core/base/storage"
	"msime/core/resources"
)

const snapshotResourceLockName = "desktop-dictionary.lock.json"

// snapshotContentID reads the installed desktop resource lock and computes the
// same generation digest as ResourceSet::generation. Optional resource groups
// absent from the package are removed using the target platform rules.
func snapshotContentID(resourcesRoot string) (string, error) {
	if resourcesRoot == "" || !filepath.IsAbs(resourcesRoot) {
		return "", errors.New("snapshot resources path is invalid")
	}
	file, err := storage.OpenPrivateFileIn(filepath.Join(resourcesRoot, snapshotResourceLockName))
	if err != nil {
		return "", err
	}
	defer file.Close()
	data, err := boundedio.ReadBoundedFile(file, 2<<20, func() error { return resources.ErrInvalidManifest })
	if err != nil {
		return "", err
	}
	set, err := resources.DecodeResourceSet(data)
	if err != nil {
		return "", err
	}
	set = set.AsShippedInGroups(resourcesRoot, resources.OnDemandArtifacts(resources.RustTargetOS(runtime.GOOS)))
	return set.Generation()
}
