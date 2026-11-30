//go:build !unix

package voice

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"msime/core/base/boundedio"
	"msime/core/base/pathtrust"
	"msime/core/base/storage"
)

const localModelAdoptionSource = ".source"

func restoreLocalModelAdoption(root, stagingName string) {
	staging := filepath.Join(root, stagingName)
	record := filepath.Join(staging, localModelAdoptionSource)
	info, err := os.Lstat(record)
	if err != nil || !info.Mode().IsRegular() || info.Size() > 4096 {
		return
	}
	file, err := storage.OpenPrivateFileIn(record)
	if err != nil {
		return
	}
	bytes, err := boundedio.ReadBoundedFile(file, 4096, func() error { return boundedio.ErrExceededLimit })
	file.Close()
	if err != nil {
		return
	}
	source := string(bytes)
	if !pathtrust.IsAbs(source) || !localModelsRootValid(source) {
		return
	}
	sourceInfo, err := os.Lstat(source)
	if err != nil || !sourceInfo.IsDir() || sourceInfo.Mode()&fs.ModeSymlink != 0 {
		return
	}
	model := filepath.Join(staging, "model")
	modelInfo, err := os.Lstat(model)
	if err != nil || !modelInfo.IsDir() || modelInfo.Mode()&fs.ModeSymlink != 0 {
		return
	}
	entries, err := os.ReadDir(model)
	if err != nil {
		return
	}
	for _, entry := range entries {
		name := entry.Name()
		if name == "msime-model.json" || strings.ContainsRune(name, filepath.Separator) {
			continue
		}
		entryInfo, err := entry.Info()
		if err != nil || !entryInfo.Mode().IsRegular() || entryInfo.Mode()&fs.ModeSymlink != 0 {
			continue
		}
		target := filepath.Join(source, name)
		if _, err := os.Lstat(target); !errors.Is(err, fs.ErrNotExist) {
			continue
		}
		_ = os.Rename(filepath.Join(model, name), target)
	}
}
