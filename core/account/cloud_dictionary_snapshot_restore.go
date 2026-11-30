package account

import (
	"context"
	"errors"
	"io"
	"strings"
	"time"

	"msime/core/base/pathtrust"
	"msime/core/base/serde"
	"msime/core/base/storage"
	"msime/core/base/text"
	"msime/core/dictionary/snapshot"
)

// ErrInvalidCloudDictionaryBackup 表示选中的文件无法作为备份文本读取。
var ErrInvalidCloudDictionaryBackup = errors.New("invalid cloud dictionary backup")

func (s *Session) PreviewCloudDictionaryRestore(ctx context.Context, stagingPath, sourcePath string) (snapshot.Metadata, int64, error) {
	stage, metadata, err := stageCloudDictionaryBackup(stagingPath, sourcePath)
	if err != nil {
		return snapshot.Metadata{}, 0, err
	}
	defer stage.Discard()
	value, err := s.CloudDictionary(ctx, []byte(`{"operation":"catalog","kind":"quick","code":"","offset":0,"scheme":"pinyin","profile":"xiaohe"}`))
	if err != nil {
		return snapshot.Metadata{}, 0, err
	}
	revision, err := cloudDictionaryRestoreRevision(value)
	if err != nil {
		return snapshot.Metadata{}, 0, err
	}
	return metadata, revision, nil
}

func (s *Session) RestoreCloudDictionarySnapshot(ctx context.Context, stagingPath, sourcePath, expectedSHA256 string, revision int64) (DictionarySnapshotRestore, error) {
	if !text.IsLowerHex(expectedSHA256, 64) || revision < 0 {
		return DictionarySnapshotRestore{}, Invalid
	}
	stage, metadata, err := stageCloudDictionaryBackup(stagingPath, sourcePath)
	if err != nil {
		return DictionarySnapshotRestore{}, err
	}
	defer stage.Discard()
	if metadata.SHA256 != expectedSHA256 {
		return DictionarySnapshotRestore{}, Invalid
	}
	_, restored, _, err := authenticatedWithUserAt(ctx, s, nil, true, func(api *BackendClient, token string) (DictionarySnapshotRestore, error) {
		return api.restoreDictionarySnapshot(ctx, stage.File(), int64(metadata.Bytes), revision, token, true)
	})
	return restored, err
}

func stageCloudDictionaryBackup(stagingPath, sourcePath string) (*storage.StagedFile, snapshot.Metadata, error) {
	if !pathtrust.IsAbs(sourcePath) || !pathtrust.IsAbs(stagingPath) {
		return nil, snapshot.Metadata{}, ErrInvalidCloudDictionaryBackup
	}
	source, err := storage.OpenPrivateFileIn(sourcePath)
	if err != nil {
		return nil, snapshot.Metadata{}, ErrInvalidCloudDictionaryBackup
	}
	defer source.Close()
	info, err := source.Stat()
	if err != nil || info.Size() <= 0 || info.Size() > MaxDictionarySnapshotBytes {
		return nil, snapshot.Metadata{}, ErrInvalidCloudDictionaryBackup
	}
	if created, err := storage.CreateDirectoryAndCheck(stagingPath); err != nil || !created {
		return nil, snapshot.Metadata{}, Unavailable
	}
	directory, err := storage.OpenPrivateDirectory(stagingPath)
	if err != nil {
		return nil, snapshot.Metadata{}, Unavailable
	}
	defer directory.Close()
	sourceName, _ := pathtrust.FileName(sourcePath)
	cleanCloudDictionaryExports(directory, sourceName, time.Now())
	stage, err := newCloudDictionaryStage(directory)
	if err != nil {
		return nil, snapshot.Metadata{}, Unavailable
	}
	// 先复制再检查，上传时沿用同一个暂存句柄，源文件换了也不会发送新内容。
	if _, err := copyCloudDictionaryText(stage.File(), source, MaxDictionarySnapshotBytes, func(chunk []byte) bool {
		return text.HasDisallowedControlWithOptions(string(chunk), true)
	}); err != nil {
		stage.Discard()
		if err == Unavailable {
			return nil, snapshot.Metadata{}, err
		}
		return nil, snapshot.Metadata{}, ErrInvalidCloudDictionaryBackup
	}
	if _, err := stage.File().Seek(0, io.SeekStart); err != nil {
		stage.Discard()
		return nil, snapshot.Metadata{}, Unavailable
	}
	metadata, err := snapshot.InspectReader(stage.File())
	if err != nil {
		stage.Discard()
		return nil, snapshot.Metadata{}, Invalid
	}
	return stage, metadata, nil
}

func cloudDictionaryRestoreRevision(raw []byte) (int64, error) {
	type entry struct {
		_      serde.Serde `serde:"CatalogEntry"`
		Kind   string      `serde:"kind"`
		Code   string      `serde:"code"`
		Word   string      `serde:"word"`
		Weight int64       `serde:"weight"`
	}
	var page struct {
		_          serde.Serde `serde:"CatalogPage"`
		Entries    []entry     `serde:"entries"`
		HasMore    bool        `serde:"has_more"`
		Offset     uint64      `serde:"offset"`
		Revision   int64       `serde:"revision"`
		Normalized string      `serde:"normalized"`
	}
	if serde.Parse(raw, &page) != nil || len(page.Entries) > 100 || page.Offset > 1_000_000 ||
		page.Revision < 0 || !text.IsBoundedText(page.Normalized, 256) {
		return 0, Unavailable
	}
	for _, entry := range page.Entries {
		if entry.Kind != "quick" || len(entry.Code) == 0 || len(entry.Code) > 32 ||
			strings.ContainsFunc(entry.Code, func(r rune) bool { return !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9') }) ||
			entry.Word == "" || !text.IsBoundedText(entry.Word, 1024) || !text.IsBoundedUTF16(entry.Word, 199) || entry.Weight < 0 {
			return 0, Unavailable
		}
	}
	return page.Revision, nil
}
