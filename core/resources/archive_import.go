package resources

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"msime"
	"msime/core/base/pathtrust"
	"msime/core/base/sjson"
)

// ImportResourcePackArchive 从固定 Android AAR 中提取语音运行库成员，再复用普通资源包发布事务。
// 其他平台的 tar、xcframework 和动态目录格式继续由 Rust 处理。
func ImportResourcePackArchive(ctx context.Context, stateRoot, pack string, files []string, progress ResourcePackProgress) (string, error) {
	ctx, release := registerResourcePackTask(ctx, pack)
	defer release()
	if pack != "voice-runtime" || len(files) != 1 {
		return "", errors.New("invalid resource pack request")
	}
	archive, members, ok := voiceRuntimeArchive()
	if !ok {
		return "", ErrResourcePackUnknown
	}
	if !pathtrust.IsAbs(files[0]) || len(files[0]) > 4096 {
		return "", ErrResourcePackImportMissing
	}
	info, err := os.Stat(files[0])
	if err != nil || !info.Mode().IsRegular() {
		return "", fmt.Errorf("%w: %s", ErrResourcePackImportMissing, archive.Name)
	}
	if uint64(info.Size()) != archive.Size {
		return "", fmt.Errorf("%w: %s", ErrResourcePackImportChecksum, archive.Name)
	}
	digest, err := hashArchive(ctx, files[0])
	if err != nil {
		return "", err
	}
	if !strings.EqualFold(digest, archive.SHA256) {
		return "", fmt.Errorf("%w: %s", ErrResourcePackImportChecksum, archive.Name)
	}
	reader, err := zip.OpenReader(files[0])
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrResourcePackImportUnreadable, err)
	}
	defer reader.Close()
	byName := make(map[string]*zip.File, len(reader.File))
	for _, entry := range reader.File {
		if _, exists := byName[entry.Name]; exists {
			return "", fmt.Errorf("%w: duplicate archive member", ErrResourcePackImportUnreadable)
		}
		byName[entry.Name] = entry
	}
	temporary, err := os.MkdirTemp("", "msime-resource-pack-archive-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(temporary)
	extracted := make([]string, 0, len(members))
	for _, member := range members {
		entry := byName[member.Member]
		if entry == nil || entry.FileInfo().IsDir() || entry.Mode()&os.ModeSymlink != 0 {
			return "", fmt.Errorf("%w: %s", ErrResourcePackImportMissing, member.Name)
		}
		path := filepath.Join(temporary, member.Name)
		if err := extractArchiveMember(ctx, entry, path, member, progress); err != nil {
			return "", err
		}
		extracted = append(extracted, path)
	}
	return ImportResourcePack(ctx, stateRoot, pack, extracted, progress)
}

// ImportResourcePackArchiveFromNetwork 下载固定 Android AAR，再复用归档成员提取和资源包发布事务。
func ImportResourcePackArchiveFromNetwork(ctx context.Context, stateRoot, pack string, fetch ResourcePackFetch, progress ResourcePackProgress) (string, error) {
	ctx, release := registerResourcePackTask(ctx, pack)
	defer release()
	archive, _, ok := voiceRuntimeArchive()
	if pack != "voice-runtime" || !ok || fetch == nil {
		return "", ErrResourcePackUnknown
	}
	body, err := fetch(ctx, archive.URL)
	if err != nil {
		return "", err
	}
	temporary, err := os.MkdirTemp("", "msime-resource-pack-archive-download-")
	if err != nil {
		body.Close()
		return "", err
	}
	defer os.RemoveAll(temporary)
	path := filepath.Join(temporary, archive.Name)
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		body.Close()
		return "", err
	}
	_, copyErr := copyResourcePackDownload(ctx, file, body, archive.Size, 0, archive.Size, progress)
	closeErr := file.Close()
	bodyErr := body.Close()
	if copyErr != nil {
		return "", copyErr
	}
	if closeErr != nil || bodyErr != nil {
		return "", errors.New("resource pack download close failed")
	}
	return ImportResourcePackArchive(ctx, stateRoot, pack, []string{path}, progress)
}

type voiceRuntimeArchiveMember struct {
	Name   string
	Member string
	SHA256 string
	Size   uint64
}

func voiceRuntimeArchive() (Artifact, []voiceRuntimeArchiveMember, bool) {
	var runtime struct {
		SourceCommit string `json:"source_commit"`
		Platforms    map[string]struct {
			Name   string `json:"name"`
			URL    string `json:"url"`
			SHA256 string `json:"sha256"`
			Size   uint64 `json:"size"`
		} `json:"platforms"`
	}
	var android struct {
		ArchivePlatform string                      `json:"archive_platform"`
		Artifacts       []voiceRuntimeArchiveMember `json:"artifacts"`
	}
	data, err := fsReadResourceLock("resources/voice-runtime.lock.json")
	if err != nil || sjson.Unmarshal(data, &runtime) != nil {
		return Artifact{}, nil, false
	}
	data, err = fsReadResourceLock("resources/voice-runtime-android.lock.json")
	if err != nil || sjson.Unmarshal(data, &android) != nil {
		return Artifact{}, nil, false
	}
	platform, ok := runtime.Platforms[android.ArchivePlatform]
	if !ok || len(android.Artifacts) == 0 {
		return Artifact{}, nil, false
	}
	return Artifact{Name: platform.Name, URL: platform.URL, SHA256: platform.SHA256, Size: platform.Size}, android.Artifacts, true
}

func fsReadResourceLock(path string) ([]byte, error) {
	return fs.ReadFile(msime.ResourceLocks, path)
}

func hashArchive(ctx context.Context, path string) (string, error) {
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

func extractArchiveMember(ctx context.Context, entry *zip.File, destination string, artifact voiceRuntimeArchiveMember, progress ResourcePackProgress) error {
	reader, err := entry.Open()
	if err != nil {
		return fmt.Errorf("%w: %v", ErrResourcePackImportUnreadable, err)
	}
	defer reader.Close()
	file, err := os.OpenFile(destination, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrResourcePackImportUnreadable, err)
	}
	defer file.Close()
	hash := sha256.New()
	limited := io.LimitReader(reader, int64(artifact.Size)+1)
	var written uint64
	buffer := make([]byte, 128*1024)
	for {
		if err := resourcePackImportContext(ctx); err != nil {
			return err
		}
		count, readErr := limited.Read(buffer)
		if count > 0 {
			if _, err := file.Write(buffer[:count]); err != nil {
				return fmt.Errorf("%w: %v", ErrResourcePackImportUnreadable, err)
			}
			hash.Write(buffer[:count])
			written += uint64(count)
			if progress != nil {
				progress("import", written, artifact.Size)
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
}
