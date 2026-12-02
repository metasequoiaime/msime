package resources

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"strings"

	"msime/core/base/filelock"
	"msime/core/base/pathtrust"
	"msime/core/base/sjson"
	"msime/core/base/storage"
)

var (
	ErrResourcePackUnknown            = errors.New("resource_pack_unknown")
	ErrResourcePackAdoptInvalidRoot   = errors.New("local_model_invalid_root")
	ErrResourcePackAdoptInvalidSource = errors.New("invalid source")
	ErrResourcePackAdoptMissingFile   = errors.New("local_model_import_missing")
	ErrResourcePackAdoptUnsafeFile    = errors.New("local_model_unsafe_archive")
	ErrResourcePackAdoptIntegrity     = errors.New("local_model_checksum_mismatch")
	ErrResourcePackAdoptBusy          = errors.New("resource_pack_busy")
)

// AdoptResourcePack 将直接 ResourceSet 锁格式的文件从 source_dir 原子收编到资源包目录。
func AdoptResourcePack(stateRoot, pack, sourceDir string) (string, error) {
	set, ok := ResourcePackVerificationSet(pack)
	if !ok {
		return "", ErrResourcePackUnknown
	}
	if !safeAdoptRoot(stateRoot) {
		return "", ErrResourcePackAdoptInvalidRoot
	}
	if !safeAdoptSource(sourceDir) {
		return "", ErrResourcePackAdoptInvalidSource
	}
	root := pathtrust.Join(stateRoot, "resource-packs")
	if storage.RejectSymlink(root) != nil {
		return "", ErrResourcePackAdoptInvalidRoot
	}
	if err := os.MkdirAll(root, 0o700); err != nil {
		return "", err
	}
	if err := os.Chmod(root, 0o700); err != nil {
		return "", err
	}
	rootDirectory, err := storage.OpenPrivateDirectory(root)
	if err != nil {
		return "", err
	}
	defer rootDirectory.Close()
	lockFile, err := rootDirectory.OpenLockFile(".models.lock")
	if err != nil {
		return "", err
	}
	lock, err := filelock.TryExclusiveWithGrace(lockFile)
	if err != nil {
		return "", err
	}
	if lock == nil {
		return "", ErrResourcePackAdoptBusy
	}
	defer lock.Release()
	restoreAdoptionLeftovers(rootDirectory, pack)

	if resourcePackInstalledAt(rootDirectory, pack, set) {
		return pathtrust.Join(root, pack), nil
	}
	sourceDirectory, err := storage.OpenPrivateDirectory(sourceDir)
	if err != nil {
		return "", err
	}
	defer sourceDirectory.Close()
	for _, artifact := range set.Artifacts {
		file, openErr := sourceDirectory.OpenFile(artifact.Name)
		if errors.Is(openErr, fs.ErrNotExist) {
			return "", fmt.Errorf("%w: %s", ErrResourcePackAdoptMissingFile, artifact.Name)
		}
		if openErr != nil {
			return "", fmt.Errorf("%w: %s", ErrResourcePackAdoptUnsafeFile, artifact.Name)
		}
		file.Close()
	}

	stagingName := fmt.Sprintf(".staging-%s-%s", pack, adoptSuffix())
	staging, err := storage.NewStagingDirectory(pathtrust.Join(root, stagingName))
	if err != nil {
		return "", err
	}
	if err := staging.Create(); err != nil {
		staging.Close()
		return "", err
	}
	defer staging.Close()
	if err := staging.CreateChild("model"); err != nil {
		return "", err
	}
	stagingDirectory, err := staging.OpenDirectory()
	if err != nil {
		return "", err
	}
	defer stagingDirectory.Close()
	modelDirectory, err := staging.OpenChild("model")
	if err != nil {
		return "", err
	}
	defer modelDirectory.Close()
	if err := stagingDirectory.WriteFile(".source", []byte(sourceDir)); err != nil {
		return "", err
	}
	moved := make([]string, 0, len(set.Artifacts))
	rollback := func() {
		for index := len(moved) - 1; index >= 0; index-- {
			name := moved[index]
			_ = storage.Rename(modelDirectory, name, sourceDirectory, name)
		}
	}
	for _, artifact := range set.Artifacts {
		if err := storage.Rename(sourceDirectory, artifact.Name, modelDirectory, artifact.Name); err != nil {
			rollback()
			return "", err
		}
		moved = append(moved, artifact.Name)
	}
	for _, artifact := range set.Artifacts {
		if err := verifyAdoptedArtifact(modelDirectory, artifact); err != nil {
			rollback()
			return "", err
		}
	}
	manifest := struct {
		Pack         string     `json:"pack"`
		SourceCommit string     `json:"source_commit"`
		Artifacts    []Artifact `json:"artifacts"`
	}{Pack: pack, SourceCommit: set.SourceCommit, Artifacts: set.Artifacts}
	data, err := sjson.Marshal(manifest)
	if err != nil {
		rollback()
		return "", err
	}
	if err := modelDirectory.WriteFile("msime-model.json", data); err != nil {
		rollback()
		return "", err
	}
	if err := storage.Rename(stagingDirectory, "model", rootDirectory, pack); err != nil {
		rollback()
		return "", err
	}
	return pathtrust.Join(root, pack), nil
}

func restoreAdoptionLeftovers(root *storage.Directory, pack string) {
	names, err := root.ReadNames()
	if err != nil {
		return
	}
	prefix := ".staging-" + pack + "-"
	for _, name := range names {
		if !strings.HasPrefix(name, prefix) {
			continue
		}
		staging, err := root.OpenDirectory(name)
		if err != nil {
			continue
		}
		restoreAdoptionStaging(staging)
		staging.Close()
		root.RemoveTree(name)
	}
}

func restoreAdoptionStaging(staging *storage.Directory) {
	record, err := staging.OpenFile(".source")
	if err != nil {
		return
	}
	data, err := io.ReadAll(io.LimitReader(record, 4097))
	record.Close()
	if err != nil || len(data) == 0 || len(data) > 4096 || !pathtrust.IsAbs(string(data)) || !safeAdoptSource(string(data)) {
		return
	}
	source, err := storage.OpenPrivateDirectory(string(data))
	if err != nil {
		return
	}
	defer source.Close()
	model, err := staging.OpenDirectory("model")
	if err != nil {
		return
	}
	defer model.Close()
	names, err := model.ReadNames()
	if err != nil {
		return
	}
	sourceNames, err := source.ReadNames()
	if err != nil {
		return
	}
	existing := make(map[string]struct{}, len(sourceNames))
	for _, name := range sourceNames {
		existing[name] = struct{}{}
	}
	for _, name := range names {
		if name == "msime-model.json" {
			continue
		}
		if _, ok := existing[name]; ok {
			continue
		}
		storage.Rename(model, name, source, name)
	}
}

func safeAdoptRoot(path string) bool {
	return path != "" && len(path) <= 4096 && pathtrust.IsAbs(path) && storage.RejectSymlink(path) == nil
}

func safeAdoptSource(path string) bool {
	if path == "" || len(path) > 4096 || !pathtrust.IsAbs(path) || storage.RejectSymlink(path) != nil {
		return false
	}
	info, err := os.Lstat(path)
	return err == nil && info.IsDir() && info.Mode()&os.ModeSymlink == 0
}

func adoptSuffix() string {
	var bytes [8]byte
	if _, err := rand.Read(bytes[:]); err != nil {
		return "random"
	}
	return hex.EncodeToString(bytes[:])
}

func verifyAdoptedArtifact(directory *storage.Directory, artifact Artifact) error {
	file, err := directory.OpenFile(artifact.Name)
	if err != nil {
		return err
	}
	defer file.Close()
	hash := sha256.New()
	size, err := io.Copy(hash, file)
	if err != nil {
		return err
	}
	if uint64(size) != artifact.Size || !strings.EqualFold(hex.EncodeToString(hash.Sum(nil)), artifact.SHA256) {
		return fmt.Errorf("%w: %s", ErrResourcePackAdoptIntegrity, artifact.Name)
	}
	return nil
}

func resourcePackInstalledAt(root *storage.Directory, pack string, set ResourceSet) bool {
	directory, err := root.OpenDirectory(pack)
	if err != nil {
		return false
	}
	defer directory.Close()
	manifest, err := directory.OpenFile("msime-model.json")
	if err != nil {
		return false
	}
	data, readErr := io.ReadAll(io.LimitReader(manifest, 1<<20+1))
	manifest.Close()
	if readErr != nil || len(data) > 1<<20 {
		return false
	}
	if !resourcePackManifestMatches(data, resourcePackSpec{id: pack, set: set}) {
		return false
	}
	for _, artifact := range set.Artifacts {
		file, err := directory.OpenFile(artifact.Name)
		if err != nil {
			return false
		}
		file.Close()
	}
	return true
}
