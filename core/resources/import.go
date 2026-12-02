package resources

import (
	"context"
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
	ErrResourcePackImportMissing    = errors.New("local_model_import_missing")
	ErrResourcePackImportUnreadable = errors.New("local_model_import_unreadable")
	ErrResourcePackImportChecksum   = errors.New("local_model_checksum_mismatch")
	ErrResourcePackImportCancelled  = errors.New("local_model_cancelled")
)

// ResourcePackFetch 读取一个编译期锁定的资源地址。调用方负责执行网络策略，返回的正文由资源包导入器消费并关闭。
type ResourcePackFetch func(context.Context, string) (io.ReadCloser, error)

// ResourcePackProgress reports the same phases as resource_pack_install. Import uses import, verify and done.
type ResourcePackProgress func(stage string, downloaded, total uint64)

// ImportResourcePack installs a directly locked resource pack from user-selected files. Files are matched by size and, when needed, SHA-256; their names are not trusted. The old published directory is moved aside before the staged directory is atomically published under the models lock.
func ImportResourcePack(ctx context.Context, stateRoot, pack string, files []string, progress ResourcePackProgress) (string, error) {
	ctx, release := registerResourcePackTask(ctx, pack)
	defer release()
	set, ok := ResourcePackSet(pack)
	if !ok {
		set, ok = ResourcePackVerificationSet(pack)
	}
	if !ok {
		return "", ErrResourcePackUnknown
	}
	if !safeAdoptRoot(stateRoot) {
		return "", errors.New("local_model_invalid_root")
	}
	if len(files) == 0 || len(files) > 16 {
		return "", errors.New("invalid resource pack request")
	}
	rootPath := pathtrust.Join(stateRoot, "resource-packs")
	if err := storage.RejectSymlink(rootPath); err != nil {
		return "", errors.New("local_model_invalid_root")
	}
	if err := os.MkdirAll(rootPath, 0o700); err != nil {
		return "", err
	}
	if err := os.Chmod(rootPath, 0o700); err != nil {
		return "", err
	}
	root, err := storage.OpenPrivateDirectory(rootPath)
	if err != nil {
		return "", err
	}
	defer root.Close()
	lockFile, err := root.OpenLockFile(".models.lock")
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

	matched, total, err := matchImportFiles(ctx, set.Artifacts, files)
	if err != nil {
		return "", err
	}
	if progress != nil {
		progress("import", 0, total)
	}
	staging, err := storage.NewStagingDirectory(pathtrust.Join(rootPath, ".staging-"+pack+"-"+adoptSuffix()))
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
	model, err := staging.OpenChild("model")
	if err != nil {
		return "", err
	}
	defer model.Close()
	var offset uint64
	for _, item := range matched {
		if err := resourcePackImportContext(ctx); err != nil {
			return "", err
		}
		artifact := item.artifact
		_, err := model.WriteFileWith(artifact.Name, func(destination *os.File) error {
			source, openErr := os.Open(item.path)
			if openErr != nil {
				return fmt.Errorf("%w: %v", ErrResourcePackImportUnreadable, openErr)
			}
			defer source.Close()
			hash := sha256.New()
			buffer := make([]byte, 128*1024)
			var written uint64
			for {
				if err := resourcePackImportContext(ctx); err != nil {
					return err
				}
				read, readErr := source.Read(buffer)
				if read > 0 {
					if _, err := destination.Write(buffer[:read]); err != nil {
						return fmt.Errorf("%w: %v", ErrResourcePackImportUnreadable, err)
					}
					hash.Write(buffer[:read])
					written += uint64(read)
					if progress != nil {
						progress("import", offset+written, total)
					}
				}
				if readErr == io.EOF {
					break
				}
				if readErr != nil {
					return fmt.Errorf("%w: %v", ErrResourcePackImportUnreadable, readErr)
				}
			}
			if written != artifact.Size || !strings.EqualFold(hex.EncodeToString(hash.Sum(nil)), artifact.SHA256) {
				return fmt.Errorf("%w: %s", ErrResourcePackImportChecksum, artifact.Name)
			}
			return nil
		})
		if err != nil {
			return "", err
		}
		offset += artifact.Size
	}
	if progress != nil {
		progress("verify", total, total)
	}
	manifest, err := sjson.Marshal(struct {
		Pack         string     `json:"pack"`
		SourceCommit string     `json:"source_commit"`
		Artifacts    []Artifact `json:"artifacts"`
	}{Pack: pack, SourceCommit: set.SourceCommit, Artifacts: set.Artifacts})
	if err != nil {
		return "", err
	}
	if err := model.WriteFile("msime-model.json", manifest); err != nil {
		return "", err
	}
	model.Close()
	oldName := ".old-" + pack + "-" + adoptSuffix()
	hadOld := false
	if _, err := root.OpenDirectory(pack); err == nil {
		if err := storage.Rename(root, pack, root, oldName); err != nil {
			return "", err
		}
		hadOld = true
	} else if !errors.Is(err, fs.ErrNotExist) {
		return "", err
	}
	if err := storage.Rename(stagingDirectory, "model", root, pack); err != nil {
		if hadOld {
			_ = storage.Rename(root, oldName, root, pack)
		}
		return "", err
	}
	if hadOld {
		_ = root.RemoveTree(oldName)
	}
	if progress != nil {
		progress("done", total, total)
	}
	return pathtrust.Join(rootPath, pack), nil
}

// ImportResourcePackFromNetwork 下载直接锁定的资源包后复用同一份校验和原子发布流程。
// 下载文件只存在于临时目录，发布失败时不会留下半成品资源包。
func ImportResourcePackFromNetwork(ctx context.Context, stateRoot, pack string, fetch ResourcePackFetch, progress ResourcePackProgress) (string, error) {
	ctx, release := registerResourcePackTask(ctx, pack)
	defer release()
	if fetch == nil {
		return "", errors.New("resource pack network fetch unavailable")
	}
	set, ok := ResourcePackSet(pack)
	if !ok {
		return "", ErrResourcePackUnknown
	}
	temporary, err := os.MkdirTemp("", "msime-resource-pack-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(temporary)
	var total uint64
	for _, artifact := range set.Artifacts {
		total += artifact.Size
	}
	var downloaded uint64
	files := make([]string, 0, len(set.Artifacts))
	for _, artifact := range set.Artifacts {
		if err := resourcePackImportContext(ctx); err != nil {
			return "", err
		}
		body, err := fetch(ctx, artifact.URL)
		if err != nil {
			if ctx.Err() != nil {
				return "", ErrResourcePackImportCancelled
			}
			return "", err
		}
		path := pathtrust.Join(temporary, artifact.Name)
		file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if err != nil {
			body.Close()
			return "", err
		}
		written, copyErr := copyResourcePackDownload(ctx, file, body, artifact.Size, downloaded, total, progress)
		closeErr := file.Close()
		bodyErr := body.Close()
		if copyErr != nil {
			return "", copyErr
		}
		if closeErr != nil || bodyErr != nil {
			return "", errors.New("resource pack download close failed")
		}
		files = append(files, path)
		downloaded += written
	}
	return ImportResourcePack(ctx, stateRoot, pack, files, progress)
}

func copyResourcePackDownload(ctx context.Context, destination io.Writer, source io.Reader, size, offset, total uint64, progress ResourcePackProgress) (uint64, error) {
	if size == ^uint64(0) {
		return 0, errors.New("resource pack download size overflow")
	}
	limited := io.LimitReader(source, int64(size)+1)
	buffer := make([]byte, 128*1024)
	var written uint64
	for {
		if err := resourcePackImportContext(ctx); err != nil {
			return written, err
		}
		count, err := limited.Read(buffer)
		if count > 0 {
			if _, writeErr := destination.Write(buffer[:count]); writeErr != nil {
				return written, writeErr
			}
			written += uint64(count)
			if progress != nil {
				progress("download", offset+written, total)
			}
			if written > size {
				return written, ErrResourcePackImportChecksum
			}
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return written, err
		}
	}
	if written != size {
		return written, ErrResourcePackImportChecksum
	}
	return written, nil
}

type matchedImportArtifact struct {
	artifact Artifact
	path     string
}

func matchImportFiles(ctx context.Context, artifacts []Artifact, files []string) ([]matchedImportArtifact, uint64, error) {
	type candidate struct {
		path string
		size uint64
	}
	candidates := make([]candidate, 0, len(files))
	for _, path := range files {
		if !pathtrust.IsAbs(path) || len(path) > 4096 {
			continue
		}
		info, err := os.Stat(path)
		if err == nil && info.Mode().IsRegular() {
			candidates = append(candidates, candidate{path: path, size: uint64(info.Size())})
		}
	}
	matched := make([]matchedImportArtifact, 0, len(artifacts))
	var total uint64
	for _, artifact := range artifacts {
		if err := resourcePackImportContext(ctx); err != nil {
			return nil, 0, err
		}
		bySize := make([]candidate, 0, len(candidates))
		for _, candidate := range candidates {
			if candidate.size == artifact.Size {
				bySize = append(bySize, candidate)
			}
		}
		if len(bySize) == 0 {
			return nil, 0, fmt.Errorf("%w: %s", ErrResourcePackImportMissing, artifact.Name)
		}
		selected := bySize[0]
		if len(bySize) > 1 {
			found := false
			for _, candidate := range bySize {
				digest, err := hashImportFile(ctx, candidate.path)
				if err != nil {
					return nil, 0, err
				}
				if strings.EqualFold(digest, artifact.SHA256) {
					selected, found = candidate, true
					break
				}
			}
			if !found {
				return nil, 0, fmt.Errorf("%w: %s", ErrResourcePackImportChecksum, artifact.Name)
			}
		}
		matched = append(matched, matchedImportArtifact{artifact: artifact, path: selected.path})
		total += artifact.Size
	}
	return matched, total, nil
}

func hashImportFile(ctx context.Context, path string) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrResourcePackImportUnreadable, err)
	}
	defer file.Close()
	hash := sha256.New()
	if _, err := copyImportBytes(ctx, hash, file, nil); err != nil {
		return "", err
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}

func copyImportBytes(ctx context.Context, destination io.Writer, source io.Reader, progress func(uint64)) (uint64, error) {
	buffer := make([]byte, 128*1024)
	var total uint64
	for {
		if err := resourcePackImportContext(ctx); err != nil {
			return total, err
		}
		read, readErr := source.Read(buffer)
		if read > 0 {
			if _, err := destination.Write(buffer[:read]); err != nil {
				return total, fmt.Errorf("%w: %v", ErrResourcePackImportUnreadable, err)
			}
			total += uint64(read)
			if progress != nil {
				progress(total)
			}
		}
		if readErr == io.EOF {
			return total, nil
		}
		if readErr != nil {
			return total, fmt.Errorf("%w: %v", ErrResourcePackImportUnreadable, readErr)
		}
	}
}

func resourcePackImportContext(ctx context.Context) error {
	select {
	case <-ctx.Done():
		return ErrResourcePackImportCancelled
	default:
		return nil
	}
}
