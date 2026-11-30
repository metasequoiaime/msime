package account

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"
	"uuid"

	"msime/core/base/pathtrust"
	"msime/core/base/storage"
)

// 此前的 Rust 导出也用这个前缀暂存，升级后可以清理旧版本留下的文件。
const cloudDictionaryExportPrefix = ".msime-export-"

type CloudDictionaryExport struct {
	Path     string `json:"path"`
	Filename string `json:"filename"`
	Bytes    int64  `json:"bytes"`
}

func ValidCloudDictionaryExport(kind, format string) bool {
	switch kind {
	case "pinyin", "wubi", "wubi98", "quick", "english":
		return format == "standard" || format == "windows"
	default:
		return false
	}
}

func (s *Session) ExportCloudDictionary(ctx context.Context, kind, format, stagingPath, destination string) (CloudDictionaryExport, error) {
	parent, _ := pathtrust.Parent(destination)
	name, named := pathtrust.FileName(destination)
	if !ValidCloudDictionaryExport(kind, format) || !pathtrust.IsAbs(parent) ||
		!named || !pathtrust.IsAbs(stagingPath) {
		return CloudDictionaryExport{}, Invalid
	}
	target, err := storage.OpenPrivateDirectory(parent)
	if err != nil {
		return CloudDictionaryExport{}, Invalid
	}
	defer target.Close()

	if created, err := storage.CreateDirectoryAndCheck(stagingPath); err != nil || !created {
		return CloudDictionaryExport{}, Unavailable
	}
	staging, err := storage.OpenPrivateDirectory(stagingPath)
	if err != nil {
		return CloudDictionaryExport{}, Unavailable
	}
	defer staging.Close()
	cleanCloudDictionaryExports(staging, name, time.Now())
	scratch, err := newCloudDictionaryStage(staging)
	if err != nil {
		return CloudDictionaryExport{}, Unavailable
	}
	defer scratch.Discard()

	user, count, generation, err := authenticatedWithUserAt(ctx, s, nil, true, func(api *BackendClient, token string) (int64, error) {
		return api.downloadCloudDictionary(ctx, kind, format, token, scratch.File())
	})
	if err != nil {
		return CloudDictionaryExport{}, err
	}
	if _, err := scratch.File().Seek(0, io.SeekStart); err != nil {
		return CloudDictionaryExport{}, Unavailable
	}
	cleanCloudDictionaryExports(target, name, time.Now())
	output, err := newCloudDictionaryStage(target)
	if err != nil {
		return CloudDictionaryExport{}, Unavailable
	}
	defer output.Discard()
	if _, err := io.CopyN(output.File(), scratch.File(), count); err != nil {
		return CloudDictionaryExport{}, Unavailable
	}
	err = s.storage.WithRefreshLock(ctx, func() error {
		return s.WithGeneration(generation, &user, func() error {
			if ctx.Err() != nil {
				return Cancelled
			}
			if err := output.Persist(name); err != nil {
				return Unavailable
			}
			return nil
		})
	})
	if err != nil {
		return CloudDictionaryExport{}, err
	}
	return CloudDictionaryExport{Path: destination, Filename: "dictionary-" + kind + ".tsv", Bytes: count}, nil
}

func newCloudDictionaryStage(directory *storage.Directory) (*storage.StagedFile, error) {
	return storage.NewNamedStagedFile(directory, cloudDictionaryExportPrefix+uuid.NewV4().String())
}

func cleanCloudDictionaryExports(directory *storage.Directory, destinationName string, now time.Time) {
	names, err := directory.ReadNames()
	if err != nil {
		return
	}
	for _, name := range names {
		if !strings.HasPrefix(name, cloudDictionaryExportPrefix) || strings.EqualFold(name, destinationName) {
			continue
		}
		file, err := directory.OpenFile(name)
		if err != nil {
			continue
		}
		info, err := file.Stat()
		file.Close()
		if err == nil && now.Sub(info.ModTime()) >= time.Hour {
			_ = directory.RemoveFile(name)
		}
	}
}

func (c *BackendClient) downloadCloudDictionary(ctx context.Context, kind, format, token string, output io.Writer) (int64, error) {
	policy := requestPolicy{accept: "text/plain", timeout: 10 * time.Minute}
	request, err := c.prepare(ctx, http.MethodGet, cloudDictionaryExportPath(kind, format), &token, nil, policy)
	if err != nil {
		return 0, err
	}
	response, err := c.send(request, policy.timeout)
	if err != nil {
		return 0, Unavailable
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		_, err := readDetailedResponse(response, 0)
		return 0, err
	}
	defer response.Body.Close()
	if response.ContentLength > cloudDictionaryExportLimit {
		return 0, Unavailable
	}
	return copyCloudDictionaryExport(output, response.Body, cloudDictionaryExportLimit)
}

func copyCloudDictionaryExport(target io.Writer, source io.Reader, maximum int64) (int64, error) {
	input := io.LimitReader(source, maximum+1)
	buffer := make([]byte, 64*1024)
	var total int64
	pending := 0
	for {
		n, err := input.Read(buffer[pending:])
		if err != nil && err != io.EOF {
			return 0, Unavailable
		}
		filled := pending + n
		complete := filled
		if err == nil && filled != 0 {
			// 字符跨块时，只把末尾不完整的 UTF-8 字节留到下一块。
			last := filled - 1
			for last > 0 && last > filled-utf8.UTFMax && !utf8.RuneStart(buffer[last]) {
				last--
			}
			if !utf8.FullRune(buffer[last:filled]) {
				complete = last
			}
		}
		chunk := buffer[:complete]
		total += int64(len(chunk))
		if total > maximum || !utf8.Valid(chunk) || bytes.IndexByte(chunk, 0) >= 0 {
			return 0, Unavailable
		}
		written, writeErr := target.Write(chunk)
		if writeErr != nil || written != len(chunk) {
			return 0, Unavailable
		}
		if err != nil {
			if total == 0 {
				return 0, Unavailable
			}
			return total, nil
		}
		pending = copy(buffer, buffer[complete:filled])
	}
}

func cloudDictionaryExportPath(kind, format string) string {
	return "/v1/users/me/dictionaries/" + kind + "/export?format=" + accountPercentEncode(format)
}
