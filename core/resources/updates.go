package resources

import (
	"errors"
	"path/filepath"

	"msime/core/base/filelock"
	"msime/core/base/pathtrust"
	"msime/core/base/sjson"
	"msime/core/base/storage"
)

// RollbackDictionaryUpdate swaps the active and previous validated selections.
// The update lock and the on-disk documents follow client-providers' rollback
// contract so a Rust and Go writer cannot publish conflicting selections.
type RollbackDictionaryUpdateResult struct {
	ActiveVersion string
	HasActive     bool
}

func RollbackDictionaryUpdate(state string, baseline ResourceSet) (RollbackDictionaryUpdateResult, error) {
	if !pathtrust.IsAbs(state) {
		return RollbackDictionaryUpdateResult{}, ErrInvalidManifest
	}
	folder := filepath.Join(state, languagedictsUpdatesDirectory)
	if _, err := storage.CreateDirectoryAndCheck(folder); err != nil {
		return RollbackDictionaryUpdateResult{}, err
	}
	lockFile, err := storage.OpenPrivateLockFile(filepath.Join(folder, "update.lock"))
	if err != nil {
		return RollbackDictionaryUpdateResult{}, err
	}
	lock, err := filelock.Exclusive(lockFile)
	if err != nil {
		return RollbackDictionaryUpdateResult{}, err
	}
	defer lock.Release()
	installed, ok := languagedictsReadInstalled(state)
	if !ok {
		return RollbackDictionaryUpdateResult{}, errors.New("invalid installed dictionary update")
	}
	if installed.Previous != nil && !languagedictsValidSelection(installed.Previous, baseline) {
		return RollbackDictionaryUpdateResult{}, ErrInvalidManifest
	}
	installed.Active, installed.Previous = installed.Previous, installed.Active
	config, err := sjson.Marshal(map[string]bool{"enabled": false})
	if err != nil {
		return RollbackDictionaryUpdateResult{}, err
	}
	if err := storage.ReplacePrivateFile(filepath.Join(folder, "config.json"), config); err != nil {
		return RollbackDictionaryUpdateResult{}, err
	}
	data, err := sjson.Marshal(installed)
	if err != nil {
		return RollbackDictionaryUpdateResult{}, err
	}
	if err := storage.ReplacePrivateFile(filepath.Join(folder, "installed.json"), data); err != nil {
		return RollbackDictionaryUpdateResult{}, err
	}
	result := RollbackDictionaryUpdateResult{}
	if installed.Active != nil {
		result.HasActive = true
		result.ActiveVersion = *installed.Active.Version
	}
	return result, nil
}
