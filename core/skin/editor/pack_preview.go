package editor

import (
	"encoding/base64"
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"

	"msime/core/base/boundedio"
	"msime/core/base/storage"
	"msime/core/base/text"
	"msime/core/community/publication"
	"msime/core/skin/catalog"
)

// PackPreview 是发布表单所需的本地包信息。
type PackPreview struct {
	SuggestedName string              `json:"suggestedName"`
	License       catalog.SkinLicense `json:"license"`
	FileCount     int                 `json:"fileCount"`
	Size          int                 `json:"size"`
}

// PackedPackage 保存发布请求使用的清单原文和经过严格校验的图片。
type PackedPackage struct {
	PackPreview
	Manifest             string
	Files                map[string]string
	SuggestedDescription string
}

// PreviewPackage 检查清单和原图是否符合分享限制，无需创建社区会话或写入包。
func PreviewPackage(root, id string, private bool) (PackPreview, error) {
	pack, err := packPackage(root, id, private, false, nil)
	return pack.PackPreview, err
}

// PackPackage 收集发布需要的文件，并和预检共用本地校验。
func PackPackage(root, id string, private bool, checkNative func(Draft) error) (PackedPackage, error) {
	return packPackage(root, id, private, true, checkNative)
}

func packPackage(root, id string, private, collectFiles bool, checkNative func(Draft) error) (PackedPackage, error) {
	summary, err := catalog.Load(root, id)
	if catalog.IsImageLimit(err) {
		return PackedPackage{}, &Failure{Code: "candidate_skin_too_large"}
	}
	if err != nil {
		return PackedPackage{}, &Failure{Code: "candidate_skin_package"}
	}
	directory := filepath.Join(root, id)
	raw, err := readPackFile(filepath.Join(directory, manifestName), maxManifestBytes)
	if err != nil {
		return PackedPackage{}, err
	}
	if !utf8.Valid(raw) {
		return PackedPackage{}, &Failure{Code: "candidate_skin_package"}
	}
	preview, err := sharedPreview(summary)
	if err != nil {
		return PackedPackage{}, err
	}
	var license catalog.SkinLicense
	if summary.License != nil {
		license = *summary.License
	}
	if !private && (license.Assets == nil || strings.TrimSpace(*license.Assets) == "") {
		return PackedPackage{}, &Failure{Code: "candidate_skin_license_required"}
	}
	for _, value := range []*string{&summary.Version, license.Code, license.Assets, license.Source} {
		if value != nil && text.HasDisallowedControlWithAllowed(*value, nil) {
			return PackedPackage{}, &Failure{Code: "candidate_skin_package"}
		}
	}
	paths := summary.ImagePaths()
	slices.Sort(paths)
	if err := checkPackPaths(paths); err != nil {
		return PackedPackage{}, err
	}
	draft := Draft{ID: id, Manifest: string(raw)}
	if collectFiles {
		draft.Files = make(map[string]string, len(paths))
	}
	size, err := checkPackImages(directory, paths, preview, draft, checkNative)
	if err != nil {
		return PackedPackage{}, err
	}
	name, description := publication.SuggestedFields(summary.Name, summary.Description, id)
	return PackedPackage{
		PackPreview: PackPreview{SuggestedName: name, License: license, FileCount: len(paths), Size: size},
		Manifest:    draft.Manifest, Files: draft.Files, SuggestedDescription: description,
	}, nil
}

func checkPackPaths(paths []string) error {
	cases := make(map[string]bool, len(paths))
	for _, path := range paths {
		lower := strings.ToLower(path)
		if !catalog.SafeResourcePath(path) || cases[lower] {
			return &Failure{Code: "candidate_skin_file_path"}
		}
		if imageType(path) == "" {
			return &Failure{Code: "candidate_skin_file_type"}
		}
		cases[lower] = true
	}
	if len(paths) > maxFiles {
		return &Failure{Code: "candidate_skin_too_large"}
	}
	return nil
}

func checkPackImages(directory string, paths []string, preview string, draft Draft, checkNative func(Draft) error) (int, error) {
	var size int
	var needsNative bool
	remainingPixels := uint64(maxPackagePixels)
	for _, path := range paths {
		limit := maxFileBytes
		if path == preview {
			limit = maxPreviewBytes
		}
		data, err := readPackFile(filepath.Join(directory, filepath.FromSlash(path)), min(limit, maxPackageBytes-size))
		if err != nil {
			return 0, err
		}
		pixels, err := checkImage(path, data, remainingPixels)
		if checkNative != nil && errors.Is(err, ErrNeedsNative) {
			needsNative = true
		} else if err != nil {
			return 0, err
		}
		if draft.Files != nil {
			draft.Files[path] = base64.StdEncoding.EncodeToString(data)
		}
		remainingPixels -= pixels
		size += len(data)
	}
	if needsNative {
		// 原解码器校验整包，累计预算仍包含 Go 无法解码的图片。
		if err := checkNative(draft); err != nil {
			return 0, err
		}
	}
	return size, nil
}

func readPackFile(path string, limit int) ([]byte, error) {
	file, err := storage.OpenPrivateFileIn(path)
	if err != nil {
		return nil, &Failure{Code: "candidate_skin_package"}
	}
	defer file.Close()
	return boundedio.ReadBoundedFileWith(file, uint64(limit),
		func() error { return &Failure{Code: "candidate_skin_too_large"} },
		func(error) error { return &Failure{Code: "candidate_skin_package"} })
}
