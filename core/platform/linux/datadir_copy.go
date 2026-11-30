//go:build linux && !android

package linux

import (
	"errors"
	"os"
	"syscall"

	"msime/core/base/pathtrust"
	"msime/core/base/storage"
	"msime/core/dictionary/quiesce"
)

func datadirCopyEntry(source, destination string) error {
	sourcePath, hasSourceParent := pathtrust.Parent(source)
	sourceName, hasSourceName := pathtrust.FileName(source)
	destinationPath, hasDestinationParent := pathtrust.Parent(destination)
	destinationName, hasDestinationName := pathtrust.FileName(destination)
	if !hasSourceParent || !hasSourceName || !hasDestinationParent || !hasDestinationName {
		return os.ErrInvalid
	}
	sourceParent, err := storage.OpenPrivateDirectory(sourcePath)
	if err != nil {
		return err
	}
	defer sourceParent.Close()
	destinationParent, err := storage.OpenPrivateDirectory(destinationPath)
	if err != nil {
		return err
	}
	defer destinationParent.Close()
	return datadirCopyEntryAt(sourceParent, sourceName, destinationParent, destinationName)
}

func datadirCopyEntryAt(sourceParent *storage.Directory, sourceName string, destinationParent *storage.Directory, destinationName string) error {
	source, err := sourceParent.OpenDirectory(sourceName)
	if errors.Is(err, syscall.ENOTDIR) {
		return storage.CopyRegularFileAt(sourceParent, sourceName, destinationParent, destinationName)
	}
	if err != nil {
		return err
	}
	defer source.Close()
	info, err := source.Stat()
	if err != nil {
		return err
	}
	if err := destinationParent.CreateDirectory(destinationName); err != nil {
		return err
	}
	destination, err := destinationParent.OpenDirectory(destinationName)
	if err != nil {
		return err
	}
	defer destination.Close()
	names, err := source.ReadNames()
	if err != nil {
		return err
	}
	for _, name := range names {
		if quiesce.IsLeaseFile(name) {
			continue
		}
		if err := datadirCopyEntryAt(source, name, destination, name); err != nil {
			return err
		}
	}
	return destination.File().Chmod(info.Mode())
}

func datadirRemoveEntry(path string) error {
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if info.IsDir() && info.Mode()&os.ModeSymlink == 0 {
		return os.RemoveAll(path)
	}
	return os.Remove(path)
}

func datadirRollback(target string, placed []string, wroteMarker bool, backups []datadirLocatorBackup) {
	for _, backup := range backups {
		_ = datadirAtomicWrite(backup.path, backup.contents)
	}
	for _, name := range placed {
		_ = datadirRemoveEntry(pathtrust.Join(target, name))
	}
	if wroteMarker {
		_ = os.Remove(pathtrust.Join(target, DataDirMarker))
	}
}

func datadirRestoreSurvivors(source, trash string, moved []string) {
	sourceDirectory, err := storage.OpenPrivateDirectory(source)
	if err != nil {
		return
	}
	defer sourceDirectory.Close()
	trashDirectory, err := storage.OpenPrivateDirectory(trash)
	if err != nil {
		return
	}
	defer trashDirectory.Close()
	for _, name := range moved {
		_ = storage.Rename(trashDirectory, name, sourceDirectory, name)
	}
	_ = os.Remove(trash)
}

func datadirCleanupSource(source, defaultRoot string, moved []string) bool {
	if !pathtrust.Same(source, defaultRoot) && !datadirHasMarker(source) {
		return false
	}
	trash, err := os.MkdirTemp(source, datadirStagingPrefix)
	if err != nil {
		return false
	}
	sourceDirectory, err := storage.OpenPrivateDirectory(source)
	if err != nil {
		_ = os.RemoveAll(trash)
		return false
	}
	defer sourceDirectory.Close()
	trashDirectory, err := storage.OpenPrivateDirectory(trash)
	if err != nil {
		_ = os.RemoveAll(trash)
		return false
	}
	defer trashDirectory.Close()
	complete := true
	for _, name := range moved {
		if err := storage.Rename(sourceDirectory, name, trashDirectory, name); err != nil {
			complete = false
		}
	}
	if err := os.RemoveAll(trash); err != nil {
		datadirRestoreSurvivors(source, trash, moved)
		complete = false
	}
	if complete && !pathtrust.Same(source, defaultRoot) {
		_ = os.Remove(pathtrust.Join(source, DataDirMarker))
		_ = os.Remove(source)
	}
	return complete
}

func (plan *DataDirMovePlan) Execute() (DataDirMoveOutcome, error) {
	entries, err := datadirStateEntries(plan.source)
	if err != nil {
		return DataDirMoveOutcome{}, err
	}
	staging, err := os.MkdirTemp(plan.target, datadirStagingPrefix)
	if err != nil {
		return DataDirMoveOutcome{}, DataDirCopy
	}
	defer os.RemoveAll(staging)
	for _, name := range entries {
		if err := datadirCopyEntry(pathtrust.Join(plan.source, name), pathtrust.Join(staging, name)); err != nil {
			return DataDirMoveOutcome{}, DataDirCopy
		}
	}
	wroteMarker := !pathtrust.Same(plan.target, plan.defaultRoot) && !datadirHasMarker(plan.target)
	if wroteMarker {
		if err := datadirWriteMarker(plan.target); err != nil {
			return DataDirMoveOutcome{}, DataDirCopy
		}
	}
	placed := make([]string, 0, len(entries))
	stagingDirectory, err := storage.OpenPrivateDirectory(staging)
	if err != nil {
		datadirRollback(plan.target, nil, wroteMarker, nil)
		return DataDirMoveOutcome{}, DataDirCopy
	}
	defer stagingDirectory.Close()
	targetDirectory, err := storage.OpenPrivateDirectory(plan.target)
	if err != nil {
		datadirRollback(plan.target, nil, wroteMarker, nil)
		return DataDirMoveOutcome{}, DataDirCopy
	}
	defer targetDirectory.Close()
	for _, name := range entries {
		if err := storage.Rename(stagingDirectory, name, targetDirectory, name); err != nil {
			datadirRollback(plan.target, placed, wroteMarker, nil)
			return DataDirMoveOutcome{}, DataDirCopy
		}
		placed = append(placed, name)
	}
	// 原实现先清掉 staging，再写定位器；清理失败与 tempfile 的析构一样不改变已成功的步骤。
	_ = os.RemoveAll(staging)
	backups := make([]datadirLocatorBackup, 0, len(plan.rewrites))
	for _, backup := range plan.rewrites {
		backups = append(backups, backup)
		if err := datadirAtomicWrite(backup.path, backup.rewritten); err != nil {
			datadirRollback(plan.target, placed, wroteMarker, backups)
			return DataDirMoveOutcome{}, DataDirPublish
		}
	}
	return DataDirMoveOutcome{RetainedOldData: !datadirCleanupSource(plan.source, plan.defaultRoot, entries)}, nil
}
