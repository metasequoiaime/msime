package account

import (
	"archive/zip"
	"context"
	"io"
	"net/http"
	"strings"
	"time"

	"msime/core/base/pathtrust"
	"msime/core/base/storage"
	"msime/core/base/text"
)

const maxDataExportBytes = 640 * 1024 * 1024

type DataExport struct {
	Bytes    int64  `json:"bytes"`
	Filename string `json:"filename"`
	Path     string `json:"path"`
}

func (s *Session) DataExport(ctx context.Context, destination string) (DataExport, error) {
	parent, _ := pathtrust.Parent(destination)
	name, hasName := pathtrust.FileName(destination)
	if !pathtrust.IsAbs(parent) || !hasName {
		return DataExport{}, Invalid
	}
	var staged *storage.StagedFile
	defer func() {
		if staged != nil {
			staged.Discard()
		}
	}()
	user, exported, generation, err := authenticatedWithUserAt(ctx, s, nil, true, func(api *BackendClient, token string) (DataExport, error) {
		var result DataExport
		var err error
		result, staged, err = api.stageDataExport(ctx, destination, parent, token)
		return result, err
	})
	if err != nil {
		return DataExport{}, err
	}
	err = s.storage.WithRefreshLock(ctx, func() error {
		return s.WithGeneration(generation, &user, func() error {
			if ctx.Err() != nil {
				return Cancelled
			}
			if err := staged.Persist(name); err != nil {
				return Unavailable
			}
			return nil
		})
	})
	if err != nil {
		return DataExport{}, err
	}
	return exported, nil
}

func (c *BackendClient) stageDataExport(ctx context.Context, destination, parent, token string) (DataExport, *storage.StagedFile, error) {
	if !text.IsLowerHex(token, 64) || storage.RejectSymlink(parent) != nil {
		return DataExport{}, nil, Failure{Err: Invalid}
	}
	policy := requestPolicy{accept: "application/zip", timeout: 130 * time.Second}
	request, err := c.prepare(ctx, http.MethodGet, "/v1/users/me/data/export", &token, nil, policy)
	if err != nil {
		return DataExport{}, nil, err
	}
	response, err := c.send(request, policy.timeout)
	if err != nil {
		return DataExport{}, nil, err
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		_, err := readDetailedResponse(response, 0)
		return DataExport{}, nil, err
	}
	defer response.Body.Close()
	contentType, _, _ := strings.Cut(response.Header.Get("Content-Type"), ";")
	if !strings.EqualFold(strings.TrimSpace(contentType), "application/zip") || response.ContentLength > maxDataExportBytes {
		return DataExport{}, nil, Unavailable
	}
	directory, err := storage.OpenPrivateDirectory(parent)
	if err != nil {
		return DataExport{}, nil, Unavailable
	}
	defer directory.Close()
	staged, err := storage.NewStagedFile(directory)
	if err != nil {
		return DataExport{}, nil, Unavailable
	}
	count, err := io.Copy(staged.File(), io.LimitReader(response.Body, maxDataExportBytes+1))
	if err != nil || count == 0 || count > maxDataExportBytes {
		staged.Discard()
		return DataExport{}, nil, Unavailable
	}
	archive, err := zip.NewReader(staged.File(), count)
	if err != nil || len(archive.File) == 0 {
		staged.Discard()
		return DataExport{}, nil, Unavailable
	}
	return DataExport{Bytes: count, Filename: dataExportFilename(response.Header.Get("Content-Disposition")), Path: destination}, staged, nil
}

func dataExportFilename(header string) string {
	const fallback = "msime-data.zip"
	for part := range strings.SplitSeq(header, ";") {
		value, ok := strings.CutPrefix(strings.TrimSpace(part), "filename=")
		if !ok {
			continue
		}
		name := strings.Trim(value, `"`)
		if len(name) > 64 || !strings.HasSuffix(name, ".zip") || strings.HasPrefix(name, ".") {
			return fallback
		}
		for i := range len(name) {
			b := name[i]
			if !(b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' || b >= '0' && b <= '9' || b == '.' || b == '_' || b == '-') {
				return fallback
			}
		}
		return name
	}
	return fallback
}
