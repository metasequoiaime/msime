package account

import (
	"context"
	"io"
	"os"
	"time"

	"msime/core/dictionary/snapshot"
)

// ExportCloudDictionarySnapshot 流式下载并校验完整备份，只有当前登录未变时才替换目标。
func (s *Session) ExportCloudDictionarySnapshot(ctx context.Context, stagingPath, destination string) (snapshot.Metadata, error) {
	var metadata snapshot.Metadata
	_, err := s.exportCloudDictionaryFile(ctx, stagingPath, destination, func(api *BackendClient, token string, file *os.File) (int64, error) {
		policy := requestPolicy{accept: "application/x-ndjson", timeout: 120 * time.Second, responseLimit: MaxDictionarySnapshotBytes}
		body, err := api.openCloudDictionaryDownload(ctx, "/v1/users/me/dictionary/snapshot", token, policy)
		if err != nil {
			return 0, err
		}
		defer body.Close()

		bytes, err := io.Copy(file, io.LimitReader(body, MaxDictionarySnapshotBytes+1))
		if err != nil || bytes == 0 || bytes > MaxDictionarySnapshotBytes {
			return 0, Unavailable
		}
		if _, err := file.Seek(0, io.SeekStart); err != nil {
			return 0, Unavailable
		}
		metadata, err = snapshot.InspectReader(file)
		if err != nil {
			return 0, Invalid
		}
		return bytes, nil
	})
	if err != nil {
		return snapshot.Metadata{}, err
	}
	return metadata, nil
}
