// Package editor 校验候选皮肤草稿和安装用的图片包。
package editor

import (
	"encoding/base64"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/BurntSushi/toml"

	"msime/core/skin/catalog"
	"msime/core/skin/folder"
)

const (
	maxFiles         = 64
	maxFileBytes     = 1 << 20
	maxPackageBytes  = 2 << 20
	maxPreviewBytes  = 256 << 10
	maxManifestBytes = 65_536
	maxPackagePixels = 8_000_000
)

// ErrNeedsNative 保留少见 JPEG 编码的原解码路径。
var ErrNeedsNative = catalog.ErrStrictImageUnsupported

// Failure 是编辑器可以显示的错误码和可选的清单扫描原因。
type Failure struct {
	Code   string
	Detail string
}

func (f *Failure) Error() string { return f.Code }

// Draft 保存清单原文及每张图片的标准 Base64。
type Draft struct {
	ID       string
	Manifest string
	Files    map[string]string
}

// Check 返回草稿经目录扫描得到的外观。
func (draft Draft) Check() (*catalog.SkinSummary, error) {
	files, err := draft.decode(false)
	if err != nil {
		return nil, err
	}
	source, cleanup, err := draft.stage(files)
	if err != nil {
		return nil, err
	}
	defer cleanup()
	return load(source, draft.ID)
}

// Install 校验并发布草稿，返回是否替换了同名皮肤。
func (draft Draft) Install(root string, replace bool) (bool, error) {
	files, err := draft.decode(true)
	if err != nil {
		return false, err
	}
	source, cleanup, err := draft.stage(files)
	if err != nil {
		return false, err
	}
	defer cleanup()
	replaced, err := folder.InstallDraft(source, root, replace, func() error {
		summary, err := load(source, draft.ID)
		if err != nil {
			return err
		}
		return checkShareable(summary, files)
	})
	if errors.Is(err, folder.ErrExists) {
		return false, &Failure{Code: "candidate_skin_exists"}
	}
	return replaced, err
}

func (draft Draft) decode(install bool) (map[string][]byte, error) {
	if !catalog.IsExternalID(draft.ID) {
		return nil, &Failure{Code: "candidate_skin_id"}
	}
	if len(draft.Manifest) > maxManifestBytes {
		return nil, &Failure{Code: "candidate_skin_too_large"}
	}
	if install {
		var declared struct {
			ID string `toml:"id"`
		}
		if _, err := toml.Decode(draft.Manifest, &declared); err != nil || declared.ID != draft.ID {
			// 安装器先看原始 ID，清单细节仍由草稿扫描提供。
			if _, err := draft.Check(); err != nil {
				var failure *Failure
				if errors.As(err, &failure) && failure.Code == "candidate_skin_package" {
					return nil, failure
				}
			}
			return nil, &Failure{Code: "candidate_skin_package"}
		}
	}
	if len(draft.Files) > maxFiles || (install && len(draft.Files) == 0) {
		return nil, &Failure{Code: "candidate_skin_file_path"}
	}
	paths := slices.Sorted(maps.Keys(draft.Files))
	cases := make(map[string]bool, len(paths))
	for _, path := range paths {
		lower := strings.ToLower(path)
		if !catalog.SafeResourcePath(path) || !filepath.IsLocal(filepath.FromSlash(path)) || path == "skin.toml" {
			return nil, &Failure{Code: "candidate_skin_file_path"}
		}
		if imageType(path) == "" {
			return nil, &Failure{Code: "candidate_skin_file_type"}
		}
		if cases[lower] {
			return nil, &Failure{Code: "candidate_skin_file_path"}
		}
		cases[lower] = true
	}
	files := make(map[string][]byte, len(paths))
	remainingBytes, remainingPixels := maxPackageBytes, uint64(maxPackagePixels)
	for _, path := range paths {
		data := draft.Files[path]
		if len(data) > base64.StdEncoding.EncodedLen(maxFileBytes) {
			return nil, &Failure{Code: "candidate_skin_too_large"}
		}
		if strings.ContainsAny(data, "\r\n") {
			return nil, &Failure{Code: "candidate_skin_image_invalid"}
		}
		imageBytes, err := base64.StdEncoding.Strict().DecodeString(data)
		if err != nil {
			return nil, &Failure{Code: "candidate_skin_image_invalid"}
		}
		if len(imageBytes) > maxFileBytes || len(imageBytes) > remainingBytes {
			return nil, &Failure{Code: "candidate_skin_too_large"}
		}
		pixels, err := checkImage(path, imageBytes, remainingPixels)
		if err != nil {
			return nil, err
		}
		remainingBytes -= len(imageBytes)
		remainingPixels -= pixels
		files[path] = imageBytes
	}
	return files, nil
}

func checkImage(path string, data []byte, remainingPixels uint64) (uint64, error) {
	pixels, err := catalog.CheckPackageImage(imageType(path), data, remainingPixels)
	switch {
	case errors.Is(err, catalog.ErrImageLimit):
		return 0, &Failure{Code: "candidate_skin_too_large"}
	case errors.Is(err, ErrNeedsNative):
		return 0, err
	case err != nil:
		return 0, &Failure{Code: "candidate_skin_image_invalid"}
	}
	return pixels, nil
}

func imageType(path string) string {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".png", ".apng":
		return "image/png"
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".gif":
		return "image/gif"
	case ".webp":
		return "image/webp"
	}
	return ""
}

func (draft Draft) stage(files map[string][]byte) (string, func(), error) {
	root, err := os.MkdirTemp("", "msime-candidate-skin-")
	if err != nil {
		return "", nil, &Failure{Code: "storage"}
	}
	cleanup := func() { _ = os.RemoveAll(root) }
	source := filepath.Join(root, draft.ID)
	if err := writeDraft(source, draft.Manifest, files); err != nil {
		cleanup()
		return "", nil, &Failure{Code: "storage"}
	}
	return source, cleanup, nil
}

func writeDraft(source, manifest string, files map[string][]byte) error {
	if err := os.Mkdir(source, 0o700); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(source, "skin.toml"), []byte(manifest), 0o600); err != nil {
		return err
	}
	for _, name := range slices.Sorted(maps.Keys(files)) {
		path := filepath.Join(source, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			return err
		}
		if err := os.WriteFile(path, files[name], 0o600); err != nil {
			return err
		}
	}
	return nil
}

func load(source, id string) (*catalog.SkinSummary, error) {
	summary, err := catalog.Load(filepath.Dir(source), id)
	if err != nil {
		return nil, &Failure{Code: "candidate_skin_package", Detail: err.Error()}
	}
	return summary, nil
}

func checkShareable(summary *catalog.SkinSummary, files map[string][]byte) error {
	preview, err := sharedPreview(summary)
	if err != nil {
		return &Failure{Code: "candidate_skin_package"}
	}
	paths := summary.ImagePaths()
	if len(paths) != len(files) {
		return &Failure{Code: "candidate_skin_package"}
	}
	for _, path := range paths {
		if _, ok := files[path]; !ok {
			return &Failure{Code: "candidate_skin_package"}
		}
	}
	if len(files[preview]) > maxPreviewBytes {
		return &Failure{Code: "candidate_skin_too_large"}
	}
	return nil
}

func sharedPreview(summary *catalog.SkinSummary) (string, error) {
	if summary.ToolbarStylesheet != nil {
		return "", &Failure{Code: "candidate_skin_file_type"}
	}
	if summary.Preview == nil {
		return "", &Failure{Code: "candidate_skin_preview_required"}
	}
	preview := *summary.Preview
	switch strings.ToLower(filepath.Ext(preview)) {
	case ".jpg", ".jpeg", ".png":
		return preview, nil
	default:
		return "", &Failure{Code: "candidate_skin_file_type"}
	}
}
