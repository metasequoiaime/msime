package voice

import (
	"archive/tar"
	"compress/bzip2"
	"context"
	cryptorand "crypto/rand"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"msime/core/base/filelock"
	"msime/core/base/pathtrust"
	"msime/core/base/storage"
)

//go:embed data/x-asr-zh-en-bpe.vocab
var embeddedBPEVocab []byte

var (
	ErrLocalModelCancelled        = errors.New("local_model_cancelled")
	ErrLocalModelSizeMismatch     = errors.New("local_model_size_mismatch")
	ErrLocalModelChecksum         = errors.New("local_model_checksum_mismatch")
	ErrLocalModelUnsafeArchive    = errors.New("local_model_unsafe_archive")
	ErrLocalModelMissingFile      = errors.New("local_model_missing_file")
	ErrLocalModelImportMissing    = errors.New("local_model_import_missing")
	ErrLocalModelImportUnreadable = errors.New("local_model_import_unreadable")
)

type localModelTask struct {
	id     string
	cancel context.CancelFunc
}

var localModelTasks = struct {
	sync.Mutex
	tasks map[*localModelTask]struct{}
}{tasks: make(map[*localModelTask]struct{})}

func registerLocalModelTask(ctx context.Context, id string) (context.Context, func()) {
	ctx, cancel := context.WithCancel(ctx)
	task := &localModelTask{id: id, cancel: cancel}
	localModelTasks.Lock()
	localModelTasks.tasks[task] = struct{}{}
	localModelTasks.Unlock()
	return ctx, func() {
		localModelTasks.Lock()
		delete(localModelTasks.tasks, task)
		localModelTasks.Unlock()
		cancel()
	}
}

// CancelLocalModel 取消当前进程中指定模型的 Go 安装。空 id 匹配全部任务。
func CancelLocalModel(id string) bool {
	localModelTasks.Lock()
	tasks := make([]*localModelTask, 0, len(localModelTasks.tasks))
	for task := range localModelTasks.tasks {
		if id == "" || task.id == id {
			tasks = append(tasks, task)
		}
	}
	localModelTasks.Unlock()
	for _, task := range tasks {
		task.cancel()
	}
	return len(tasks) != 0
}

type localModelSource struct {
	name   string
	url    string
	sha256 string
	size   uint64
}

// LocalModelFetch 读取编译期锁定的模型文件地址。调用方负责网络策略，返回的正文由安装器关闭。
type LocalModelFetch func(context.Context, string) (io.ReadCloser, error)

func localModelImportSources(model localModelCatalogEntry) []localModelSource {
	sources := []localModelSource{{name: model.Archive.Name, url: model.Archive.URL, sha256: model.Archive.SHA256, size: model.Archive.Size}}
	for _, extra := range model.Extra {
		if extra.URL != nil {
			sources = append(sources, localModelSource{name: extra.Name, url: *extra.URL, sha256: extra.SHA256, size: extra.Size})
		}
	}
	return sources
}

func localModelContext(ctx context.Context) error {
	select {
	case <-ctx.Done():
		return ErrLocalModelCancelled
	default:
		return nil
	}
}

func localModelFileSHA256(ctx context.Context, path string) (string, uint64, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", 0, fmt.Errorf("%w: %s", ErrLocalModelImportUnreadable, filepath.Base(path))
	}
	defer file.Close()
	hash := sha256.New()
	buffer := make([]byte, 128*1024)
	var size uint64
	for {
		if err := localModelContext(ctx); err != nil {
			return "", size, err
		}
		read, readErr := file.Read(buffer)
		if read > 0 {
			_, _ = hash.Write(buffer[:read])
			size += uint64(read)
		}
		if readErr == io.EOF {
			return hex.EncodeToString(hash.Sum(nil)), size, nil
		}
		if readErr != nil {
			return "", size, fmt.Errorf("%w: %s", ErrLocalModelImportUnreadable, filepath.Base(path))
		}
	}
}

func matchLocalModelFiles(ctx context.Context, sources []localModelSource, files []string) (map[string]string, error) {
	type candidate struct {
		path string
		size uint64
	}
	candidates := make([]candidate, 0, len(files))
	for _, path := range files {
		if len(path) > 4096 || !pathtrust.IsAbs(path) {
			continue
		}
		info, err := os.Stat(path)
		if err == nil && info.Mode().IsRegular() {
			candidates = append(candidates, candidate{path: path, size: uint64(info.Size())})
		}
	}
	matched := make(map[string]string, len(sources))
	for _, source := range sources {
		if err := localModelContext(ctx); err != nil {
			return nil, err
		}
		bySize := make([]candidate, 0)
		for _, candidate := range candidates {
			if candidate.size == source.size {
				bySize = append(bySize, candidate)
			}
		}
		if len(bySize) == 0 {
			return nil, fmt.Errorf("%w: %s", ErrLocalModelImportMissing, source.name)
		}
		selected := bySize[0].path
		if len(bySize) > 1 {
			found := false
			for _, candidate := range bySize {
				digest, size, err := localModelFileSHA256(ctx, candidate.path)
				if err != nil {
					return nil, err
				}
				if size == source.size && strings.EqualFold(digest, source.sha256) {
					selected, found = candidate.path, true
					break
				}
			}
			if !found {
				return nil, fmt.Errorf("%w: %s", ErrLocalModelChecksum, source.name)
			}
		}
		matched[source.url] = selected
	}
	return matched, nil
}

func localModelRelativeParts(path string) ([]string, bool) {
	if path == "" || filepath.IsAbs(path) || strings.Contains(path, `\`) || strings.Contains(path, ":") {
		return nil, false
	}
	parts := strings.Split(path, "/")
	result := make([]string, 0, len(parts))
	for _, part := range parts {
		switch part {
		case "", ".":
			continue
		case "..":
			return nil, false
		default:
			result = append(result, part)
		}
	}
	return result, len(result) > 0
}

func localModelNeeded(relative []string, files map[string]string) bool {
	for _, path := range files {
		wanted, ok := localModelRelativeParts(path)
		if !ok || len(relative) < len(wanted) {
			continue
		}
		match := true
		for index := range wanted {
			if wanted[index] != relative[index] {
				match = false
				break
			}
		}
		if match {
			return true
		}
	}
	return false
}

func localModelWriteArchive(ctx context.Context, archivePath string, root string, model localModelCatalogEntry, progress func(string, uint64, uint64)) error {
	digest, size, err := localModelFileSHA256(ctx, archivePath)
	if err != nil {
		return err
	}
	if size != model.Archive.Size {
		return fmt.Errorf("%w: %s", ErrLocalModelSizeMismatch, model.Archive.Name)
	}
	if !strings.EqualFold(digest, model.Archive.SHA256) {
		return fmt.Errorf("%w: %s", ErrLocalModelChecksum, model.Archive.Name)
	}
	if progress != nil {
		progress("verify", size, size)
	}
	file, err := os.Open(archivePath)
	if err != nil {
		return fmt.Errorf("%w: %s", ErrLocalModelImportUnreadable, model.Archive.Name)
	}
	defer file.Close()
	counted := &localModelCountingReader{reader: file, progress: progress, total: model.Archive.Size}
	reader := tar.NewReader(bzip2.NewReader(counted))
	written := uint64(0)
	budget := model.Installed*2 + 256*1024*1024
	for index := 0; ; index++ {
		if index >= 100000 {
			return fmt.Errorf("%w: too many members", ErrLocalModelUnsafeArchive)
		}
		header, err := reader.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return fmt.Errorf("%w: %v", ErrLocalModelUnsafeArchive, err)
		}
		parts, ok := localModelRelativeParts(header.Name)
		if !ok || len(parts) == 0 || parts[0] != model.Archive.Root {
			return fmt.Errorf("%w: %s", ErrLocalModelUnsafeArchive, header.Name)
		}
		relative := parts[1:]
		if len(relative) == 0 || slices.Contains(localModelsCatalogValue.Exclude, relative[0]) || !localModelNeeded(relative, model.Files) {
			continue
		}
		if header.Typeflag != tar.TypeReg && header.Typeflag != tar.TypeRegA && header.Typeflag != tar.TypeDir {
			return fmt.Errorf("%w: %s", ErrLocalModelUnsafeArchive, header.Name)
		}
		destination := root
		for _, part := range relative {
			destination = filepath.Join(destination, part)
		}
		if header.Typeflag == tar.TypeDir {
			if err := os.MkdirAll(destination, 0o700); err != nil {
				return err
			}
			continue
		}
		if err := pathtrust.RejectSymlinkedComponents(filepath.Dir(destination)); err != nil {
			return fmt.Errorf("%w: %v", ErrLocalModelUnsafeArchive, err)
		}
		if err := os.MkdirAll(filepath.Dir(destination), 0o700); err != nil {
			return err
		}
		output, err := os.OpenFile(destination, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if err != nil {
			return err
		}
		writtenThis := uint64(0)
		buffer := make([]byte, 128*1024)
		for {
			if err := localModelContext(ctx); err != nil {
				output.Close()
				return err
			}
			read, readErr := reader.Read(buffer)
			if read > 0 {
				if _, err := output.Write(buffer[:read]); err != nil {
					output.Close()
					return err
				}
				writtenThis += uint64(read)
				written += uint64(read)
				if written > budget {
					output.Close()
					return fmt.Errorf("%w: archive expands too far", ErrLocalModelUnsafeArchive)
				}
			}
			if readErr == io.EOF {
				break
			}
			if readErr != nil {
				output.Close()
				return fmt.Errorf("%w: %v", ErrLocalModelUnsafeArchive, readErr)
			}
		}
		if err := output.Sync(); err != nil {
			output.Close()
			return err
		}
		if err := output.Close(); err != nil {
			return err
		}
		if writtenThis != uint64(header.Size) {
			return fmt.Errorf("%w: %s", ErrLocalModelSizeMismatch, header.Name)
		}
	}
	if progress != nil {
		progress("extract", model.Archive.Size, model.Archive.Size)
	}
	for _, path := range model.Files {
		parts, ok := localModelRelativeParts(path)
		if !ok {
			return fmt.Errorf("%w: %s", ErrLocalModelUnsafeArchive, path)
		}
		candidate := root
		for _, part := range parts {
			candidate = filepath.Join(candidate, part)
		}
		if _, err := os.Stat(candidate); err != nil {
			return fmt.Errorf("%w: %s", ErrLocalModelMissingFile, path)
		}
	}
	return nil
}

type localModelCountingReader struct {
	reader   io.Reader
	progress func(string, uint64, uint64)
	total    uint64
	read     uint64
}

func (r *localModelCountingReader) Read(buffer []byte) (int, error) {
	n, err := r.reader.Read(buffer)
	if n > 0 {
		r.read += uint64(n)
		if r.progress != nil {
			r.progress("extract", r.read, r.total)
		}
	}
	return n, err
}

// ImportLocalModel 使用用户选择的归档和附加文件安装清单中的模型。
func ImportLocalModel(ctx context.Context, root, id string, files []string, progress func(stage string, downloaded, total uint64)) (string, error) {
	ctx, release := registerLocalModelTask(ctx, id)
	defer release()
	model, ok := localModelByID(id)
	if !ok {
		return "", ErrLocalModelUnknown
	}
	if len(files) > 16 || !localModelsRootValid(root) {
		return "", ErrLocalModelInvalidRoot
	}
	sources := localModelImportSources(model)
	matched, err := matchLocalModelFiles(ctx, sources, files)
	if err != nil {
		return "", err
	}
	rootPath := root
	if err := os.MkdirAll(rootPath, 0o700); err != nil {
		return "", err
	}
	if err := os.Chmod(rootPath, 0o700); err != nil {
		return "", err
	}
	rootDirectory, err := storage.OpenPrivateDirectory(rootPath)
	if err != nil {
		return "", fmt.Errorf("local_model_io: %w", err)
	}
	defer rootDirectory.Close()
	lockFile, err := rootDirectory.OpenLockFile(".models.lock")
	if err != nil {
		return "", fmt.Errorf("local_model_io: %w", err)
	}
	lock, err := filelock.TryExclusiveWithGrace(lockFile)
	if err != nil {
		return "", fmt.Errorf("local_model_io: %w", err)
	}
	if lock == nil {
		return "", ErrLocalModelInstallRunning
	}
	defer lock.Release()
	removeLocalModelLeftovers(rootDirectory, id)
	stagingPath := filepath.Join(rootPath, ".staging-"+id+"-"+localModelSuffix())
	staging, err := storage.NewStagingDirectory(stagingPath)
	if err != nil {
		return "", fmt.Errorf("local_model_io: %w", err)
	}
	if err := staging.Create(); err != nil {
		staging.Close()
		return "", fmt.Errorf("local_model_io: %w", err)
	}
	defer staging.Close()
	if err := staging.CreateChild("model"); err != nil {
		return "", fmt.Errorf("local_model_io: %w", err)
	}
	modelDir := filepath.Join(stagingPath, "model")
	if progress != nil {
		progress("import", 0, model.Archive.Size)
	}
	archivePath := matched[model.Archive.URL]
	if err := localModelWriteArchive(ctx, archivePath, modelDir, model, progress); err != nil {
		return "", err
	}
	for _, extra := range model.Extra {
		if extra.Resource == nil {
			continue
		}
		if *extra.Resource != "x-asr-zh-en-bpe.vocab" {
			return "", fmt.Errorf("%w: %s", ErrLocalModelMissingFile, *extra.Resource)
		}
		if uint64(len(embeddedBPEVocab)) != extra.Size || !strings.EqualFold(fmt.Sprintf("%x", sha256.Sum256(embeddedBPEVocab)), extra.SHA256) {
			return "", fmt.Errorf("%w: %s", ErrLocalModelChecksum, extra.Name)
		}
		if err := os.WriteFile(filepath.Join(modelDir, extra.Name), embeddedBPEVocab, 0o600); err != nil {
			return "", err
		}
	}
	for _, extra := range model.Extra {
		if extra.URL == nil {
			continue
		}
		path := matched[*extra.URL]
		digest, size, err := localModelFileSHA256(ctx, path)
		if err != nil {
			return "", err
		}
		if size != extra.Size {
			return "", fmt.Errorf("%w: %s", ErrLocalModelSizeMismatch, extra.Name)
		}
		if !strings.EqualFold(digest, extra.SHA256) {
			return "", fmt.Errorf("%w: %s", ErrLocalModelChecksum, extra.Name)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return "", fmt.Errorf("%w: %s", ErrLocalModelImportUnreadable, extra.Name)
		}
		if err := os.WriteFile(filepath.Join(modelDir, extra.Name), data, 0o600); err != nil {
			return "", err
		}
	}
	if len(model.manifest) == 0 {
		return "", fmt.Errorf("%w: missing catalog manifest", ErrLocalModelMissingFile)
	}
	if err := os.WriteFile(filepath.Join(modelDir, "msime-model.json"), model.manifest, 0o600); err != nil {
		return "", err
	}
	oldName := ".old-" + id + "-" + localModelSuffix()
	hadOld := false
	if targetDirectory, err := rootDirectory.OpenDirectory(id); err == nil {
		targetDirectory.Close()
		if err := storage.Rename(rootDirectory, id, rootDirectory, oldName); err != nil {
			return "", fmt.Errorf("local_model_io: %w", err)
		}
		hadOld = true
	}
	stagingDirectory, err := staging.OpenDirectory()
	if err != nil {
		return "", fmt.Errorf("local_model_io: %w", err)
	}
	if err := storage.Rename(stagingDirectory, "model", rootDirectory, id); err != nil {
		stagingDirectory.Close()
		if hadOld {
			_ = storage.Rename(rootDirectory, oldName, rootDirectory, id)
		}
		return "", fmt.Errorf("local_model_io: %w", err)
	}
	stagingDirectory.Close()
	if hadOld {
		_ = rootDirectory.RemoveTree(oldName)
	}
	if progress != nil {
		progress("done", model.Archive.Size, model.Archive.Size)
	}
	return filepath.Join(root, id), nil
}

// ImportLocalModelFromNetwork 下载清单中锁定的归档与附加文件，再复用本地导入的校验和原子发布流程。
func ImportLocalModelFromNetwork(ctx context.Context, root, id string, fetch LocalModelFetch, progress func(stage string, downloaded, total uint64)) (string, error) {
	if fetch == nil {
		return "", errors.New("local_model_network_fetch_unavailable")
	}
	model, ok := localModelByID(id)
	if !ok {
		return "", ErrLocalModelUnknown
	}
	ctx, release := registerLocalModelTask(ctx, id)
	defer release()
	temporary, err := os.MkdirTemp("", "msime-local-model-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(temporary)
	sources := localModelImportSources(model)
	var total uint64
	for _, source := range sources {
		total += source.size
	}
	var downloaded uint64
	files := make([]string, 0, len(sources))
	for _, source := range sources {
		if err := localModelContext(ctx); err != nil {
			return "", err
		}
		body, err := fetch(ctx, source.url)
		if err != nil {
			if ctx.Err() != nil {
				return "", ErrLocalModelCancelled
			}
			return "", err
		}
		path := filepath.Join(temporary, source.name)
		file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if err != nil {
			body.Close()
			return "", err
		}
		written, copyErr := copyLocalModelDownload(ctx, file, body, source.size, downloaded, total, progress)
		closeErr := file.Close()
		bodyErr := body.Close()
		if copyErr != nil {
			return "", copyErr
		}
		if closeErr != nil || bodyErr != nil {
			return "", errors.New("local_model_download_close_failed")
		}
		files = append(files, path)
		downloaded += written
	}
	return ImportLocalModel(ctx, root, id, files, progress)
}

func copyLocalModelDownload(ctx context.Context, destination io.Writer, source io.Reader, size, offset, total uint64, progress func(string, uint64, uint64)) (uint64, error) {
	if size > uint64(^uint(0)>>1)-1 {
		return 0, ErrLocalModelSizeMismatch
	}
	limited := io.LimitReader(source, int64(size)+1)
	buffer := make([]byte, 128*1024)
	var written uint64
	for {
		if err := localModelContext(ctx); err != nil {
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
				return written, ErrLocalModelSizeMismatch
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
		return written, ErrLocalModelSizeMismatch
	}
	return written, nil
}

func localModelByID(id string) (localModelCatalogEntry, bool) {
	for _, model := range localModelsCatalogValue.Models {
		if model.ID == id {
			return model, true
		}
	}
	return localModelCatalogEntry{}, false
}

func localModelSuffix() string {
	var suffix [8]byte
	if _, err := cryptorand.Read(suffix[:]); err != nil {
		return fmt.Sprintf("%x", sha256.Sum256([]byte(fmt.Sprintf("%p", &localModelsCatalogValue))))[:16]
	}
	return fmt.Sprintf("%x", suffix)
}
