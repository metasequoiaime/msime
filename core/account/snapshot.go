package account

import (
	"context"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"msime/core/base/pathtrust"
	"msime/core/base/serde"
	"msime/core/base/storage"
	"msime/core/base/text"
)

const MaxDictionarySnapshotBytes = 512 * 1024 * 1024

// DictionarySnapshotRestore 是云端接受整份词库快照后的新版本。
type DictionarySnapshotRestore struct {
	_        serde.Serde `serde:"DictionarySnapshotRestore"`
	Revision int64       `serde:"revision" json:"revision"`
	Reset    bool        `serde:"reset" json:"reset"`
}

// RestoreDictionarySnapshotFile 重新打开私有快照文件并把它流式上传到账号服务。
func (c *BackendClient) RestoreDictionarySnapshotFile(ctx context.Context, path string, revision int64, token string) (DictionarySnapshotRestore, error) {
	var result DictionarySnapshotRestore
	if revision < 0 || !text.IsLowerHex(token, 64) || path == "" || !pathtrust.IsAbs(path) || storage.RejectSymlink(path) != nil {
		return result, Invalid
	}
	file, err := storage.OpenPrivateFileIn(path)
	if err != nil {
		return result, Invalid
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return result, Invalid
	}
	result, err = c.restoreDictionarySnapshot(ctx, file, info.Size(), revision, token, false)
	if failure, ok := err.(Failure); ok {
		return result, failure.Err
	}
	return result, err
}

// restoreDictionarySnapshot 的请求体只读，HTTP 关闭请求体后仍由调用方持有文件。
func (c *BackendClient) restoreDictionarySnapshot(ctx context.Context, file io.ReaderAt, size int64, revision int64, token string, detailed bool) (DictionarySnapshotRestore, error) {
	var result DictionarySnapshotRestore
	if size <= 0 || size > MaxDictionarySnapshotBytes || revision < 0 || !text.IsLowerHex(token, 64) {
		return result, Invalid
	}
	target, err := c.requestURL("/v1/users/me/dictionary/snapshot?revision="+strconv.FormatInt(revision, 10), true)
	if err != nil {
		return result, err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPut, "https://"+target.Host, io.NewSectionReader(file, 0, size))
	if err != nil {
		return result, Invalid
	}
	request.URL = target
	request.ContentLength = size
	request.Header.Set("Accept", "application/json")
	request.Header.Set("Content-Type", "application/x-ndjson")
	request.Header.Set("Authorization", "Bearer "+token)
	timeout := 10 * time.Minute
	if detailed {
		timeout = 130 * time.Second
	}
	response, err := c.send(request, timeout)
	if err != nil {
		return result, Unavailable
	}
	if detailed && (response.StatusCode < 200 || response.StatusCode >= 300) {
		_, err := readDetailedResponse(response, 0)
		return result, err
	}
	mediaType := response.Header.Get("Content-Type")
	if index := strings.IndexByte(mediaType, ';'); index >= 0 {
		mediaType = mediaType[:index]
	}
	if !strings.EqualFold(strings.TrimSpace(mediaType), "application/json") {
		_ = response.Body.Close()
		return result, Unavailable
	}
	body, err := readDetailedResponse(response, maxJSONBytes)
	if err != nil {
		return result, err
	}
	if err := serde.Parse(body, &result); err != nil || !result.Reset || result.Revision <= revision {
		return DictionarySnapshotRestore{}, Unavailable
	}
	return result, nil
}
